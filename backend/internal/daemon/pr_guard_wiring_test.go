package daemon

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/gitdefault"
)

type fakeGuardStore struct {
	sessions map[domain.SessionID]domain.SessionRecord
	project  domain.ProjectRecord
	pr       domain.PullRequest
	runs     []domain.CurrentHeadReviewRun
	allRuns  []domain.ReviewRun
}

func (f *fakeGuardStore) GetSession(_ context.Context, id domain.SessionID) (domain.SessionRecord, bool, error) {
	rec, ok := f.sessions[id]
	return rec, ok, nil
}

func (f *fakeGuardStore) GetProject(context.Context, string) (domain.ProjectRecord, bool, error) {
	return f.project, true, nil
}

func (f *fakeGuardStore) GetPR(context.Context, string) (domain.PullRequest, bool, error) {
	return f.pr, true, nil
}

func (f *fakeGuardStore) ListCurrentHeadReviewRunsForSession(context.Context, domain.SessionID) ([]domain.CurrentHeadReviewRun, error) {
	return f.runs, nil
}

type fakeInspector struct {
	branch string
	err    error
	calls  int
}

func (f *fakeInspector) Inspect(context.Context, string) (gitdefault.Resolution, error) {
	f.calls++
	return gitdefault.Resolution{Branch: f.branch}, f.err
}

func (f *fakeGuardStore) ListReviewRunsBySession(context.Context, domain.SessionID) ([]domain.ReviewRun, error) {
	return f.allRuns, nil
}

func newGuardStore() *fakeGuardStore {
	return &fakeGuardStore{
		sessions: map[domain.SessionID]domain.SessionRecord{
			"orch":   {ID: "orch", ProjectID: "proj", Kind: domain.KindOrchestrator},
			"worker": {ID: "worker", ProjectID: "proj", Kind: domain.KindWorker},
		},
		project: domain.ProjectRecord{ID: "proj", Path: "/repo"},
		pr:      domain.PullRequest{URL: "https://github.com/o/r/pull/1", SessionID: "worker", Repo: "o/r"},
	}
}

func TestPRGuardOrchestratorProject(t *testing.T) {
	g := newPRGuard(newGuardStore(), &fakeInspector{})
	if project, ok, err := g.OrchestratorProject(context.Background(), "orch"); err != nil || !ok || project != "proj" {
		t.Fatalf("orchestrator = %q, %v, %v", project, ok, err)
	}
	for _, id := range []string{"worker", "unknown", ""} {
		if _, ok, err := g.OrchestratorProject(context.Background(), id); err != nil || ok {
			t.Fatalf("session %q resolved as orchestrator: %v, %v", id, ok, err)
		}
	}
}

