package workflow

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
)

// Reconciler re-derives the nodes of one plan (the Tracker).
type Reconciler interface {
	ReconcilePlan(ctx context.Context, planID domain.WorkflowPlanID) error
}

// Deps are the Service's collaborators. Store and Facts are required; the rest
// are optional.
type Deps struct {
	Store PlanStore
	Facts FactsReader
	Usage UsageTotalsReader
	// Projects reads a project's settings; nil leaves the planned reviewer out.
	Projects ProjectConfigReader
	// Git reads branch sync and push facts; nil leaves them out.
	Git        GitReader
	Reconciler Reconciler
	Clock      func() time.Time
}

// Service reads and writes workflow plans.
type Service struct {
	d Deps
}

// New returns a Service.
func New(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = time.Now
	}
	return &Service{d: d}
}

// PutPlanInput is a full replacement of one plan's definition.
type PutPlanInput = domain.WorkflowPlanInput

// PutNodeInput is one node of a PutPlanInput.
type PutNodeInput = domain.WorkflowNodeInput

func invalid(format string, args ...any) error {
	return apierr.Invalid("WORKFLOW_PLAN_INVALID", fmt.Sprintf(format, args...), nil)
}

func mapStoreError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrWorkflowNodeInUse):
		return apierr.Conflict("WORKFLOW_NODE_IN_USE", "A node with a worker or recorded time cannot be removed", nil)
	case errors.Is(err, domain.ErrWorkflowPlanInvalid):
		return apierr.Invalid("WORKFLOW_PLAN_INVALID", err.Error(), nil)
	case errors.Is(err, domain.ErrWorkflowPlanNotFound):
		return apierr.NotFound("WORKFLOW_PLAN_NOT_FOUND", "Unknown workflow plan")
	default:
		return err
	}
}

// PutPlan validates and stores an orchestrator's plan, binds workers that
// already exist for its nodes, and runs one reconcile pass so the first time
// segments are written. Re-submitting keeps bindings, segments and estimates of
// existing nodes; removing a node that has a worker or segments is a conflict.
func (s *Service) PutPlan(ctx context.Context, in PutPlanInput) (PlanView, error) {
	if in.ProjectID == "" {
		return PlanView{}, invalid("project is required")
	}
	if in.OrchestratorSessionID == "" {
		return PlanView{}, invalid("orchestrator session is required")
	}
	orch, found, err := s.d.Facts.Session(ctx, in.OrchestratorSessionID)
	if err != nil {
		return PlanView{}, err
	}
	if !found || orch.Kind != domain.KindOrchestrator || orch.ProjectID != in.ProjectID {
		return PlanView{}, invalid("orchestrator session must be an orchestrator of the project")
	}
	// An agent that is not a known harness is ignored, never rejected.
	for i := range in.Nodes {
		if !domain.AgentHarness(in.Nodes[i].PlannedAgent).IsKnown() {
			in.Nodes[i].PlannedAgent = ""
		}
	}
	if err := domain.ValidateWorkflowPlanInput(in); err != nil {
		return PlanView{}, mapStoreError(err)
	}
	plan, err := s.d.Store.UpsertWorkflowPlan(ctx, in, s.d.Clock())
	if err != nil {
		return PlanView{}, mapStoreError(err)
	}
	for _, node := range plan.Nodes {
		if !node.Kind.RunsWorker() || node.WorkerSessionID != "" {
			continue
		}
		id, ok, err := s.d.Facts.FindWorkerByIssue(ctx, plan.ProjectID, node.SubIssueNumber)
		if err != nil {
			return PlanView{}, err
		}
		if !ok {
			continue
		}
		if _, err := s.d.Store.BindNodeWorker(ctx, node.ID, id, s.d.Clock()); err != nil {
			return PlanView{}, err
		}
	}
	if s.d.Reconciler != nil {
		if err := s.d.Reconciler.ReconcilePlan(ctx, plan.ID); err != nil {
			return PlanView{}, fmt.Errorf("reconcile plan %s: %w", plan.ID, err)
		}
	}
	return s.PlanByID(ctx, plan.ID)
}
