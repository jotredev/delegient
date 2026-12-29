package workflow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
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
	Git GitReader
	// IssueBodies reads a node's sub-issue body when the plan sent none; nil
	// leaves the brief as the orchestrator sent it.
	IssueBodies IssueBodyReader
	Reconciler  Reconciler
	// Queue hears that a project's plan changed, so the worker queue drops the
	// entries of sub-issues that left it and re-evaluates. Nil skips it.
	Queue QueueHook
	Clock func() time.Time
}

// QueueHook is told which sub-issues a re-registered plan no longer has.
type QueueHook interface {
	PlanChanged(ctx context.Context, projectID domain.ProjectID, removedIssues []int)
}

// Service reads and writes workflow plans.
type Service struct {
	d Deps
	// bg tracks the background sub-issue body fetches; inflight keeps a node
	// from being fetched twice at once.
	bg       sync.WaitGroup
	mu       sync.Mutex
	inflight map[domain.WorkflowNodeID]bool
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
	var owned *domain.WorkflowIssueOwnedError
	switch {
	case errors.As(err, &owned):
		return apierr.Conflict("WORKFLOW_ISSUE_OWNED",
			fmt.Sprintf("Issue #%d is already planned by orchestrator %s; only that session can plan it while it is running", owned.IssueNumber, owned.Owner),
			map[string]any{"ownerSessionId": string(owned.Owner)})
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
	removed, err := s.removedSubIssues(ctx, in)
	if err != nil {
		return PlanView{}, err
	}
	plan, err := s.d.Store.UpsertWorkflowPlan(ctx, in, s.d.Clock())
	if err != nil {
		return PlanView{}, mapStoreError(err)
	}
	for _, node := range plan.Nodes {
		if !node.Kind.RunsWorker() || node.WorkerSessionID != "" {
			continue
		}
		id, ok, err := s.d.Facts.FindWorkerByIssue(ctx, plan.ProjectID, plan.OrchestratorSessionID, node.SubIssueNumber)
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
	s.fetchMissingBodies(plan)
	if s.d.Queue != nil {
		s.d.Queue.PlanChanged(ctx, plan.ProjectID, removed)
	}
	return s.PlanByID(ctx, plan.ID)
}

// removedSubIssues lists the sub-issues of the orchestrator's current plan
// that the new one drops. A first plan drops none.
func (s *Service) removedSubIssues(ctx context.Context, in PutPlanInput) ([]int, error) {
	if s.d.Queue == nil {
		return nil, nil
	}
	prev, err := s.d.Store.GetWorkflowPlanByOrchestrator(ctx, in.OrchestratorSessionID)
	if errors.Is(err, domain.ErrWorkflowPlanNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	kept := make(map[int]bool, len(in.Nodes))
	for _, n := range in.Nodes {
		kept[n.SubIssueNumber] = true
	}
	var removed []int
	for _, n := range prev.Nodes {
		if n.SubIssueNumber > 0 && !kept[n.SubIssueNumber] {
			removed = append(removed, n.SubIssueNumber)
		}
	}
	return removed, nil
}

// fetchTimeout bounds one background sub-issue body fetch.
const fetchTimeout = 30 * time.Second

// fetchMissingBodies reads, in the background, the sub-issue body of every node
// whose brief has none and stores it as the brief body. A plan write and a plan
// read never wait for the tracker, and a tracker failure leaves the brief as
// the orchestrator sent it. An explicit body always wins: the store writes only
// while the stored body is empty.
func (s *Service) fetchMissingBodies(plan domain.WorkflowPlan) {
	if s.d.IssueBodies == nil {
		return
	}
	for _, node := range plan.Nodes {
		if node.SubIssueNumber <= 0 || (node.Brief != nil && node.Brief.Body != "") {
			continue
		}
		s.mu.Lock()
		if s.inflight == nil {
			s.inflight = map[domain.WorkflowNodeID]bool{}
		}
		busy := s.inflight[node.ID]
		s.inflight[node.ID] = true
		s.mu.Unlock()
		if busy {
			continue
		}
		s.bg.Add(1)
		go func(projectID domain.ProjectID, node domain.WorkflowNode) {
			defer s.bg.Done()
			defer func() {
				s.mu.Lock()
				delete(s.inflight, node.ID)
				s.mu.Unlock()
			}()
			ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
			defer cancel()
			body, ok := s.d.IssueBodies.IssueBody(ctx, projectID, node.SubIssueNumber)
			body = limitBriefBody(strings.TrimSpace(domain.SanitizeControlChars(body)))
			if !ok || body == "" {
				return
			}
			_, _ = s.d.Store.SetNodeBriefBodyIfEmpty(ctx, node.ID, body, s.d.Clock())
		}(plan.ProjectID, node)
	}
}

// limitBriefBody cuts a body to the stored limit on a character boundary.
func limitBriefBody(body string) string {
	if len(body) <= domain.MaxBriefBodyBytes {
		return body
	}
	return strings.ToValidUTF8(body[:domain.MaxBriefBodyBytes], "")
}

// waitBackground waits for the running body fetches; tests use it.
func (s *Service) waitBackground() { s.bg.Wait() }
