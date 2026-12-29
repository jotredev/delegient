package workflow

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
)

// planStore adapts fakeStore to PlanStore.
type planStore struct {
	*fakeStore
	upserted *domain.WorkflowPlanInput
	upsertFn func(domain.WorkflowPlanInput) (domain.WorkflowPlan, error)
}

func (p *planStore) UpsertWorkflowPlan(_ context.Context, in domain.WorkflowPlanInput, _ time.Time) (domain.WorkflowPlan, error) {
	p.upserted = &in
	if p.upsertFn != nil {
		return p.upsertFn(in)
	}
	return p.plan, nil
}
func (p *planStore) ListWorkflowPlans(context.Context, domain.ProjectID) ([]domain.WorkflowPlan, error) {
	return []domain.WorkflowPlan{p.plan}, nil
}

type usageFake map[domain.SessionID]domain.SessionUsageTotals

func (u usageFake) SessionUsageTotals(_ context.Context, ids []domain.SessionID) (map[domain.SessionID]domain.SessionUsageTotals, error) {
	out := map[domain.SessionID]domain.SessionUsageTotals{}
	for _, id := range ids {
		if v, ok := u[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

func newService(st *planStore, ff *fakeFacts, usage UsageTotalsReader) *Service {
	return New(Deps{Store: st, Facts: ff, Usage: usage, Clock: func() time.Time { return t0.Add(1000 * time.Second) }})
}

func endAt(sec int) *time.Time { t := t0.Add(time.Duration(sec) * time.Second); return &t }

func TestPlanViewDependencyChips(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(
		domain.WorkflowNode{ID: "a", Position: 0, SubIssueNumber: 1, WorkerSessionID: "wa"},
		domain.WorkflowNode{ID: "b", Position: 1, SubIssueNumber: 2},
		domain.WorkflowNode{ID: "c", Position: 2, SubIssueNumber: 3, DependsOn: []domain.WorkflowNodeID{"a", "b"}},
	)}
	merged := sessionSnap(domain.StatusMerged, domain.ActivityIdle, func(s *Snapshot) {
		s.Facts.PRs = []domain.PRFacts{{URL: "pr", Number: 7, TargetBranch: "feat/19", Merged: true}}
	})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{
		"a": merged,
		"b": {Facts: domain.NodeFacts{IssueBranch: "feat/19", HasDeps: false}},
		"c": {Facts: domain.NodeFacts{IssueBranch: "feat/19", HasDeps: true, DepsIntegrated: false}},
	}}
	view, err := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	c := view.Nodes[2]
	if c.State != "waiting_deps" || len(c.Dependencies) != 2 {
		t.Fatalf("c = %+v", c)
	}
	if c.Dependencies[0].State != "integrated" || !c.Dependencies[0].Integrated || c.Dependencies[1].State != "queued" || c.Dependencies[1].Integrated {
		t.Fatalf("chips = %+v", c.Dependencies)
	}
	if view.Nodes[0].PR == nil || view.Nodes[0].PR.State != "merged" || view.Nodes[0].WorkerSessionID == nil {
		t.Fatalf("node a = %+v", view.Nodes[0])
	}
}

func TestRoundsNumberedPerReviewerAscending(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1", Kind: domain.WorkflowNodeWorker})}
	snap := sessionSnap(domain.StatusReviewPending, domain.ActivityIdle, func(s *Snapshot) {
		s.Review = &domain.Review{ID: "rev", Harness: "codex"}
		// Newest first, as the store returns them.
		s.Runs = []domain.ReviewRun{
			{ID: "r2", TargetSHA: "bbb", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictApproved, CreatedAt: t0.Add(2 * time.Minute), Body: "ok"},
			{ID: "r1", TargetSHA: "aaa", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictChangesRequested, CreatedAt: t0.Add(time.Minute), Body: "fix"},
		}
	})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": snap}}
	view, err := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	rv := view.Nodes[0].Reviewer
	if rv == nil || len(rv.Rounds) != 2 || rv.ReviewID != "rev" || rv.Agent != "codex" {
		t.Fatalf("reviewer = %+v", rv)
	}
	if rv.Rounds[0].Round != 1 || rv.Rounds[0].RunID != "r1" || rv.Rounds[0].Commit != "aaa" || rv.Rounds[1].Round != 2 || rv.Rounds[1].Commit != "bbb" {
		t.Fatalf("rounds = %+v", rv.Rounds)
	}
	if rv.State != "approved" {
		t.Fatalf("state = %s, want the newest verdict to decide", rv.State)
	}
}

func TestRuleChecksLegacyRun(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"})}
	snap := sessionSnap(domain.StatusReviewPending, domain.ActivityIdle, func(s *Snapshot) {
		s.Review = &domain.Review{ID: "rev"}
		s.Runs = []domain.ReviewRun{{ID: "old", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictApproved, CreatedAt: t0}}
	})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": snap}}
	view, _ := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	rv := view.Nodes[0].Reviewer
	if rv.RuleChecksAvailable || len(rv.Rounds[0].RuleChecks) != 0 || rv.Rounds[0].RuleChecks == nil {
		t.Fatalf("legacy run must report an empty, unavailable rule list: %+v", rv)
	}
	if rv.State != "approved" {
		t.Fatalf("a run without rule checks must not read as a failed review: %s", rv.State)
	}
}

func TestRuleChecksAttached(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"})}
	snap := sessionSnap(domain.StatusReviewPending, domain.ActivityIdle, func(s *Snapshot) {
		s.Review = &domain.Review{ID: "rev"}
		s.Runs = []domain.ReviewRun{{ID: "r1", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictChangesRequested, CreatedAt: t0, RuleChecks: []domain.ReviewRuleCheck{
			{ID: "AGENTS.md:57", Kind: domain.ReviewRuleKindProject, Source: "AGENTS.md", SourceLine: 57, Text: "no derived status", Status: domain.ReviewRuleStatusFailed},
		}}}
	})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": snap}}
	view, _ := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	rv := view.Nodes[0].Reviewer
	got := rv.Rounds[0].RuleChecks
	if !rv.RuleChecksAvailable || len(got) != 1 || got[0].ID != "AGENTS.md:57" || got[0].SourceLine != 57 || got[0].Status != "failed" || got[0].Kind != "project" {
		t.Fatalf("rule checks = %+v available=%v", got, rv.RuleChecksAvailable)
	}
}

func TestTotalsSumNodes(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(
		domain.WorkflowNode{ID: "a", Position: 0, WorkerSessionID: "wa"},
		domain.WorkflowNode{ID: "b", Position: 1, WorkerSessionID: "wb"},
	)}
	est := int64(100)
	st.plan.EstimateSeconds = &est
	st.node(0).EstimateSeconds = &est
	// Both nodes work in parallel for 100s; node a then waits 50s in review.
	st.segments = []seg{
		{node: "a", kind: "worker", state: "working", at: t0, end: endAt(100)},
		{node: "a", kind: "worker", state: "in_review", at: t0.Add(100 * time.Second), end: endAt(150)},
		{node: "b", kind: "worker", state: "working", at: t0, end: endAt(100)},
		{node: "b", kind: "worker", state: "stopped", at: t0.Add(100 * time.Second), end: endAt(900)},
		{node: "b", kind: "worker", state: "fixing", at: t0.Add(900 * time.Second), end: endAt(950)},
	}
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{
		"a": sessionSnap(domain.StatusWorking, domain.ActivityActive, nil),
		"b": sessionSnap(domain.StatusWorking, domain.ActivityActive, nil),
	}}
	usage := usageFake{
		"wa": {UncachedInputTokens: 100, CacheReadTokens: 300, OutputTokens: 10, CostNanos: 5, CostKind: domain.UsageCostReported},
		"wb": {UncachedInputTokens: 100, CacheReadTokens: 100, CacheWriteTokens: 100, OutputTokens: 20, CostNanos: 7, CostKind: domain.UsageCostCalculated},
	}
	svc := newService(st, ff, usage)
	view, err := svc.PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	var work, wait, rework int64
	for _, n := range view.Nodes {
		work += n.Timing.WorkSeconds
		wait += n.Timing.WaitSeconds
		rework += n.Timing.ReworkSeconds
	}
	tot := view.Totals
	if tot.AgentWorkSeconds != work || tot.WaitSeconds != wait || tot.ReworkSeconds != rework {
		t.Fatalf("table must add up to the issue total: nodes=%d/%d/%d totals=%+v", work, wait, rework, tot)
	}
	if work != 250 || wait != 50 || rework != 50 {
		t.Fatalf("work=%d wait=%d rework=%d (stopped 800s must be excluded)", work, wait, rework)
	}
	// Counted wall time: [0,150] and [900,950] = 200s, stopped gap excluded.
	if tot.IssueElapsedSeconds != 200 || tot.ParallelFactor != 1.25 {
		t.Fatalf("elapsed=%d parallel=%v", tot.IssueElapsedSeconds, tot.ParallelFactor)
	}
	if tot.EstimateSeconds == nil || *tot.EstimateSeconds != 100 || !tot.Overrun {
		t.Fatalf("estimate/overrun = %v %v", tot.EstimateSeconds, tot.Overrun)
	}
	if view.Nodes[0].Timing.Overrun {
		t.Fatalf("node a worked 100s of a 100s estimate: below 2x, got overrun=%v", view.Nodes[0].Timing.Overrun)
	}
	if !tot.Usage.Available || tot.Usage.UncachedInputTokens != 200 || tot.Usage.CacheReadTokens != 400 || tot.Usage.CostNanos != 12 || tot.Usage.CostKind != domain.UsageCostCalculated {
		t.Fatalf("usage totals = %+v", tot.Usage)
	}
	// 400 / (200 + 400 + 100)
	if got := tot.Usage.CacheHitRatio; got < 0.5714 || got > 0.5715 {
		t.Fatalf("cache hit ratio = %v", got)
	}
}

