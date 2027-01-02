// Package flow drives a project's work from "the code is ready" to "ready to
// integrate": it joins the parts of a split issue, asks for the final review,
// sends the corrections to a worker, stops at the round limit, tells the person
// once, and integrates the work when the project says so.
//
// Every step is a reconcile of stored facts. What was already done is recorded
// per pull request (domain.WorkFlow), so a restart or a repeated pass never
// launches, notifies or merges twice.
package flow

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	prsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/pr"
)

// DefaultInterval is how often every open pull request is reconciled.
const DefaultInterval = 30 * time.Second

// stuckAfter is how long a worker may sit idle with corrections owed and no new
// commit before the person is told.
const stuckAfter = 15 * time.Minute

// Store is the durable facts the flow reads, and what it records.
type Store interface {
	ListAllSessions(context.Context) ([]domain.SessionRecord, error)
	GetSession(context.Context, domain.SessionID) (domain.SessionRecord, bool, error)
	GetSessionByClientRequestID(context.Context, string) (domain.SessionRecord, bool, error)
	GetProject(context.Context, string) (domain.ProjectRecord, bool, error)
	ListPRsBySession(context.Context, domain.SessionID) ([]domain.PullRequest, error)
	ListChecks(context.Context, string) ([]domain.PullRequestCheck, error)
	ListPRComments(context.Context, string) ([]domain.PullRequestComment, error)
	ListPRReviews(context.Context, string) ([]domain.PullRequestReview, error)
	ListReviewRunsBySession(context.Context, domain.SessionID) ([]domain.ReviewRun, error)
	ListActiveWorkflowPlans(context.Context) ([]domain.WorkflowPlan, error)
	ListQueuedSpawns(context.Context, domain.ProjectID) ([]domain.QueuedSpawn, error)
	LatestReportsForSessions(context.Context, []domain.SessionID) (map[domain.SessionID]domain.ReportRecord, error)
	GetWorkFlow(context.Context, string) (domain.WorkFlow, bool, error)
	SaveWorkFlow(context.Context, domain.WorkFlow) error
	AddDelegientWorkflowNode(ctx context.Context, planID domain.WorkflowPlanID, number int, url, title string) error
}

// Reviews asks Delegient's reviewer for a pass on a final pull request.
type Reviews interface {
	RequestFinalReview(ctx context.Context, sessionID domain.SessionID, prURL string) error
}

// PRs is what the flow does to pull requests. Every method keeps the checks of
// the action service: nothing merges that a person could not merge.
type PRs interface {
	MergeIssuePart(context.Context, prsvc.SubPRMergeRequest) (prsvc.MergeResult, error)
	SyncIssueBranch(context.Context, prsvc.SyncBranchRequest) error
	ChangeState(context.Context, prsvc.StateRequest) (prsvc.StateResult, error)
	HeadHasNoChecks(ctx context.Context, prURL string) (bool, error)
	AutoIntegrate(context.Context, prsvc.AutoIntegrateRequest) error
}

// Issues opens the sub-issue of a correction.
type Issues interface {
	// EnsureSubIssue returns the open issue carrying marker, creating it under
	// parent when there is none.
	EnsureSubIssue(ctx context.Context, project domain.ProjectID, parent int, marker, title, body string) (number int, url string, err error)
}

// Workers launches the correction worker. A launch with a client request id
// that already started or queued a worker does nothing.
type Workers interface {
	Launch(context.Context, ports.SpawnConfig, int) error
}

// Orchestrators delivers the final message to an orchestrator. It reports
// whether the message was delivered.
type Orchestrators interface {
	Tell(ctx context.Context, id domain.SessionID, message string) (bool, error)
}

// Notifier stores one notification.
type Notifier interface {
	Notify(context.Context, ports.NotificationIntent) error
}

// DefaultBranchResolver returns a project's real default branch.
type DefaultBranchResolver func(context.Context, domain.ProjectRecord) (string, error)

// Deps wires a Coordinator. PRs, Issues and Workers may be nil: the steps that
// need them are skipped.
type Deps struct {
	Store         Store
	Reviews       Reviews
	PRs           PRs
	Issues        Issues
	Workers       Workers
	Orchestrators Orchestrators
	Notifier      Notifier
	DefaultBranch DefaultBranchResolver
	Clock         func() time.Time
	Interval      time.Duration
	Logger        *slog.Logger
}

// Coordinator reconciles open pull requests of Delegient's work.
type Coordinator struct {
	d Deps
	// mu makes passes sequential: two at once could both act on a fact.
	mu sync.Mutex
	// unstarted counts the review requests in a row that failed before a pass
	// existed, by pull request and head. Guarded by mu.
	unstarted map[string]int
}

