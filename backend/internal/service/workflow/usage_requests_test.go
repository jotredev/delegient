package workflow

import (
	"context"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestUsageViewCarriesRequestCounts(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(
		domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"},
		domain.WorkflowNode{ID: "b", WorkerSessionID: "w2"},
		domain.WorkflowNode{ID: "c"},
	)}
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{
		"a": sessionSnap(domain.StatusWorking, domain.ActivityActive, nil),
		"b": sessionSnap(domain.StatusWorking, domain.ActivityActive, nil),
		"c": {},
	}}
	usage := usageFake{
		"w1": {Requests: 12, OutputTokens: 5, CostKind: domain.UsageCostReported},
		"w2": {Requests: 30, OutputTokens: 7, CostKind: domain.UsageCostReported},
	}
	view, err := newService(st, ff, usage).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Nodes[0].Usage.Requests != 12 || view.Nodes[1].Usage.Requests != 30 {
		t.Fatalf("node requests = %d, %d", view.Nodes[0].Usage.Requests, view.Nodes[1].Usage.Requests)
	}
	if view.Nodes[2].Usage.Available || view.Nodes[2].Usage.Requests != 0 {
		t.Fatalf("a node with no usage must report none: %+v", view.Nodes[2].Usage)
	}
	if view.Totals.Usage.Requests != 42 {
		t.Fatalf("total requests = %d, want 42", view.Totals.Usage.Requests)
	}
}