func TestParallelFactorZeroWhenNoElapsed(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a"})}
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{}}
	view, _ := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if view.Totals.ParallelFactor != 0 || view.Totals.IssueElapsedSeconds != 0 {
		t.Fatalf("totals = %+v", view.Totals)
	}
}

func TestUsageUnavailableWithoutWorkerOrEvents(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"}, domain.WorkflowNode{ID: "b", Position: 1})}
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{}}
	view, _ := newService(st, ff, usageFake{}).PlanByID(context.Background(), "plan1")
	for _, n := range view.Nodes {
		if n.Usage.Available || n.Usage.CostKind != "none" {
			t.Fatalf("usage = %+v", n.Usage)
		}
	}
	if view.Totals.Usage.Available {
		t.Fatal("no usage anywhere: totals must be unavailable")
	}
}

func TestIntegrableConditions(t *testing.T) {
	mk := func(checks bool, ci domain.CIState) NodeView {
		st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"})}
		snap := sessionSnap(domain.StatusApproved, domain.ActivityIdle, func(s *Snapshot) {
			s.Facts.PRs = []domain.PRFacts{{URL: "pr", TargetBranch: "feat/19", CI: ci, Review: domain.ReviewApproved, Mergeability: domain.MergeMergeable}}
			s.Facts.ChecksRan = checks
		})
		ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": snap}}
		view, _ := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
		return view.Nodes[0]
	}
	ok := mk(true, domain.CIPassing)
	if ok.State != "ready_to_integrate" || ok.PR == nil || ok.PR.Integrable != (IntegrableView{CI: true, Approved: true, NoConflicts: true, ChecksRan: true}) {
		t.Fatalf("ok = %+v pr=%+v", ok.State, ok.PR)
	}
	none := mk(false, domain.CIPassing)
	if none.PR.Integrable.ChecksRan || none.State == "ready_to_integrate" {
		t.Fatalf("no checks ran: %+v state=%s", none.PR.Integrable, none.State)
	}
}

