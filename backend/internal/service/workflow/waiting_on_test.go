package workflow

import (
	"context"
	"reflect"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func waitingPlan(status domain.WorkflowPlanStatus) domain.WorkflowPlan {
	return domain.WorkflowPlan{IssueBranch: "feat/9", Status: status, Nodes: []domain.WorkflowNode{
		{ID: "n3", SubIssueNumber: 3, WorkerSessionID: "w3"},
		{ID: "n4", SubIssueNumber: 4, WorkerSessionID: "w4"},
		{ID: "n5", SubIssueNumber: 5},
		{ID: "n6", SubIssueNumber: 6, DependsOn: []domain.WorkflowNodeID{"n3", "n4", "n5"}},
		{ID: "n7", SubIssueNumber: 7},
	}}
}

func TestWaitingOnListsDependenciesNotMergedIntoTheIssueBranch(t *testing.T) {
	src := &srcFake{prs: map[domain.SessionID][]domain.PRFacts{
		"w3": {{URL: "p3", TargetBranch: "feat/9", Merged: true}},
		"w4": {{URL: "p4", TargetBranch: "main", Merged: true}},
	}}
	r := NewSnapshotReader(src)
	plans := []domain.WorkflowPlan{waitingPlan(domain.WorkflowPlanRunning)}

	got, inPlan, err := r.WaitingOn(context.Background(), plans, 6)
	if err != nil || !inPlan || !reflect.DeepEqual(got, []int{4, 5}) {
		t.Fatalf("WaitingOn(6) = %v, %t, %v; want [4 5] (merged into main is not the issue branch; no worker yet)", got, inPlan, err)
	}
	got, inPlan, err = r.WaitingOn(context.Background(), plans, 7)
	if err != nil || !inPlan || len(got) != 0 {
		t.Fatalf("WaitingOn(7) = %v, %t, %v; want no dependencies", got, inPlan, err)
	}
	if _, inPlan, _ := r.WaitingOn(context.Background(), plans, 99); inPlan {
		t.Fatal("an issue outside the plan was found in it")
	}
}

func TestWaitingOnIgnoresFinishedPlans(t *testing.T) {
	r := NewSnapshotReader(&srcFake{})
	for _, status := range []domain.WorkflowPlanStatus{domain.WorkflowPlanIntegrated, domain.WorkflowPlanAbandoned} {
		if _, inPlan, _ := r.WaitingOn(context.Background(), []domain.WorkflowPlan{waitingPlan(status)}, 6); inPlan {
			t.Fatalf("a %s plan still gates its nodes", status)
		}
	}
}
