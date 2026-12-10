package workflow

import (
	"context"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestPlannedAgentShowsUntilWorkerIsBound(t *testing.T) {
	planned := func(n domain.WorkflowNode) domain.WorkflowNode {
		n.PlannedAgent, n.PlannedModel, n.PlannedEffort = "codex", "gpt-5", "high"
		return n
	}
	bound := planned(domain.WorkflowNode{ID: "b", SubIssueNumber: 2, WorkerSessionID: "w1"})
	st := &planStore{fakeStore: newFakeStore(
		planned(domain.WorkflowNode{ID: "a", SubIssueNumber: 1}),
		bound,
		domain.WorkflowNode{ID: "c", SubIssueNumber: 3},
	)}
	real := sessionSnap(domain.StatusWorking, domain.ActivityActive, func(s *Snapshot) {
		s.Session.Harness = "claude-code"
		s.Session.Metadata.Model = "opus"
		s.Session.Metadata.Effort = "max"
	})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": {}, "b": real, "c": {}}}
	view, err := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	if n := view.Nodes[0]; n.Agent != "codex" || n.Model != "gpt-5" || n.Effort != "high" {
		t.Fatalf("planned values must show before binding: %+v", n)
	}
	if n := view.Nodes[1]; n.Agent != "claude-code" || n.Model != "opus" || n.Effort != "max" {
		t.Fatalf("the session's real values must win: %+v", n)
	}
	if n := view.Nodes[2]; n.Agent != "" || n.Model != "" || n.Effort != "" {
		t.Fatalf("no plan and no worker stays empty as today: %+v", n)
	}
}

func TestPutPlanIgnoresUnknownAgent(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", SubIssueNumber: 1})}
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": {}}}
	ff.sessions = map[domain.SessionID]domain.Session{"orch": {ID: "orch", Kind: domain.KindOrchestrator, ProjectID: "p1"}}
	in := domain.WorkflowPlanInput{ProjectID: "p1", OrchestratorSessionID: "orch", IssueNumber: 19, Nodes: []domain.WorkflowNodeInput{
		{Kind: domain.WorkflowNodeWorker, SubIssueNumber: 1, PlannedAgent: "not-a-harness", PlannedModel: "m"},
		{Kind: domain.WorkflowNodeWorker, SubIssueNumber: 2, PlannedAgent: string(domain.AllHarnesses[0])},
	}}
	if _, err := newService(st, ff, nil).PutPlan(context.Background(), in); err != nil {
		t.Fatalf("an unknown agent must never be rejected: %v", err)
	}
	got := st.upserted.Nodes
	if got[0].PlannedAgent != "" || got[0].PlannedModel != "m" || got[1].PlannedAgent != string(domain.AllHarnesses[0]) {
		t.Fatalf("upserted nodes = %+v", got)
	}
}
