package review

import (
	stdctx "context"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	prsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/pr"
)

// DefaultBranchResolver returns the project's real default branch ("auto" is
// already resolved). An error or an empty name means it is unknown.
type DefaultBranchResolver func(ctx stdctx.Context, project domain.ProjectRecord) (string, error)

// PlanLister reads the active workflow plans, which say which branches are
// issue branches.
type PlanLister interface {
	ListActiveWorkflowPlans(ctx stdctx.Context) ([]domain.WorkflowPlan, error)
}

// AutoReviewScope returns the PRs that automatic review may cover for a worker.
// Sub-PRs into the issue branch of a workflow plan are never among them: an
// issue is reviewed once, on its final PR, and a person can still ask for a
// part. For every other PR, a session whose own auto-review is on covers it;
// otherwise only sub-PRs into another branch qualify, and only when the project
// requires their review (domain.ProjectConfig.AutoReviewRequiredFor). Plans
// that cannot be read leave nothing in scope until the next pass.
func AutoReviewScope(ctx stdctx.Context, worker domain.SessionRecord, project domain.ProjectRecord, prs []domain.PullRequest, resolve DefaultBranchResolver, plans PlanLister) []domain.PullRequest {
	if plans != nil {
		active, err := plans.ListActiveWorkflowPlans(ctx)
		if err != nil {
			return nil
		}
		var others []domain.PullRequest
		for _, pr := range prs {
			if pr.HeadIsDefaultBranch || !domain.IsIssueBranch(active, worker.ProjectID, pr.TargetBranch) {
				others = append(others, pr)
			}
		}
		prs = others
	}
	if worker.AutoReviewEnabled {
		return prs
	}
	if resolve == nil || !project.Config.AutoReviewRequiredFor(true) {
		return nil
	}
	defaultBranch, err := resolve(ctx, project)
	if err != nil || defaultBranch == "" {
		return nil
	}
	var scoped []domain.PullRequest
	for _, pr := range prs {
		if prsvc.IsIssueBranchPR(pr, defaultBranch) {
			scoped = append(scoped, pr)
		}
	}
	return scoped
}
