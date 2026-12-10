package workflow

import (
	"context"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestE2ENodeHasReviewerLaneAndWorkerBinding(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(
		domain.WorkflowNode{ID: "e", Kind: domain.WorkflowNodeE2E, SubIssueNumber: 9, WorkerSessionID: "w1"},
		domain.WorkflowNode{ID: "s", Kind: domain.WorkflowNodeSync, SubIssueNumber: 10},
	)}
	snap := sessionSnap(domain.StatusReviewPending, domain.ActivityIdle, func(s *Snapshot) {
		s.Review = &domain.Review{ID: "rev", Harness: "codex"}
	})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"e": snap, "s": {}}}
	view, err := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	if rv := view.Nodes[0].Reviewer; rv == nil || rv.Agent != "codex" || rv.ReviewID != "rev" {
		t.Fatalf("an e2e node is a worker with a reviewer: %+v", view.Nodes[0].Reviewer)
	}
	if view.Nodes[1].Reviewer != nil {
		t.Fatalf("a sync node has no reviewer lane: %+v", view.Nodes[1].Reviewer)
	}
}

func TestPutPlanBindsAnExistingWorkerToAnE2ENode(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "e", Kind: domain.WorkflowNodeE2E, SubIssueNumber: 9})}
	ff := &fakeFacts{
		snaps:    map[domain.WorkflowNodeID]Snapshot{"e": {}},
		sessions: map[domain.SessionID]domain.Session{"orch": {ID: "orch", Kind: domain.KindOrchestrator, ProjectID: "p1"}},
		worker:   map[int]domain.SessionID{9: "w9"},
	}
	in := domain.WorkflowPlanInput{ProjectID: "p1", OrchestratorSessionID: "orch", IssueNumber: 19,
		Nodes: []domain.WorkflowNodeInput{{Kind: domain.WorkflowNodeE2E, SubIssueNumber: 9}}}
	if _, err := newService(st, ff, nil).PutPlan(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if len(st.binds) != 1 || st.binds[0] != "w9" {
		t.Fatalf("bindings = %v, want the e2e node bound to its worker", st.binds)
	}
}
