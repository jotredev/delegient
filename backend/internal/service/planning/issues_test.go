package planning_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
)

func (w *launchWorld) issues(preview bool, ids ...string) planning.IssuesResult {
	w.f.t.Helper()
	out, err := w.l.CreateIssues(context.Background(), "p", planning.IssuesInput{IdeaIDs: ids, Preview: preview})
	if err != nil {
		w.f.t.Fatal(err)
	}
	return out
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