// New returns a Coordinator.
func New(d Deps) *Coordinator {
	if d.Clock == nil {
		d.Clock = time.Now
	}
	if d.Interval <= 0 {
		d.Interval = DefaultInterval
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Coordinator{d: d, unstarted: map[string]int{}}
}

// Start reconciles on the configured cadence until ctx is cancelled.
func (c *Coordinator) Start(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(c.d.Interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := c.Reconcile(ctx); err != nil && ctx.Err() == nil {
					c.d.Logger.Error("work flow: reconcile failed", "err", err)
				}
			}
		}
	}()
	return done
}

// work is one open pull request of Delegient's own work, with what it takes to
// decide the next step.
type work struct {
	project domain.ProjectRecord
	session domain.SessionRecord
	pr      domain.PullRequest
	runs    []domain.ReviewRun
	loop    domain.ReviewLoop
	flow    domain.WorkFlow
	// plan is set for the final PR of an issue and for one of its parts.
	plan *domain.WorkflowPlan
}

// Reconcile takes one step for every open pull request that has one.
func (c *Coordinator) Reconcile(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	sessions, err := c.d.Store.ListAllSessions(ctx)
	if err != nil {
		return err
	}
	plans, err := c.d.Store.ListActiveWorkflowPlans(ctx)
	if err != nil {
		return err
	}
	projects := map[domain.ProjectID]*domain.ProjectRecord{}
	for _, session := range sessions {
		if session.ProjectID == "" {
			continue
		}
		prs, err := c.d.Store.ListPRsBySession(ctx, session.ID)
		if err != nil {
			return err
		}
		prs = slices.DeleteFunc(prs, func(pr domain.PullRequest) bool { return !pr.Merged && (pr.Closed || pr.HeadSHA == "") })
		if len(prs) == 0 {
			continue
		}
		project, ok := projects[session.ProjectID]
		if !ok {
			record, found, err := c.d.Store.GetProject(ctx, string(session.ProjectID))
			if err != nil {
				return err
			}
			if found && record.ArchivedAt.IsZero() {
				project = &record
			}
			projects[session.ProjectID] = project
		}
		if project == nil {
			continue
		}
		for _, pr := range prs {
			var err error
			if pr.Merged {
				err = c.reportIntegration(ctx, *project, session, pr)
			} else {
				err = c.step(ctx, *project, session, pr, plans)
			}
			if err != nil {
				c.d.Logger.Warn("work flow: step failed", "pr", pr.URL, "session", session.ID, "err", err)
			}
		}
	}
	return nil
}

func (c *Coordinator) step(ctx context.Context, project domain.ProjectRecord, session domain.SessionRecord, pr domain.PullRequest, plans []domain.WorkflowPlan) error {
	// A session with both automatic fixing switches off claimed the PR only to
	// review it: it is not Delegient's work.
	if !session.AutoInjectCI && !session.AutoInjectReview {
		return nil
	}
	w := work{project: project, session: session, pr: pr}
	var isPart bool
	for i := range plans {
		plan := &plans[i]
		if plan.ProjectID != session.ProjectID {
			continue
		}
		switch {
		case plan.IssueBranch != "" && pr.TargetBranch == plan.IssueBranch:
			w.plan, isPart = plan, true
		case session.Kind == domain.KindOrchestrator && plan.OrchestratorSessionID == session.ID &&
			(plan.FinalPRURL == pr.URL || plan.FinalPRURL == pr.HTMLURL || plan.IssueBranch != "" && pr.SourceBranch == plan.IssueBranch):
			w.plan = plan
		}
		if w.plan != nil {
			break
		}
	}
	if isPart {
		return c.stepPart(ctx, w)
	}
	// Anything else that is not aimed at the default branch is a stack the
	// person manages.
	def, err := c.defaultBranch(ctx, project)
	if err != nil {
		return err
	}
	if def == "" || pr.TargetBranch != def || pr.HeadIsDefaultBranch {
		return nil
	}
	if session.Kind == domain.KindOrchestrator && w.plan == nil {
		return nil
	}
	if w.runs, err = c.d.Store.ListReviewRunsBySession(ctx, session.ID); err != nil {
		return err
	}
	w.loop = domain.LoopFor(w.runs, pr.URL, project.Config.ReviewRoundLimit())
	flow, found, err := c.d.Store.GetWorkFlow(ctx, pr.URL)
	if err != nil {
		return err
	}
	if !found {
		flow = domain.WorkFlow{PRURL: pr.URL, ProjectID: session.ProjectID, SessionID: session.ID}
	}
	w.flow = flow
	if session.Kind == domain.KindOrchestrator {
		return c.stepFinal(ctx, &w)
	}
	return c.stepDirect(ctx, &w)
}

func (c *Coordinator) defaultBranch(ctx context.Context, project domain.ProjectRecord) (string, error) {
	if branch := project.Config.WorktreeBaseBranch(); branch != "" || c.d.DefaultBranch == nil {
		return branch, nil
	}
	return c.d.DefaultBranch(ctx, project)
}

func (c *Coordinator) save(ctx context.Context, w *work) error {
	w.flow.UpdatedAt = c.d.Clock()
	return c.d.Store.SaveWorkFlow(ctx, w.flow)
}
