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
	// SetNodeBriefBodyIfEmpty stores a fetched sub-issue body unless the node
	// already has one; it reports whether it wrote.
	SetNodeBriefBodyIfEmpty(ctx context.Context, nodeID domain.WorkflowNodeID, body string, now time.Time) (bool, error)
}

// IssueBodyReader reads a sub-issue's body from the issue tracker. It reports
// ok=false when it cannot (no tracker, unsupported provider, error).
type IssueBodyReader interface {
	IssueBody(ctx context.Context, projectID domain.ProjectID, number int) (string, bool)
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

// ProjectConfigReader reads a project's configuration.
type ProjectConfigReader interface {
	ProjectConfig(ctx context.Context, id domain.ProjectID) (domain.ProjectConfig, bool, error)
}

// PRDetails is what the provider tracking records about a PR beyond the facts
// the state derivation uses.
type PRDetails struct {
	// OpenedAt is the provider's creation time; zero when unknown.
	OpenedAt time.Time
	Checks   []domain.PullRequestCheck
	// ChecksObservedAt is when the head's CI last changed; zero when unknown.
	ChecksObservedAt time.Time
	// HasChanges says Files, Additions and Deletions were observed.
	HasChanges bool
	Files      int
	Additions  int
	Deletions  int
}

// PRDetailsReader is the optional read of a PR's details. A FactsReader that
// also implements it fills the final PR's opened-at, checks and changes.
type PRDetailsReader interface {
	FinalPRDetails(ctx context.Context, pr domain.PRFacts) (PRDetails, bool, error)
}

// FinalReviewReader is the optional read of the runs on a plan's final PR. A
// FactsReader that also implements it fills the plan's final review.
type FinalReviewReader interface {
	ReviewRuns(ctx context.Context, sessionID domain.SessionID, prURL string) ([]domain.ReviewRun, map[string][]string, error)
}

// Snapshot is everything the tracker and the read model know about one node at
// one moment, read from durable facts.
type Snapshot struct {
	Facts   domain.NodeFacts
	Session *domain.Session
	Review  *domain.Review
	// Runs are the review runs of the session, newest first. Review is its most
	// recently used reviewer.
	Runs []domain.ReviewRun
	// Stopped is true when the worker's agent was stopped on purpose (a full
	// quit released its runtime) without the session being archived.
	Stopped   bool
	StoppedAt time.Time
	// ThreadsByReview maps a GitHub review id to the ids of the sub-PR review
	// threads that have a comment from it, in first-seen order.
	ThreadsByReview map[string][]string
	// MergedDeps are the dependencies already merged into the issue branch,
	// including one reopened by a correction.
	MergedDeps map[domain.WorkflowNodeID]bool
}

// State is the derived node state.
func (s Snapshot) State() domain.WorkflowNodeState { return domain.DeriveNodeState(s.Facts) }

// ActiveAfterIntegration is true when the node's sub-PR already merged and its
// worker is still working: what it commits now is not in the integration.
func (s Snapshot) ActiveAfterIntegration() bool {
	pr, ok := s.Facts.SubPR()
	return ok && pr.Merged && s.Session != nil && !s.Session.IsTerminated && s.Session.Activity.State == domain.ActivityActive
}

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
	// issue id names issueNumber, preferring planOwner's own workers and never
	// taking another live orchestrator's.
	FindWorkerByIssue(ctx context.Context, projectID domain.ProjectID, planOwner domain.SessionID, issueNumber int) (domain.SessionID, bool, error)
	// FinalPR returns the plan's final PR (issue branch into the default
	// branch), if known.
	FinalPR(ctx context.Context, plan domain.WorkflowPlan) (domain.PRFacts, bool, error)
}
