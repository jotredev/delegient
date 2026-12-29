package daemon

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/gitdefault"
	prsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/pr"
)

// prGuardStore is the slice of the SQLite store the orchestrator merge guard
// reads: who the calling session is, which project a PR belongs to, and what
// AO's reviewer concluded.
type prGuardStore interface {
	GetSession(ctx context.Context, id domain.SessionID) (domain.SessionRecord, bool, error)
	GetProject(ctx context.Context, id string) (domain.ProjectRecord, bool, error)
	GetPR(ctx context.Context, url string) (domain.PullRequest, bool, error)
	ListCurrentHeadReviewRunsForSession(ctx context.Context, id domain.SessionID) ([]domain.CurrentHeadReviewRun, error)
	ListWorkflowPlans(ctx context.Context, projectID domain.ProjectID) ([]domain.WorkflowPlan, error)
}

// defaultBranchInspector resolves a repository's real default branch from
// local Git metadata. *gitdefault.Resolver satisfies it.
type defaultBranchInspector interface {
	Inspect(ctx context.Context, repo string) (gitdefault.Resolution, error)
}

// prGuard backs prsvc.ActionDeps.Callers, Projects and Verdicts.
type prGuard struct {
	store    prGuardStore
	defaults defaultBranchInspector
}

func newPRGuard(store prGuardStore, defaults defaultBranchInspector) *prGuard {
	if defaults == nil {
		defaults = gitdefault.New("git", nil)
	}
	return &prGuard{store: store, defaults: defaults}
}

var (
	_ prsvc.CallerResolver      = (*prGuard)(nil)
	_ prsvc.ProjectLookup       = (*prGuard)(nil)
	_ prsvc.ReviewVerdictReader = (*prGuard)(nil)
)

// OrchestratorProject says whether sessionID is an orchestrator session and, if
// so, which project it coordinates. An unknown session is not an orchestrator.
func (g *prGuard) OrchestratorProject(ctx context.Context, sessionID string) (string, bool, error) {
	rec, ok, err := g.store.GetSession(ctx, domain.SessionID(sessionID))
	if err != nil {
		return "", false, err
	}
	if !ok || rec.Kind != domain.KindOrchestrator {
		return "", false, nil
	}
	return string(rec.ProjectID), true, nil
}

// PROwnerOrchestrator names the live orchestrator whose work the PR is: the
// owner of the plan whose issue branch it goes into (sub-PR) or comes from
// (final PR), else the orchestrator of the session that opened it. Empty when
// neither names a live one.
func (g *prGuard) PROwnerOrchestrator(ctx context.Context, prURL string) (string, error) {
	tracked, ok, err := g.store.GetPR(ctx, prURL)
	if err != nil || !ok {
		return "", err
	}
	session, ok, err := g.store.GetSession(ctx, tracked.SessionID)
	if err != nil || !ok {
		return "", err
	}
	plans, err := g.store.ListWorkflowPlans(ctx, session.ProjectID)
	if err != nil {
		return "", err
	}
	var candidates []domain.SessionID
	for _, plan := range plans {
		if plan.Status != domain.WorkflowPlanAbandoned && plan.IssueBranch != "" &&
			(plan.IssueBranch == tracked.TargetBranch || plan.IssueBranch == tracked.SourceBranch) {
			candidates = append(candidates, plan.OrchestratorSessionID)
		}
	}
	if session.Kind == domain.KindOrchestrator {
		candidates = append(candidates, session.ID)
	} else {
		candidates = append(candidates, session.OrchestratorSessionID)
	}
	for _, id := range candidates {
		if id == "" {
			continue
		}
		owner, ok, err := g.store.GetSession(ctx, id)
		if err != nil {
			return "", err
		}
		if ok && !owner.IsTerminated {
			return string(owner.ID), nil
		}
	}
	return "", nil
}

// ProjectForPR finds the project that owns a tracked PR through the session that
// owns it. DefaultBranch is the resolved git default, never "auto".
func (g *prGuard) ProjectForPR(ctx context.Context, prURL string) (prsvc.SubPRProject, error) {
	tracked, ok, err := g.store.GetPR(ctx, prURL)
	if err != nil {
		return prsvc.SubPRProject{}, err
	}
	if !ok {
		return prsvc.SubPRProject{}, prsvc.ErrPRNotFound
	}
	session, ok, err := g.store.GetSession(ctx, tracked.SessionID)
	if err != nil {
		return prsvc.SubPRProject{}, err
	}
	if !ok || session.ProjectID == "" {
		return prsvc.SubPRProject{}, errors.New("pull request has no owning project")
	}
	project, ok, err := g.store.GetProject(ctx, string(session.ProjectID))
	if err != nil {
		return prsvc.SubPRProject{}, err
	}
	if !ok {
		return prsvc.SubPRProject{}, fmt.Errorf("project %s not found", session.ProjectID)
	}
	branch, err := g.DefaultBranch(ctx, project)
	if err != nil {
		return prsvc.SubPRProject{}, err
	}
	return prsvc.SubPRProject{
		ProjectID:     project.ID,
		DefaultBranch: branch,
		AutoMerge:     project.Config.AutoMergeSubPRsEnabled(),
		HasRepo:       strings.TrimSpace(tracked.Repo) != "",
	}, nil
}

// DefaultBranch returns the project's configured default branch, or the one
// resolved from local Git metadata when the project leaves it on "auto".
func (g *prGuard) DefaultBranch(ctx context.Context, project domain.ProjectRecord) (string, error) {
	branch := strings.TrimSpace(project.Config.WorktreeBaseBranch())
	if branch != "" {
		return branch, nil
	}
	resolution, err := g.defaults.Inspect(ctx, project.Path)
	if err != nil {
		return "", fmt.Errorf("resolve default branch of %s: %w", project.ID, err)
	}
	return resolution.Branch, nil
}

// ApprovedAtHead reports whether AO's reviewers approved the PR's current head.
// Review runs are already scoped to that head by the store. Every reviewer
// that reached a verdict must have approved, and at least one must have.
func (g *prGuard) ApprovedAtHead(ctx context.Context, sessionID domain.SessionID, prURL, _ string) (bool, error) {
	runs, err := g.store.ListCurrentHeadReviewRunsForSession(ctx, sessionID)
	if err != nil {
		return false, err
	}
	type latest struct {
		at       int64
		id       string
		approved bool
	}
	byHarness := map[domain.ReviewerHarness]latest{}
	for _, run := range runs {
		if run.PRURL != prURL {
			continue
		}
		settled := run.Verdict == domain.VerdictApproved || run.Verdict == domain.VerdictChangesRequested
		if !settled {
			continue
		}
		cur, seen := byHarness[run.Harness]
		at := run.CreatedAt.UnixNano()
		if seen && (cur.at > at || (cur.at == at && cur.id > run.ID)) {
			continue
		}
		byHarness[run.Harness] = latest{at: at, id: run.ID, approved: run.Verdict == domain.VerdictApproved}
	}
	if len(byHarness) == 0 {
		return false, nil
	}
	for _, v := range byHarness {
		if !v.approved {
			return false, nil
		}
	}
	return true, nil
}
