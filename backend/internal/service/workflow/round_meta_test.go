package workflow

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestRoundCarriesReviewerHarnessModelAndThreads(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"})}
	snap := sessionSnap(domain.StatusReviewPending, domain.ActivityIdle, func(s *Snapshot) {
		s.Review = &domain.Review{ID: "rev", Harness: "codex"}
		s.Runs = []domain.ReviewRun{
			{ID: "r2", Harness: "claude-code", ReviewerModel: "", GithubReviewID: "", TriggerSource: domain.ReviewTriggerAuto,
				Status: domain.ReviewRunCompleted, Verdict: domain.VerdictApproved, CreatedAt: t0.Add(2 * time.Minute)},
			{ID: "r1", Harness: "codex", ReviewerModel: "gpt-5", GithubReviewID: "9001", TriggerSource: domain.ReviewTriggerAgent,
				Status: domain.ReviewRunCompleted, Verdict: domain.VerdictChangesRequested, CreatedAt: t0.Add(time.Minute)},
		}
		s.ThreadsByReview = map[string][]string{"9001": {"T1", "T2"}}
	})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": snap}}
	view, err := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	rounds := view.Nodes[0].Reviewer.Rounds
	if rounds[0].RunID != "r1" || rounds[0].ReviewerHarness != "codex" || rounds[0].ReviewerModel != "gpt-5" || rounds[0].GithubReviewID != "9001" ||
		rounds[0].TriggerSource != "agent" || !reflect.DeepEqual(rounds[0].ThreadIDs, []string{"T1", "T2"}) {
		t.Fatalf("round 1 = %+v", rounds[0])
	}
	if rounds[1].ReviewerModel != "" || rounds[1].GithubReviewID != "" || len(rounds[1].ThreadIDs) != 0 || rounds[1].ReviewerHarness != "claude-code" {
		t.Fatalf("round 2 must carry only what is known: %+v", rounds[1])
	}
}

func TestReviewerUsageIsReportedUnavailable(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"})}
	snap := sessionSnap(domain.StatusReviewPending, domain.ActivityIdle, func(s *Snapshot) {
		s.Review = &domain.Review{ID: "rev"}
	})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": snap}}
	view, _ := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	u := view.Nodes[0].Reviewer.Usage
	if u == nil || u.Available || u.CostKind != "none" {
		t.Fatalf("reviewer usage = %+v, want an explicit unavailable marker", u)
	}
}