func TestPlanSurvivesTerminatedWorker(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"}, domain.WorkflowNode{ID: "b", Position: 1})}
	st.segments = []seg{{node: "b", kind: "worker", state: "working", at: t0, end: endAt(10)}}
	term := sessionSnap(domain.StatusTerminated, domain.ActivityIdle, func(s *Snapshot) { s.Session.IsTerminated = true })
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": term}}
	view, err := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Nodes[0].State != "terminated" {
		t.Fatalf("archived worker: %s", view.Nodes[0].State)
	}
	// Node b's worker row was deleted (no worker, but it once ran).
	if view.Nodes[1].State != "terminated" || view.Nodes[1].WorkerSessionID != nil {
		t.Fatalf("deleted worker: %+v", view.Nodes[1])
	}
}

func TestPlanForSessionResolvesOrchestratorAndWorker(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"})}
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{}}
	svc := newService(st, ff, nil)
	if v, err := svc.PlanForSession(context.Background(), "orch"); err != nil || v.ID != "plan1" {
		t.Fatalf("orchestrator: %v %v", v.ID, err)
	}
	if v, err := svc.PlanForSession(context.Background(), "w1"); err != nil || v.ID != "plan1" {
		t.Fatalf("worker: %v %v", v.ID, err)
	}
}

