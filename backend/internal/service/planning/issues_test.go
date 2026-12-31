package planning_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
)

func (w *launchWorld) issues(preview bool, ids ...string) planning.IssuesResult {
	w.f.t.Helper()
	in := planning.IssuesInput{IdeaIDs: ids, Preview: preview}
	if !preview {
		// The person confirms what the preview shows.
		in.Versions = versionsOf(w.issues(true, ids...))
	}
	out, err := w.l.CreateIssues(context.Background(), "p", in)
	if err != nil {
		w.f.t.Fatal(err)
	}
	return out
}

func versionsOf(preview planning.IssuesResult) map[string]int {
	out := map[string]int{}
	for _, result := range preview.Results {
		out[result.IdeaID] = result.Version
	}
	return out
}

// issuesBy adds issues other people opened at the given time.
func (w *launchWorld) issuesBy(n int, at time.Time) {
	for range n {
		number := len(w.created) + 1
		w.created = append(w.created, domain.Issue{
			ID:        domain.TrackerID{Provider: domain.TrackerProviderGitHub, Native: fmt.Sprintf("o/r#%d", number)},
			URL:       fmt.Sprintf("https://github.com/o/r/issues/%d", number),
			CreatedAt: at,
		})
	}
}

func TestCreateIssuesPreviewCreatesNothing(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.newIdea("Alpha", "a")
	out := w.issues(true, a)
	if out.Repo != "o/r" || out.Provider != "github" || len(out.Results) != 1 || out.Results[0].Title != "Alpha" || len(w.created) != 0 {
		t.Fatalf("preview = %+v created=%d", out, len(w.created))
	}
}

func TestCreateIssuesMakesOnePerIdeaWithTheDocument(t *testing.T) {
	w := newLaunchWorld(t)
	a, b := w.newIdea("Alpha", "alpha body"), w.newIdea("Beta", "beta body")
	out := w.issues(false, a, b)
	if len(w.created) != 2 || !strings.Contains(w.created[0].Body, "alpha body") || !strings.Contains(w.created[1].Body, "beta body") {
		t.Fatalf("created = %+v", w.created)
	}
	for i, id := range []string{a, b} {
		v := w.view(id)
		if v.Issue == nil || v.Issue.Number != i+1 || out.Results[i].Issue.Number != i+1 {
			t.Fatalf("idea %d = %+v / %+v", i, v.Issue, out.Results[i])
		}
	}
	// Asking again creates nothing.
	if again := w.issues(false, a, b); len(w.created) != 2 || again.Results[0].Issue.Number != 1 {
		t.Fatalf("again = %+v", again)
	}
}

func TestCreateIssuesKeepsTheOnesThatWorked(t *testing.T) {
	w := newLaunchWorld(t)
	a, b := w.newIdea("Alpha", "a"), w.newIdea("Beta", "b")
	w.createErr["Alpha"] = fmt.Errorf("%w: 403", ports.ErrIssueNotCreated)
	out := w.issues(false, a, b)
	if out.Results[0].ErrorCode != "PLANNING_ISSUE_REJECTED" || out.Results[1].Issue == nil {
		t.Fatalf("results = %+v", out.Results)
	}
	delete(w.createErr, "Alpha")
	if retry := w.issues(false, a); retry.Results[0].Issue == nil || len(w.created) != 2 {
		t.Fatalf("retry = %+v", retry.Results)
	}
}

func TestCreateIssueLostAnswerIsFoundNotRepeated(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.newIdea("Alpha", "a")
	w.createErr["Alpha"] = errors.New("connection reset")
	w.loseCreate = true
	out := w.issues(false, a)
	if out.Results[0].ErrorCode != "PLANNING_ISSUE_UNCONFIRMED" || w.view(a).Issue != nil {
		t.Fatalf("results = %+v", out.Results)
	}
	delete(w.createErr, "Alpha")
	retry := w.issues(false, a)
	if len(w.created) != 1 || retry.Results[0].Issue == nil || retry.Results[0].Issue.Number != 1 {
		t.Fatalf("retry = %+v created=%d", retry.Results, len(w.created))
	}
}

func TestCreateIssueUnconfirmedThatNeverHappenedIsCreatedOnTheNextAsk(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.newIdea("Alpha", "a")
	w.createErr["Alpha"] = errors.New("connection reset")
	w.issues(false, a)
	delete(w.createErr, "Alpha")

	w.listErr = errors.New("offline")
	if out := w.issues(false, a); out.Results[0].ErrorCode != "PLANNING_ISSUE_UNCONFIRMED" || len(w.created) != 0 {
		t.Fatalf("unchecked = %+v", out.Results)
	}
	w.listErr = nil
	if out := w.issues(false, a); out.Results[0].Issue == nil || len(w.created) != 1 {
		t.Fatalf("checked = %+v", out.Results)
	}
}

func TestARetryLooksPastTheNewestPageForItsIssue(t *testing.T) {
	for name, tc := range map[string]struct {
		created      bool // the first request did create the issue
		older, newer int
		wantCreated  int // issues this idea ends up with
		wantCode     string
	}{
		"found beyond the first hundred":                   {created: true, newer: 150, wantCreated: 1},
		"not there, and the search reached older issues":   {older: 1200, wantCreated: 1},
		"not found, and too many newer ones to be certain": {created: true, newer: 1200, wantCreated: 1, wantCode: "PLANNING_ISSUE_UNCONFIRMED"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newLaunchWorld(t)
			a := w.newIdea("Alpha", "a")
			w.issuesBy(tc.older, w.f.now.Add(-24*time.Hour))
			w.createErr["Alpha"], w.loseCreate = errors.New("connection reset"), tc.created
			w.issues(false, a)
			delete(w.createErr, "Alpha")
			w.f.now = w.f.now.Add(time.Hour)
			w.issuesBy(tc.newer, w.f.now)

			out := w.issues(false, a)
			mine := 0
			for _, issue := range w.created {
				if issue.Title == "Alpha" {
					mine++
				}
			}
			if mine != tc.wantCreated || out.Results[0].ErrorCode != tc.wantCode {
				t.Fatalf("issues of the idea = %d, result = %+v; want %d, %q", mine, out.Results[0], tc.wantCreated, tc.wantCode)
			}
		})
	}
}

func TestCreateIssuesAsksAgainWhenAnIdeaChanged(t *testing.T) {
	w := newLaunchWorld(t)
	a, b := w.newIdea("Alpha", "a"), w.newIdea("Beta", "b")
	shown := w.issues(true, a, b)
	title := "Alpha, rewritten"
	if _, err := w.f.svc.UpdateIdea(context.Background(), a, planning.IdeaPatch{Title: &title, Version: shown.Results[0].Version}, planning.Actor{}); err != nil {
		t.Fatal(err)
	}
	confirm := func(versions map[string]int) planning.IssuesResult {
		out, err := w.l.CreateIssues(context.Background(), "p", planning.IssuesInput{IdeaIDs: []string{a, b}, Versions: versions})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	stale := confirm(versionsOf(shown))
	if !stale.Changed || len(w.created) != 0 || stale.Results[0].Title != title || stale.Results[0].Issue != nil {
		t.Fatalf("stale confirmation = %+v, created = %d; want the new preview and nothing published", stale, len(w.created))
	}
	if again := confirm(versionsOf(stale)); again.Changed || len(w.created) != 2 || w.created[0].Title != title {
		t.Fatalf("confirmed again = %+v, created = %+v", again, w.created)
	}
}
