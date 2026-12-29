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
	allRuns  []domain.ReviewRun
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

func (f *fakeGuardStore) ListActiveWorkflowPlans(context.Context) ([]domain.WorkflowPlan, error) {
	return f.plans, nil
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

func TestPRGuardReviewStanding(t *testing.T) {
	url := "https://github.com/o/r/pull/1"
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	run := func(id, harness string, verdict domain.ReviewVerdict, offset time.Duration) domain.ReviewRun {
		return domain.ReviewRun{ID: id, PRURL: url, TargetSHA: "head", Status: domain.ReviewRunCompleted, Harness: domain.ReviewerHarness(harness), Verdict: verdict, CreatedAt: t0.Add(offset)}
	}
	active := func(prURL string, status domain.ReviewRunStatus) domain.ReviewRun {
		return domain.ReviewRun{ID: "r", PRURL: prURL, Status: status}
	}
	old := run("a", "codex", domain.VerdictChangesRequested, 0)
	old.TargetSHA = "older"
	elsewhere := run("b", "codex", domain.VerdictApproved, time.Minute)
	elsewhere.PRURL = "https://github.com/o/r/pull/2"
	blocked := domain.ReviewStanding{ChangesRequested: true}
	cases := []struct {
		name string
		runs []domain.ReviewRun
		want domain.ReviewStanding
	}{
		{name: "never reviewed"},
		{name: "approved", runs: []domain.ReviewRun{run("a", "codex", domain.VerdictApproved, 0)}, want: domain.ReviewStanding{Approved: true}},
		{name: "changes requested", runs: []domain.ReviewRun{run("a", "codex", domain.VerdictChangesRequested, 0)}, want: blocked},
		{name: "request on an older head", runs: []domain.ReviewRun{old}},
		{name: "later approval replaces earlier request", runs: []domain.ReviewRun{
			run("a", "codex", domain.VerdictChangesRequested, 0), run("b", "codex", domain.VerdictApproved, time.Minute)}, want: domain.ReviewStanding{Approved: true}},
		{name: "another reviewer's approval lifts nothing", runs: []domain.ReviewRun{
			run("a", "claude-code", domain.VerdictChangesRequested, 0), run("b", "codex", domain.VerdictApproved, time.Minute)}, want: blocked},
		{name: "approval of another PR lifts nothing", runs: []domain.ReviewRun{run("a", "codex", domain.VerdictChangesRequested, 0), elsewhere}, want: blocked},
		{name: "queued review", runs: []domain.ReviewRun{active(url, domain.ReviewRunQueued)}, want: domain.ReviewStanding{Running: true}},
		{name: "launching review", runs: []domain.ReviewRun{active(url, domain.ReviewRunLaunching)}, want: domain.ReviewStanding{Running: true}},
		{name: "review of another PR", runs: []domain.ReviewRun{active("https://github.com/o/r/pull/2", domain.ReviewRunRunning)}},
		{name: "failed pass", runs: []domain.ReviewRun{active(url, domain.ReviewRunFailed)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newGuardStore()
			store.allRuns = tc.runs
			got, err := newPRGuard(store, &fakeInspector{}).ReviewStanding(context.Background(), "worker", url, "head")
			if err != nil || got != tc.want {
				t.Fatalf("standing = %+v, err = %v, want %+v", got, err, tc.want)
			}
		})
	}
}

func TestPRGuardProjectForPRMarksIssueParts(t *testing.T) {
	plan := domain.WorkflowPlan{ProjectID: "proj", IssueBranch: "feat/19"}
	other := plan
	other.ProjectID = "other"
	for name, tc := range map[string]struct {
		plans  []domain.WorkflowPlan
		target string
		want   bool
	}{
		"into a plan's issue branch":        {[]domain.WorkflowPlan{plan}, "feat/19", true},
		"stacked without a plan":            {[]domain.WorkflowPlan{plan}, "feature/a", false},
		"branch literally named origin/...": {[]domain.WorkflowPlan{plan}, "origin/feat/19", false},
		"plan of another project":           {[]domain.WorkflowPlan{other}, "feat/19", false},
	} {
		store := newGuardStore()
		store.project.Config.DefaultBranch = "main"
		store.plans, store.pr.TargetBranch = tc.plans, tc.target
		got, err := newPRGuard(store, &fakeInspector{}).ProjectForPR(context.Background(), store.pr.URL)
		if err != nil || got.IssuePart != tc.want {
			t.Errorf("%s: issue part = %v, err = %v, want %v", name, got.IssuePart, err, tc.want)
		}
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