func TestTimeOpenSegmentHasNilEnd(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a"})}
	st.segments = []seg{
		{node: "a", kind: "worker", state: "working", at: t0, end: endAt(100)},
		{node: "a", kind: "worker", state: "in_review", at: t0.Add(100 * time.Second)},
	}
	view, err := newService(st, &fakeFacts{}, nil).Time(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Segments) != 2 || view.Segments[0].EndedAt == nil || view.Segments[1].EndedAt != nil {
		t.Fatalf("segments = %+v", view.Segments)
	}
	if view.PerNode[0].WorkSeconds != 100 || view.PerNode[0].WaitSeconds != 900 || view.Totals.IssueElapsedSeconds != 1000 {
		t.Fatalf("time = %+v totals=%+v", view.PerNode, view.Totals)
	}
}

func orchSession(project domain.ProjectID, kind domain.SessionKind) domain.Session {
	s := domain.Session{}
	s.ID, s.ProjectID, s.Kind = "orch", project, kind
	return s
}

func TestPutPlanRejectsWorkerSessionAsOrchestrator(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore()}
	ff := &fakeFacts{sessions: map[domain.SessionID]domain.Session{"orch": orchSession("p1", domain.KindWorker), "other": orchSession("p2", domain.KindOrchestrator)}}
	svc := newService(st, ff, nil)
	for _, id := range []domain.SessionID{"orch", "other", "missing"} {
		_, err := svc.PutPlan(context.Background(), PutPlanInput{ProjectID: "p1", OrchestratorSessionID: id, IssueNumber: 1})
		assertAPIError(t, err, apierr.KindInvalid, "WORKFLOW_PLAN_INVALID")
	}
	if st.upserted != nil {
		t.Fatal("nothing may be stored for a rejected plan")
	}
}

func assertAPIError(t *testing.T, err error, kind apierr.Kind, code string) {
	t.Helper()
	var e *apierr.Error
	if !errors.As(err, &e) || e.Kind != kind || e.Code != code {
		t.Fatalf("err = %v, want %v/%s", err, kind, code)
	}
}

