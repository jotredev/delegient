package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

type projectConfigs map[domain.ProjectID]domain.ProjectConfig

func (p projectConfigs) ProjectConfig(_ context.Context, id domain.ProjectID) (domain.ProjectConfig, bool, error) {
	c, ok := p[id]
	return c, ok, nil
}

func plannedService(st *planStore, ff *fakeFacts, cfg ProjectConfigReader) *Service {
	return New(Deps{Store: st, Facts: ff, Projects: cfg, Clock: func() time.Time { return t0.Add(1000 * time.Second) }})
}

func TestPlannedReviewerAgentBeforeFirstReview(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(
		domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"},
		domain.WorkflowNode{ID: "b"},
	)}
	st.plan.IssueBranch = ""
	codexWorker := sessionSnap(domain.StatusWorking, domain.ActivityActive, func(s *Snapshot) { s.Session.Harness = domain.HarnessCodex })
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": codexWorker, "b": {}}}

	// Outside an issue branch the project's AutoReview plans the reviewer it
	// resolves for the worker's agent.
	cfg := projectConfigs{"p1": {AutoReview: true}}
	view, err := plannedService(st, ff, cfg).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	rv := view.Nodes[0].Reviewer
	if rv == nil || rv.Agent != "" || rv.PlannedAgent != "codex" {
		t.Fatalf("worker with a known agent: reviewer = %+v", rv)
	}
	if got := view.Nodes[1].Reviewer; got == nil || got.PlannedAgent != "" {
		t.Fatalf("no worker yet and no configured reviewer: the harness is unknown, not guessed: %+v", got)
	}

	// A configured reviewer is known even before the worker starts.
	cfg = projectConfigs{"p1": {AutoReview: true, Reviewers: []domain.ReviewerConfig{{Harness: domain.ReviewerOpenCode}}}}
	view, _ = plannedService(st, ff, cfg).PlanByID(context.Background(), "plan1")
	if view.Nodes[1].Reviewer.PlannedAgent != "opencode" || view.Nodes[0].Reviewer.PlannedAgent != "opencode" {
		t.Fatalf("configured reviewer: %+v / %+v", view.Nodes[0].Reviewer, view.Nodes[1].Reviewer)
	}

	// Without a project reader nothing is planned.
	view, _ = plannedService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if view.Nodes[0].Reviewer.PlannedAgent != "" {
		t.Fatalf("no project config: %+v", view.Nodes[0].Reviewer)
	}
}

func TestPlannedReviewerAgentOmittedOnceReviewed(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"})}
	snap := sessionSnap(domain.StatusReviewPending, domain.ActivityIdle, func(s *Snapshot) {
		s.Session.Harness = domain.HarnessCodex
		s.Review = &domain.Review{ID: "rev", Harness: "claude-code"}
	})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": snap}}
	view, _ := plannedService(st, ff, projectConfigs{"p1": {}}).PlanByID(context.Background(), "plan1")
	if rv := view.Nodes[0].Reviewer; rv.Agent != "claude-code" || rv.PlannedAgent != "" {
		t.Fatalf("a real reviewer replaces the plan: %+v", rv)
	}
}

func TestPlannedReviewerAgentOmittedForIssueBranchParts(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"})}
	snap := sessionSnap(domain.StatusWorking, domain.ActivityActive, func(s *Snapshot) { s.Session.Harness = domain.HarnessCodex })
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": snap}}
	view, _ := plannedService(st, ff, projectConfigs{"p1": {AutoReview: true}}).PlanByID(context.Background(), "plan1")
	if view.Nodes[0].Reviewer.PlannedAgent != "" {
		t.Fatalf("a part of an issue is not reviewed, so no reviewer is planned: %+v", view.Nodes[0].Reviewer)
	}
}
