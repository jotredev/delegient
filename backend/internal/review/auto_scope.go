package review

import (
	stdctx "context"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	prsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/pr"
)

// DefaultBranchResolver returns the project's real default branch ("auto" is
// already resolved). An error or an empty name means it is unknown.
type DefaultBranchResolver func(ctx stdctx.Context, project domain.ProjectRecord) (string, error)

// AutoReviewScope returns the PRs that automatic review may cover for a worker:
// none when the session's own switch is off, otherwise all of them except
// sub-PRs into an orchestrator issue branch. An issue is reviewed once, on its
// final PR, so no switch starts a reviewer on one of its parts; a person can
// still ask for one. When the default branch cannot be named, sub-PRs cannot be
// told apart and the session's switch decides alone.
func AutoReviewScope(ctx stdctx.Context, worker domain.SessionRecord, project domain.ProjectRecord, prs []domain.PullRequest, resolve DefaultBranchResolver) []domain.PullRequest {
	if !worker.AutoReviewEnabled {
		return nil
	}
	if resolve == nil {
		return prs
	}
	defaultBranch, err := resolve(ctx, project)
	if err != nil || defaultBranch == "" {
		return prs
	}
	// A PR stacked on another PR of the same worker is not a part of an issue:
	// an issue branch belongs to the orchestrator's final PR.
	own := make(map[string]bool, len(prs))
	for _, pr := range prs {
		own[pr.SourceBranch] = true
	}
	var scoped []domain.PullRequest
	for _, pr := range prs {
		if own[pr.TargetBranch] || !prsvc.IsIssueBranchPR(pr, defaultBranch) {
			scoped = append(scoped, pr)
		}
	}
	return scoped
}