func okPutInput() PutPlanInput {
	return PutPlanInput{ProjectID: "p1", OrchestratorSessionID: "orch", IssueNumber: 19, Nodes: []PutNodeInput{
		{Kind: domain.WorkflowNodeWorker, SubIssueNumber: 41},
		{Kind: domain.WorkflowNodeWorker, SubIssueNumber: 42, DependsOn: []int{41}},
	}}
}

func TestPutPlanRejectsCycleAndUnknownDep(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore()}
	ff := &fakeFacts{sessions: map[domain.SessionID]domain.Session{"orch": orchSession("p1", domain.KindOrchestrator)}}
	svc := newService(st, ff, nil)
	cycle := okPutInput()
	cycle.Nodes[0].DependsOn = []int{42}
	_, err := svc.PutPlan(context.Background(), cycle)
	assertAPIError(t, err, apierr.KindInvalid, "WORKFLOW_PLAN_INVALID")
	unknown := okPutInput()
	unknown.Nodes[1].DependsOn = []int{99}
	_, err = svc.PutPlan(context.Background(), unknown)
	assertAPIError(t, err, apierr.KindInvalid, "WORKFLOW_PLAN_INVALID")
	dup := okPutInput()
	dup.Nodes[1].SubIssueNumber = 41
	_, err = svc.PutPlan(context.Background(), dup)
	assertAPIError(t, err, apierr.KindInvalid, "WORKFLOW_PLAN_INVALID")
	if st.upserted != nil {
		t.Fatal("invalid plans must not reach the store")
	}
}

func TestPutPlanRejectsNegativeEstimate(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore()}
	ff := &fakeFacts{sessions: map[domain.SessionID]domain.Session{"orch": orchSession("p1", domain.KindOrchestrator)}}
	in := okPutInput()
	neg := int64(-5)
	in.Nodes[0].EstimateSeconds = &neg
	_, err := newService(st, ff, nil).PutPlan(context.Background(), in)
	assertAPIError(t, err, apierr.KindInvalid, "WORKFLOW_PLAN_INVALID")
}

func TestPutPlanRemovingBoundNodeIs409(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(), upsertFn: func(domain.WorkflowPlanInput) (domain.WorkflowPlan, error) {
		return domain.WorkflowPlan{}, domain.ErrWorkflowNodeInUse
	}}
	ff := &fakeFacts{sessions: map[domain.SessionID]domain.Session{"orch": orchSession("p1", domain.KindOrchestrator)}}
	_, err := newService(st, ff, nil).PutPlan(context.Background(), okPutInput())
	assertAPIError(t, err, apierr.KindConflict, "WORKFLOW_NODE_IN_USE")
}

type reconcileSpy struct{ ids []domain.WorkflowPlanID }

func (r *reconcileSpy) ReconcilePlan(_ context.Context, id domain.WorkflowPlanID) error {
	r.ids = append(r.ids, id)
	return nil
}

func TestPutPlanBindsAlreadyRunningWorkers(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(
		domain.WorkflowNode{ID: "n1", SubIssueNumber: 41},
		domain.WorkflowNode{ID: "n2", SubIssueNumber: 42, Position: 1},
	)}
	ff := &fakeFacts{
		sessions: map[domain.SessionID]domain.Session{"orch": orchSession("p1", domain.KindOrchestrator)},
		worker:   map[int]domain.SessionID{41: "w41"},
		snaps:    map[domain.WorkflowNodeID]Snapshot{},
	}
	spy := &reconcileSpy{}
	svc := New(Deps{Store: st, Facts: ff, Reconciler: spy, Clock: func() time.Time { return t0 }})
	view, err := svc.PutPlan(context.Background(), okPutInput())
	if err != nil {
		t.Fatal(err)
	}
	if len(st.binds) != 1 || st.binds[0] != "w41" {
		t.Fatalf("binds = %v", st.binds)
	}
	if len(spy.ids) != 1 || spy.ids[0] != "plan1" {
		t.Fatalf("reconcile calls = %v", spy.ids)
	}
	if view.ID != "plan1" {
		t.Fatalf("view = %+v", view)
	}
}

