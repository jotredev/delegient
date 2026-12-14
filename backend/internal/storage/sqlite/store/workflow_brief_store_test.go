package store_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestWorkflowNodeBriefRoundTripAndKeep(t *testing.T) {
	ctx := context.Background()
	s, orch := wfSeed(t)
	in := wfInput("p1", orch.ID)
	brief := &domain.WorkflowNodeBrief{
		Body: "Add the login form.",
		Criteria: []domain.WorkflowCriterion{
			{Text: "form validates email", HowChecked: "unit test", Status: domain.CriterionMet},
			{Text: "keyboard reachable"},
		},
		PlannedFiles: []string{"src/login.tsx", "src/login.test.tsx"},
	}
	in.Nodes[0].Brief = brief
	plan, err := s.UpsertWorkflowPlan(ctx, in, wfNow)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plan.Nodes[0].Brief, brief) {
		t.Fatalf("brief = %+v, want %+v", plan.Nodes[0].Brief, brief)
	}
	if plan.Nodes[1].Brief != nil {
		t.Fatalf("node without a brief carries %+v", plan.Nodes[1].Brief)
	}

	// Re-submitting without a brief keeps the stored one.
	in.Nodes[0].Brief = nil
	plan, err = s.UpsertWorkflowPlan(ctx, in, wfNow.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plan.Nodes[0].Brief, brief) {
		t.Fatalf("omitted brief lost the stored one: %+v", plan.Nodes[0].Brief)
	}

	// A new brief replaces it and records the criterion result.
	next := &domain.WorkflowNodeBrief{Body: "v2", Criteria: []domain.WorkflowCriterion{{Text: "x", Status: domain.CriterionUnmet}}}
	in.Nodes[0].Brief = next
	plan, err = s.UpsertWorkflowPlan(ctx, in, wfNow.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plan.Nodes[0].Brief, &domain.WorkflowNodeBrief{Body: "v2", Criteria: next.Criteria, PlannedFiles: []string{}}) {
		t.Fatalf("replaced brief = %+v", plan.Nodes[0].Brief)
	}
}

func TestWorkflowNodeBriefValidation(t *testing.T) {
	s, orch := wfSeed(t)
	in := wfInput("p1", orch.ID)
	in.Nodes[0].Brief = &domain.WorkflowNodeBrief{Criteria: []domain.WorkflowCriterion{{Text: "x", Status: "maybe"}}}
	if _, err := s.UpsertWorkflowPlan(context.Background(), in, wfNow); err == nil {
		t.Fatal("unknown criterion status accepted")
	}
	in.Nodes[0].Brief = &domain.WorkflowNodeBrief{Criteria: []domain.WorkflowCriterion{{Text: "  "}}}
	if _, err := s.UpsertWorkflowPlan(context.Background(), in, wfNow); err == nil {
		t.Fatal("empty criterion accepted")
	}
}
