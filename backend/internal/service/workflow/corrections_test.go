package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// A correction reopens its part, but what it already integrated still satisfies
// the parts that depend on it.
func TestPlanViewKeepsADependencySatisfiedDuringItsCorrection(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(
		domain.WorkflowNode{ID: "a", Position: 0, SubIssueNumber: 20, WorkerSessionID: "wa"},
		domain.WorkflowNode{ID: "b", Position: 1, SubIssueNumber: 21, WorkerSessionID: "wb", DependsOn: []domain.WorkflowNodeID{"a"}},
	)}
	src := &srcFake{
		sessions: map[domain.SessionID]domain.Session{"wa": workerSession("wa", domain.StatusPROpen), "wb": workerSession("wb", domain.StatusPROpen)},
		prs: map[domain.SessionID][]domain.PRFacts{"wa": {
			{URL: "pa", TargetBranch: "feat/19", Merged: true},
			{URL: "pa-fix", TargetBranch: "feat/19", CI: domain.CIPending},
		}},
	}
	svc := New(Deps{Store: st, Facts: NewSnapshotReader(src), Clock: func() time.Time { return t0 }})
	view, err := svc.PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	dep := view.Nodes[1].Dependencies[0]
	if dep.State != "waiting_ci" || !dep.Integrated {
		t.Fatalf("dependency = %+v, want waiting_ci and already integrated", dep)
	}
}

// merge-sub refuses a sub-PR with an unresolved human thread, so its part is
// not ready to integrate either.
func TestSnapshotIsNotReadyWhileAHumanThreadIsOpen(t *testing.T) {
	plan := domain.WorkflowPlan{IssueBranch: "feat/19", Nodes: []domain.WorkflowNode{{ID: "a", WorkerSessionID: "wa"}}}
	for name, tc := range map[string]struct {
		comment domain.PullRequestComment
		want    domain.WorkflowNodeState
	}{
		"human":    {domain.PullRequestComment{ID: "c", ThreadID: "T"}, domain.NodeInReview},
		"resolved": {domain.PullRequestComment{ID: "c", ThreadID: "T", Resolved: true}, domain.NodeReadyToIntegrate},
		"bot":      {domain.PullRequestComment{ID: "c", ThreadID: "T", IsBot: true}, domain.NodeReadyToIntegrate},
	} {
		src := commentSrc{
			srcFake: &srcFake{
				sessions: map[domain.SessionID]domain.Session{"wa": workerSession("wa", domain.StatusPROpen)},
				prs:      map[domain.SessionID][]domain.PRFacts{"wa": {{URL: "pa", TargetBranch: "feat/19", CI: domain.CIPassing, Mergeability: domain.MergeMergeable}}},
				checks:   map[string][]domain.PullRequestCheck{"pa": {{Name: "build"}}},
			},
			comments: map[string][]domain.PullRequestComment{"pa": {tc.comment}},
		}
		snap, err := NewSnapshotReader(src).Snapshot(context.Background(), plan.Nodes[0], plan, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := snap.State(); got != tc.want {
			t.Errorf("%s: state = %s, want %s", name, got, tc.want)
		}
	}
}

// merge-sub refuses while any reviewer's latest verdict on the head asks for
// changes, so another reviewer's later approval does not make the part ready.
func TestSnapshotKeepsAChangeRequestAnotherReviewerDidNotLift(t *testing.T) {
	plan := domain.WorkflowPlan{IssueBranch: "feat/19", Nodes: []domain.WorkflowNode{{ID: "a", WorkerSessionID: "wa"}}}
	src := &srcFake{
		sessions: map[domain.SessionID]domain.Session{"wa": workerSession("wa", domain.StatusPROpen)},
		prs:      map[domain.SessionID][]domain.PRFacts{"wa": {{URL: "pa", TargetBranch: "feat/19", HeadSHA: "h", CI: domain.CIPassing, Mergeability: domain.MergeMergeable}}},
		checks:   map[string][]domain.PullRequestCheck{"pa": {{Name: "build"}}},
		review:   map[domain.SessionID]domain.Review{"wa": {ID: "codex"}},
		runs: map[domain.SessionID][]domain.ReviewRun{"wa": {
			{ID: "r2", ReviewID: "codex", Harness: "codex", PRURL: "pa", TargetSHA: "h", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictApproved},
			{ID: "r1", ReviewID: "claude", Harness: "claude-code", PRURL: "pa", TargetSHA: "h", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictChangesRequested},
		}},
	}
	snap, err := NewSnapshotReader(src).Snapshot(context.Background(), plan.Nodes[0], plan, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := snap.State(); got == domain.NodeReadyToIntegrate {
		t.Fatalf("state = %s with a change request still standing", got)
	}
}

// The same reviewer reviews every PR of a session: what it says about another
// PR neither lifts a request on this one nor holds it.
func TestSnapshotReadsOnlyTheSubPRsReviews(t *testing.T) {
	plan := domain.WorkflowPlan{IssueBranch: "feat/19", Nodes: []domain.WorkflowNode{{ID: "a", WorkerSessionID: "wa"}}}
	run := func(id, prURL string, status domain.ReviewRunStatus, verdict domain.ReviewVerdict) domain.ReviewRun {
		return domain.ReviewRun{ID: id, ReviewID: "rev", Harness: "codex", PRURL: prURL, TargetSHA: "h", Status: status, Verdict: verdict}
	}
	for name, tc := range map[string]struct {
		runs []domain.ReviewRun
		want domain.WorkflowNodeState
	}{
		"approval elsewhere": {[]domain.ReviewRun{
			run("r2", "pb", domain.ReviewRunCompleted, domain.VerdictApproved),
			run("r1", "pa", domain.ReviewRunCompleted, domain.VerdictChangesRequested),
		}, domain.NodeInReview},
		"pass elsewhere": {[]domain.ReviewRun{run("r1", "pb", domain.ReviewRunRunning, domain.VerdictNone)}, domain.NodeReadyToIntegrate},
		"pass here":      {[]domain.ReviewRun{run("r1", "pa", domain.ReviewRunRunning, domain.VerdictNone)}, domain.NodeInReview},
	} {
		src := &srcFake{
			sessions: map[domain.SessionID]domain.Session{"wa": workerSession("wa", domain.StatusPROpen)},
			prs:      map[domain.SessionID][]domain.PRFacts{"wa": {{URL: "pa", TargetBranch: "feat/19", HeadSHA: "h", CI: domain.CIPassing, Mergeability: domain.MergeMergeable}}},
			checks:   map[string][]domain.PullRequestCheck{"pa": {{Name: "build"}}},
			review:   map[domain.SessionID]domain.Review{"wa": {ID: "rev"}},
			runs:     map[domain.SessionID][]domain.ReviewRun{"wa": tc.runs},
		}
		snap, err := NewSnapshotReader(src).Snapshot(context.Background(), plan.Nodes[0], plan, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := snap.State(); got != tc.want {
			t.Errorf("%s: state = %s, want %s", name, got, tc.want)
		}
	}
}