func TestNodeViewUsesSessionStatus(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1", Kind: domain.WorkflowNodeWorker})}
	snap := sessionSnap(domain.StatusReviewPending, domain.ActivityIdle, func(s *Snapshot) { s.Session.DisplayStatus = "Checking" })
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": snap}}
	view, err := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	if got := view.Nodes[0].DisplayStatus; got != "Checking" {
		t.Fatalf("displayStatus = %q, want Checking", got)
	}
}

func TestNodeViewWithoutSessionHasNoStatus(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", Kind: domain.WorkflowNodeWorker})}
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": {Facts: domain.NodeFacts{IssueBranch: "feat/19"}}}}
	view, err := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	if got := view.Nodes[0].DisplayStatus; got != "" {
		t.Fatalf("displayStatus = %q, want empty", got)
	}
	if got := view.Nodes[0].Reviewer.Status; got != "no_pr" {
		t.Fatalf("reviewer status = %q, want no_pr", got)
	}
}

func TestReviewerViewUsesSessionReviewerStatus(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1", Kind: domain.WorkflowNodeWorker})}
	snap := sessionSnap(domain.StatusReviewPending, domain.ActivityIdle, func(s *Snapshot) {
		s.Session.ReviewerStatus = "scheduled"
		s.Facts.PRs = []domain.PRFacts{{URL: "pr", Number: 7, TargetBranch: "feat/19"}}
	})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": snap}}
	view, err := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	rv := view.Nodes[0].Reviewer
	if rv == nil || rv.Status != "scheduled" {
		t.Fatalf("reviewer = %+v, want status scheduled", rv)
	}
}

func TestNodeViewCarriesPendingReport(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(
		domain.WorkflowNode{ID: "a", WorkerSessionID: "w1", Kind: domain.WorkflowNodeWorker},
		domain.WorkflowNode{ID: "b", WorkerSessionID: "w2", Kind: domain.WorkflowNodeWorker},
	)}
	withReport := sessionSnap(domain.StatusWorking, domain.ActivityIdle, func(s *Snapshot) {
		s.Session.PendingReport = &domain.PendingReport{State: domain.ReportNeedsInput, Note: "which schema?"}
	})
	without := sessionSnap(domain.StatusWorking, domain.ActivityIdle, nil)
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": withReport, "b": without}}
	view, err := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	if got := view.Nodes[0].PendingReport; got == nil || got.Note != "which schema?" || got.State != domain.ReportNeedsInput {
		t.Fatalf("pendingReport = %+v", got)
	}
	if view.Nodes[1].PendingReport != nil {
		t.Fatalf("pendingReport = %+v, want nil", view.Nodes[1].PendingReport)
	}
}

func terminatedOrchWaiting() domain.Session {
	s := orchWithActivity(domain.ActivityWaitingInput)
	s.IsTerminated = true
	return s
}

func TestPlanOrchestratorWaitingFollowsOrchestratorActivity(t *testing.T) {
	cases := []struct {
		name     string
		sessions map[domain.SessionID]domain.Session
		want     bool
	}{
		{"waiting input", map[domain.SessionID]domain.Session{"orch": orchWithActivity(domain.ActivityWaitingInput)}, true},
		{"idle", map[domain.SessionID]domain.Session{"orch": orchWithActivity(domain.ActivityIdle)}, false},
		{"active", map[domain.SessionID]domain.Session{"orch": orchWithActivity(domain.ActivityActive)}, false},
		{"missing", nil, false},
		{"terminated", map[domain.SessionID]domain.Session{"orch": terminatedOrchWaiting()}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", Kind: domain.WorkflowNodeWorker})}
			ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": {}}, sessions: c.sessions}
			view, err := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
			if err != nil {
				t.Fatal(err)
			}
			if view.OrchestratorWaiting != c.want {
				t.Fatalf("orchestratorWaiting = %v, want %v", view.OrchestratorWaiting, c.want)
			}
		})
	}
}

