package workflow

import (
	"context"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestNodeViewCarriesBrief(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(
		domain.WorkflowNode{ID: "a", SubIssueNumber: 1, Brief: &domain.WorkflowNodeBrief{
			Body:         "Do the thing",
			Criteria:     []domain.WorkflowCriterion{{Text: "it works", HowChecked: "test", Status: domain.CriterionMet}, {Text: "docs"}},
			PlannedFiles: []string{"a.go"},
		}},
		domain.WorkflowNode{ID: "b", SubIssueNumber: 2},
	)}
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": {}, "b": {}}}
	view, err := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	b := view.Nodes[0].Brief
	if b == nil || b.Body != "Do the thing" || len(b.Criteria) != 2 || b.Criteria[0].Status != "met" || b.Criteria[0].HowChecked != "test" ||
		b.Criteria[1].Status != "" || len(b.PlannedFiles) != 1 || b.PlannedFiles[0] != "a.go" {
		t.Fatalf("brief = %+v", b)
	}
	if view.Nodes[1].Brief != nil {
		t.Fatalf("a node without a brief must report none, got %+v", view.Nodes[1].Brief)
	}
}

func TestPutPlanPassesBriefThrough(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", SubIssueNumber: 1})}
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": {}}}
	in := domain.WorkflowPlanInput{ProjectID: "p1", OrchestratorSessionID: "orch", IssueNumber: 19,
		Nodes: []domain.WorkflowNodeInput{{Kind: domain.WorkflowNodeWorker, SubIssueNumber: 1, Brief: &domain.WorkflowNodeBrief{Body: "x"}}}}
	ff.sessions = map[domain.SessionID]domain.Session{"orch": {ID: "orch", Kind: domain.KindOrchestrator, ProjectID: "p1"}}
	if _, err := newService(st, ff, nil).PutPlan(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if st.upserted == nil || st.upserted.Nodes[0].Brief == nil || st.upserted.Nodes[0].Brief.Body != "x" {
		t.Fatalf("upserted = %+v", st.upserted)
	}
}
