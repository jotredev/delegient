package review

import (
	stdctx "context"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	prsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/pr"
)

// DefaultBranchResolver returns the project's real default branch ("auto" is
// already resolved). An error or an empty name means it is unknown.
type DefaultBranchResolver func(ctx stdctx.Context, project domain.ProjectRecord) (string, error)

// AutoReviewScope returns the PRs that automatic review may cover for a worker.
// A session whose own auto-review is on covers all its PRs. Otherwise only PRs
// into an orchestrator issue branch qualify, and only when the project requires
// review for them (domain.ProjectConfig.AutoReviewRequiredFor). A resolver that
// is nil or cannot name the default branch leaves nothing in scope, so the
// default branch never gains automatic review through this rule.
func AutoReviewScope(ctx stdctx.Context, worker domain.SessionRecord, project domain.ProjectRecord, prs []domain.PullRequest, resolve DefaultBranchResolver) []domain.PullRequest {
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