func TestPRGuardProjectForPRResolvesAutoThroughGit(t *testing.T) {
	store := newGuardStore()
	store.project.Config.DefaultBranch = domain.DefaultBranchAuto
	inspector := &fakeInspector{branch: "trunk"}
	got, err := newPRGuard(store, inspector).ProjectForPR(context.Background(), store.pr.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got.DefaultBranch != "trunk" || got.ProjectID != "proj" || !got.HasRepo || !got.AutoMerge || inspector.calls != 1 {
		t.Fatalf("project = %#v, inspector calls = %d", got, inspector.calls)
	}
}

func TestPRGuardProjectForPRUsesConfiguredBranchAndFailsClosed(t *testing.T) {
	store := newGuardStore()
	store.project.Config.DefaultBranch = "develop"
	inspector := &fakeInspector{branch: "trunk"}
	got, err := newPRGuard(store, inspector).ProjectForPR(context.Background(), store.pr.URL)
	if err != nil || got.DefaultBranch != "develop" || inspector.calls != 0 {
		t.Fatalf("project = %#v, err = %v, inspector calls = %d", got, err, inspector.calls)
	}

	store.project.Config.DefaultBranch = domain.DefaultBranchAuto
	if _, err := newPRGuard(store, &fakeInspector{err: errors.New("unresolved")}).ProjectForPR(context.Background(), store.pr.URL); err == nil {
		t.Fatal("unresolvable default branch must be an error so the guard fails closed")
	}
}

func TestPRGuardReviewBlocksMerge(t *testing.T) {
	url := "https://github.com/o/r/pull/1"
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	run := func(id, harness string, verdict domain.ReviewVerdict, offset time.Duration) domain.CurrentHeadReviewRun {
		return domain.CurrentHeadReviewRun{ID: id, PRURL: url, Harness: domain.ReviewerHarness(harness), Verdict: verdict, CreatedAt: t0.Add(offset)}
	}
	running := func(prURL string, status domain.ReviewRunStatus) []domain.ReviewRun {
		return []domain.ReviewRun{{ID: "r", PRURL: prURL, Status: status}}
	}
	cases := []struct {
		name string
		runs []domain.CurrentHeadReviewRun
		all  []domain.ReviewRun
		want bool
	}{
		{name: "never reviewed"},
		{name: "failed pass without verdict", runs: []domain.CurrentHeadReviewRun{run("a", "codex", domain.VerdictNone, 0)}, all: running(url, domain.ReviewRunFailed)},
		{name: "approved", runs: []domain.CurrentHeadReviewRun{run("a", "codex", domain.VerdictApproved, 0)}},
		{name: "changes requested", runs: []domain.CurrentHeadReviewRun{run("a", "codex", domain.VerdictChangesRequested, 0)}, want: true},
		{name: "later approval replaces earlier request", runs: []domain.CurrentHeadReviewRun{
			run("a", "codex", domain.VerdictChangesRequested, 0), run("b", "codex", domain.VerdictApproved, time.Minute)}},
		{name: "later request replaces earlier approval", runs: []domain.CurrentHeadReviewRun{
			run("a", "codex", domain.VerdictApproved, 0), run("b", "codex", domain.VerdictChangesRequested, time.Minute)}, want: true},
		{name: "one reviewer approves, another requests changes", runs: []domain.CurrentHeadReviewRun{
			run("a", "codex", domain.VerdictApproved, 0), run("b", "claude-code", domain.VerdictChangesRequested, 0)}, want: true},
		{name: "queued review", all: running(url, domain.ReviewRunQueued), want: true},
		{name: "launching review", all: running(url, domain.ReviewRunLaunching), want: true},
		{name: "running review", all: running(url, domain.ReviewRunRunning), want: true},
		{name: "other PR ignored", all: running("https://github.com/o/r/pull/2", domain.ReviewRunRunning),
			runs: []domain.CurrentHeadReviewRun{{ID: "x", PRURL: "https://github.com/o/r/pull/2", Harness: "codex", Verdict: domain.VerdictChangesRequested, CreatedAt: t0}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newGuardStore()
			store.runs, store.allRuns = tc.runs, tc.all
			got, err := newPRGuard(store, &fakeInspector{}).ReviewBlocksMerge(context.Background(), "worker", url)
			if err != nil || got != tc.want {
				t.Fatalf("blocked = %v, err = %v, want %v", got, err, tc.want)
			}
		})
	}
}

func TestPRGuardProjectForPRMapsTheAutoMergeSetting(t *testing.T) {
	off, on := false, true
	for name, tc := range map[string]struct {
		setting *bool
		want    bool
	}{"unset defaults on": {nil, true}, "on": {&on, true}, "off": {&off, false}} {
		t.Run(name, func(t *testing.T) {
			store := newGuardStore()
			store.project.Config.DefaultBranch = "main"
			store.project.Config.AutoMergeSubPRs = tc.setting
			got, err := newPRGuard(store, &fakeInspector{}).ProjectForPR(context.Background(), store.pr.URL)
			if err != nil || got.AutoMerge != tc.want {
				t.Fatalf("AutoMerge = %v, err = %v, want %v", got.AutoMerge, err, tc.want)
			}
		})
	}
}