func orchWithActivity(act domain.ActivityState) domain.Session {
	var s domain.Session
	s.ID = "orch"
	s.Activity.State = act
	return s
}

func TestBuildReviewerReportsTheFailingStreak(t *testing.T) {
	failed := func(minute int, reason domain.ReviewFailureReason) domain.ReviewRun {
		ended := t0.Add(time.Duration(minute)*time.Minute + time.Second)
		return domain.ReviewRun{Status: domain.ReviewRunFailed, FailureReason: reason, CreatedAt: t0.Add(time.Duration(minute) * time.Minute), EndedAt: &ended}
	}
	verdicted := func(minute int, verdict domain.ReviewVerdict) domain.ReviewRun {
		return domain.ReviewRun{Status: domain.ReviewRunCompleted, Verdict: verdict, CreatedAt: t0.Add(time.Duration(minute) * time.Minute)}
	}
	unended := failed(1, domain.ReviewFailureNone)
	unended.EndedAt = nil

	// Runs are newest first, as the store returns them.
	tests := []struct {
		name  string
		runs  []domain.ReviewRun
		count int
		last  *ReviewerFailureView
	}{
		{name: "no runs"},
		{
			name: "three failed",
			runs: []domain.ReviewRun{
				failed(3, domain.ReviewFailureTurnEndedWithoutSubmit),
				failed(2, domain.ReviewFailureTimedOut),
				failed(1, domain.ReviewFailureLaunchFailed),
			},
			count: 3,
			last:  &ReviewerFailureView{Reason: "turn_ended_without_submit", At: t0.Add(3*time.Minute + time.Second)},
		},
		{
			name: "only after the newest verdict",
			runs: []domain.ReviewRun{
				failed(4, domain.ReviewFailureTimedOut),
				failed(3, domain.ReviewFailureProcessExited),
				verdicted(2, domain.VerdictApproved),
				failed(1, domain.ReviewFailureLaunchFailed),
			},
			count: 2,
			last:  &ReviewerFailureView{Reason: "timed_out", At: t0.Add(4*time.Minute + time.Second)},
		},
		{
			name: "a verdict resets the streak",
			runs: []domain.ReviewRun{
				verdicted(3, domain.VerdictChangesRequested),
				failed(2, domain.ReviewFailureTimedOut),
				failed(1, domain.ReviewFailureTimedOut),
			},
		},
		{
			name: "running and cancelled are not failures",
			runs: []domain.ReviewRun{
				{Status: domain.ReviewRunRunning, CreatedAt: t0.Add(3 * time.Minute)},
				{Status: domain.ReviewRunCancelled, CreatedAt: t0.Add(2 * time.Minute)},
				failed(1, domain.ReviewFailureNeverStarted),
			},
			count: 1,
			last:  &ReviewerFailureView{Reason: "never_started", At: t0.Add(time.Minute + time.Second)},
		},
		{
			name:  "unended run without a reason uses its creation time",
			runs:  []domain.ReviewRun{unended},
			count: 1,
			last:  &ReviewerFailureView{At: t0.Add(time.Minute)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rv := (&Service{}).buildReviewer(Snapshot{Review: &domain.Review{ID: "rev"}, Runs: tt.runs})
			if rv.FailedAttempts != tt.count {
				t.Fatalf("failed attempts = %d, want %d", rv.FailedAttempts, tt.count)
			}
			if !reflect.DeepEqual(rv.LastFailure, tt.last) {
				t.Fatalf("last failure = %+v, want %+v", rv.LastFailure, tt.last)
			}
		})
	}
}

