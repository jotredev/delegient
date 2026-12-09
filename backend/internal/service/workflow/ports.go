// Package workflow tracks orchestrator workflow plans: it derives each node's
// state from durable facts, records time segments on every transition, assembles
// the read model the "Flujo de trabajo" view draws, and validates plan writes.
package workflow

import (
	"context"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// PlanStore is the persistence the read model and the write service use.
type PlanStore interface {
	UpsertWorkflowPlan(ctx context.Context, in domain.WorkflowPlanInput, now time.Time) (domain.WorkflowPlan, error)
	GetWorkflowPlan(ctx context.Context, id domain.WorkflowPlanID) (domain.WorkflowPlan, error)
	GetWorkflowPlanByOrchestrator(ctx context.Context, sessionID domain.SessionID) (domain.WorkflowPlan, error)
	ListWorkflowPlans(ctx context.Context, projectID domain.ProjectID) ([]domain.WorkflowPlan, error)
	ListWorkflowSegments(ctx context.Context, planID domain.WorkflowPlanID) ([]domain.WorkflowSegment, error)
	BindNodeWorker(ctx context.Context, nodeID domain.WorkflowNodeID, sessionID domain.SessionID, now time.Time) (bool, error)
	FindNodeByWorker(ctx context.Context, sessionID domain.SessionID) (domain.WorkflowNode, bool, error)
}

// TrackerStore is the persistence the tracker uses.
type TrackerStore interface {
	ListActiveWorkflowPlans(ctx context.Context) ([]domain.WorkflowPlan, error)
	ListActiveNodesForProject(ctx context.Context, projectID domain.ProjectID) ([]domain.WorkflowNode, error)
	FindNodeByWorker(ctx context.Context, sessionID domain.SessionID) (domain.WorkflowNode, bool, error)
	BindNodeWorker(ctx context.Context, nodeID domain.WorkflowNodeID, sessionID domain.SessionID, now time.Time) (bool, error)
	TransitionNodeSegment(ctx context.Context, nodeID domain.WorkflowNodeID, subjectKind, subjectID, state string, at time.Time, fingerprint string) (bool, error)
	TransitionReviewerSegment(ctx context.Context, nodeID domain.WorkflowNodeID, subjectID, state string, at time.Time) error
	CloseOpenSegments(ctx context.Context, nodeID domain.WorkflowNodeID, at time.Time) error
	GetWorkflowPlan(ctx context.Context, id domain.WorkflowPlanID) (domain.WorkflowPlan, error)
	GetWorkflowPlanByOrchestrator(ctx context.Context, sessionID domain.SessionID) (domain.WorkflowPlan, error)
	ListWorkflowSegments(ctx context.Context, planID domain.WorkflowPlanID) ([]domain.WorkflowSegment, error)
	SetWorkflowPlanTimes(ctx context.Context, planID domain.WorkflowPlanID, startedAt, finishedAt *time.Time, status domain.WorkflowPlanStatus, now time.Time) error
}

// UsageTotalsReader sums tokens and cost per session.
type UsageTotalsReader interface {
	SessionUsageTotals(ctx context.Context, ids []domain.SessionID) (map[domain.SessionID]domain.SessionUsageTotals, error)
}

// RuleCheck is one reviewer rule check of a review run. The field set matches
// the rule-check shape of issue #31 (id, kind project|builtin, source,
// sourceLine, text, status pending|passed|failed).
type RuleCheck struct {
	ID         string
	Kind       string
	Source     string
	SourceLine int
	Text       string
	Status     string
}

// RuleChecksReader returns the rule checks recorded for review runs. It is the
// seam to #31: until that work persists rule checks, UnavailableRuleChecks is
// used and every run reports ruleChecksAvailable:false.
type RuleChecksReader interface {
	// RuleChecks returns the checks for runID. ok is false when no rule results
	// exist for the run (a run created before #31, or #31 not present).
	RuleChecks(ctx context.Context, runID string) (checks []RuleCheck, ok bool, err error)
}

// UnavailableRuleChecks reports no rule results for any run.
type UnavailableRuleChecks struct{}

// RuleChecks implements RuleChecksReader.
func (UnavailableRuleChecks) RuleChecks(context.Context, string) ([]RuleCheck, bool, error) {
	return nil, false, nil
}

// Snapshot is everything the tracker and the read model know about one node at
// one moment, read from durable facts.
type Snapshot struct {
	Facts   domain.NodeFacts
	Session *domain.Session
	Review  *domain.Review
	// Runs are the review runs of Review, newest first.
	Runs []domain.ReviewRun
	// Stopped is true when the worker's agent was stopped on purpose (a full
	// quit released its runtime) without the session being archived.
	Stopped   bool
	StoppedAt time.Time
}

// State is the derived node state.
func (s Snapshot) State() domain.WorkflowNodeState { return domain.DeriveNodeState(s.Facts) }

// LatestRun is the newest review run, if any.
func (s Snapshot) LatestRun() (domain.ReviewRun, bool) {
	if len(s.Runs) == 0 {
		return domain.ReviewRun{}, false
	}
	return s.Runs[0], true
}

// FactsReader reads durable facts for the tracker and the read model.
type FactsReader interface {
	// Snapshot reads the facts of one node. segments are the node's recorded
	// worker segments, used to tell "never started" from "worker gone".
	Snapshot(ctx context.Context, node domain.WorkflowNode, plan domain.WorkflowPlan, workerGone bool) (Snapshot, error)
	// Session returns one session; found is false when it does not exist.
	Session(ctx context.Context, id domain.SessionID) (domain.Session, bool, error)
	// FindWorkerByIssue returns the newest live worker of the project whose
	// issue id names issueNumber.
	FindWorkerByIssue(ctx context.Context, projectID domain.ProjectID, issueNumber int) (domain.SessionID, bool, error)
	// FinalPR returns the plan's final PR (issue branch into the default
	// branch), if known.
	FinalPR(ctx context.Context, plan domain.WorkflowPlan) (domain.PRFacts, bool, error)
}
