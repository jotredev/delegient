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
	plans    []domain.WorkflowPlan
}

func (f *fakeGuardStore) ListWorkflowPlans(context.Context, domain.ProjectID) ([]domain.WorkflowPlan, error) {
	return f.plans, nil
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

func TestPRGuardPROwnerOrchestrator(t *testing.T) {
	store := newGuardStore()
	store.pr.SourceBranch, store.pr.TargetBranch = "feat/29", "feat/19"
	store.sessions["orch-2"] = domain.SessionRecord{ID: "orch-2", ProjectID: "proj", Kind: domain.KindOrchestrator}
	g := newPRGuard(store, &fakeInspector{})
	want := func(step, owner string) {
		t.Helper()
		got, err := g.PROwnerOrchestrator(context.Background(), store.pr.URL)
		if err != nil || got != owner {
			t.Fatalf("%s: owner = %q, %v, want %q", step, got, err, owner)
		}
	}
	want("no plan, unowned worker", "")
	store.sessions["worker"] = domain.SessionRecord{ID: "worker", ProjectID: "proj", Kind: domain.KindWorker, OrchestratorSessionID: "orch"}
	want("worker's orchestrator", "orch")
	store.plans = []domain.WorkflowPlan{{OrchestratorSessionID: "orch-2", IssueBranch: "feat/19"}}
	want("plan owner first", "orch-2")
	store.sessions["orch-2"] = domain.SessionRecord{ID: "orch-2", Kind: domain.KindOrchestrator, IsTerminated: true}
	want("ended plan owner", "orch")
	store.sessions["orch"] = domain.SessionRecord{ID: "orch", Kind: domain.KindOrchestrator, IsTerminated: true}
	want("nobody live", "")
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

func TestPRGuardApprovedAtHead(t *testing.T) {
	url := "https://github.com/o/r/pull/1"
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	run := func(id, harness string, verdict domain.ReviewVerdict, offset time.Duration) domain.CurrentHeadReviewRun {
		return domain.CurrentHeadReviewRun{ID: id, PRURL: url, Harness: domain.ReviewerHarness(harness), Verdict: verdict, CreatedAt: t0.Add(offset)}
	}
	cases := []struct {
		name string
		runs []domain.CurrentHeadReviewRun
		want bool
	}{
		{"no runs", nil, false},
		{"unsettled run only", []domain.CurrentHeadReviewRun{run("a", "codex", domain.VerdictNone, 0)}, false},
		{"approved", []domain.CurrentHeadReviewRun{run("a", "codex", domain.VerdictApproved, 0)}, true},
		{"changes requested", []domain.CurrentHeadReviewRun{run("a", "codex", domain.VerdictChangesRequested, 0)}, false},
		{"later approval replaces earlier request", []domain.CurrentHeadReviewRun{
			run("a", "codex", domain.VerdictChangesRequested, 0), run("b", "codex", domain.VerdictApproved, time.Minute)}, true},
		{"later request replaces earlier approval", []domain.CurrentHeadReviewRun{
			run("a", "codex", domain.VerdictApproved, 0), run("b", "codex", domain.VerdictChangesRequested, time.Minute)}, false},
		{"one reviewer approves, another requests changes", []domain.CurrentHeadReviewRun{
			run("a", "codex", domain.VerdictApproved, 0), run("b", "claude-code", domain.VerdictChangesRequested, 0)}, false},
		{"other PR ignored", []domain.CurrentHeadReviewRun{{ID: "x", PRURL: "https://github.com/o/r/pull/2", Harness: "codex", Verdict: domain.VerdictApproved, CreatedAt: t0}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newGuardStore()
			store.runs = tc.runs
			got, err := newPRGuard(store, &fakeInspector{}).ApprovedAtHead(context.Background(), "worker", url, "head")
			if err != nil || got != tc.want {
				t.Fatalf("approved = %v, err = %v, want %v", got, err, tc.want)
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