func TestBuildReviewerExposesDeniedCommands(t *testing.T) {
	labels := []string{"git push", "curl"}
	runs := []domain.ReviewRun{
		{ID: "run-2", Status: domain.ReviewRunFailed, FailureReason: domain.ReviewFailureTurnEndedWithoutSubmit, DeniedCommandCount: 4, DeniedCommands: labels, CreatedAt: time.Unix(2, 0)},
		{ID: "run-1", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictApproved, DeniedCommandCount: 1, DeniedCommands: labels[1:], CreatedAt: time.Unix(1, 0)},
	}
	rv := (&Service{}).buildReviewer(Snapshot{Review: &domain.Review{ID: "rev"}, Runs: runs})
	if rv.LastFailure == nil || rv.LastFailure.DeniedCommandCount != 4 || !reflect.DeepEqual(rv.LastFailure.DeniedCommands, labels) {
		t.Fatalf("last failure = %+v", rv.LastFailure)
	}
	if len(rv.Rounds) != 1 || rv.Rounds[0].DeniedCommandCount != 1 || !reflect.DeepEqual(rv.Rounds[0].DeniedCommands, labels[1:]) {
		t.Fatalf("rounds = %+v", rv.Rounds)
	}
}

// The sub-PR merged while the worker was still applying changes: the node stays
// integrated and says the worker is still active (issue #107).
func TestPlanViewWorkerActiveAfterIntegration(t *testing.T) {
	merged := func(activity domain.ActivityState, terminated, isMerged bool) Snapshot {
		return sessionSnap(domain.StatusMerged, activity, func(s *Snapshot) {
			s.Session.IsTerminated = terminated
			s.Facts.PRs = []domain.PRFacts{{URL: "pr", TargetBranch: "feat/19", Merged: isMerged}}
		})
	}
	for _, tc := range []struct {
		name string
		snap Snapshot
		want bool
	}{
		{name: "merged and working", snap: merged(domain.ActivityActive, false, true), want: true},
		{name: "merged and idle", snap: merged(domain.ActivityIdle, false, true)},
		{name: "merged and terminated", snap: merged(domain.ActivityActive, true, true)},
		{name: "open and working", snap: merged(domain.ActivityActive, false, false)},
	} {
		st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"})}
		view, err := newService(st, &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": tc.snap}}, nil).PlanByID(context.Background(), "plan1")
		if err != nil {
			t.Fatal(err)
		}
		if got := view.Nodes[0].ActiveAfterIntegration; got != tc.want {
			t.Errorf("%s: activeAfterIntegration = %v, want %v", tc.name, got, tc.want)
		}
		if tc.want && (view.Nodes[0].State != "integrated" || fingerprint("integrated", tc.snap) == fingerprint("integrated", merged(domain.ActivityIdle, false, true))) {
			t.Errorf("%s: the node must stay integrated and publish the change", tc.name)
		}
	}
}

func TestStateSinceKeepsTheMomentAFinalStateStarted(t *testing.T) {
	closed := func(state string, from, to int) domain.WorkflowSegment {
		return domain.WorkflowSegment{SubjectKind: domain.SegmentSubjectWorker, State: state, StartedAt: *endAt(from), EndedAt: endAt(to)}
	}
	got := stateSince(domain.WorkflowNode{}, []domain.WorkflowSegment{
		closed("in_review", 0, 100), closed("integrated", 100, 100), closed("integrated", 500, 500),
	})
	if !got.Equal(*endAt(100)) {
		t.Fatalf("stateSince = %v, want the integration time", got)
	}
}

func TestPlanOwnedByAnotherOrchestratorMapsToConflict(t *testing.T) {
	err := mapStoreError(&domain.WorkflowIssueOwnedError{IssueNumber: 19, Owner: "p1-1"})
	assertAPIError(t, err, apierr.KindConflict, "WORKFLOW_ISSUE_OWNED")
	if !strings.Contains(err.Error(), "p1-1") {
		t.Fatalf("message %q does not name the owner", err)
	}
}
