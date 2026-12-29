package scm

import (
	"context"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// workflowPlanLister is the optional store capability behind final-PR
// attribution. An issue branch belongs to no session's branch namespace, so
// only the plan says which orchestrator its final PR belongs to.
type workflowPlanLister interface {
	ListActiveWorkflowPlans(ctx context.Context) ([]domain.WorkflowPlan, error)
}

type finalPRPlans []domain.WorkflowPlan

// activeFinalPRs reads the active plans. A plan that names neither its final PR
// nor a default branch takes the project's, resolved from Git when it is on
// "auto". A read failure only skips this poll's plan matching.
func (o *Observer) activeFinalPRs(ctx context.Context) finalPRPlans {
	store, ok := o.store.(workflowPlanLister)
	if !ok {
		return nil
	}
	plans, err := store.ListActiveWorkflowPlans(ctx)
	if err != nil {
		o.logger.Warn("scm observer: list workflow plans failed", "err", err)
		return nil
	}
	for i := range plans {
		if plans[i].DefaultBranch != "" || plans[i].FinalPRURL != "" {
			continue
		}
		project, found, err := o.store.GetProject(ctx, string(plans[i].ProjectID))
		if err != nil {
			o.logger.Warn("scm observer: read plan's project failed", "project", plans[i].ProjectID, "err", err)
		} else if found {
			plans[i].DefaultBranch = o.projectDefaultBranch(ctx, project)
		}
	}
	return plans
}

func (o *Observer) projectDefaultBranch(ctx context.Context, project domain.ProjectRecord) string {
	if branch := project.Config.WorktreeBaseBranch(); branch != "" || o.defaultBranch == nil {
		return branch
	}
	branch, err := o.defaultBranch(ctx, project)
	if err != nil {
		o.logger.Warn("scm observer: resolve default branch failed", "project", project.ID, "err", err)
		return ""
	}
	return branch
}

// relistChangedPlans drops the PR-list cache of a repository whose orchestrator
// plans changed, so a PR listed before the plan named it is matched again
// instead of waiting for the list itself to change.
func (o *Observer) relistChangedPlans(plans finalPRPlans, sessionRepos []sessionRepo) {
	signatures := map[string]string{}
	for _, sr := range sessionRepos {
		if sr.session.Kind != domain.KindOrchestrator {
			continue
		}
		key := prKey(sr.repo, 0)
		for _, plan := range plans {
			if plan.OrchestratorSessionID == sr.session.ID && plan.ProjectID == sr.session.ProjectID {
				signatures[key] += strings.Join([]string{string(sr.session.ID), plan.FinalPRURL, plan.IssueBranch, plan.DefaultBranch}, "\x00") + "\n"
			}
		}
	}
	for key, signature := range signatures {
		if o.planSignatures[key] == signature {
			continue
		}
		o.planSignatures[key] = signature
		cacheDelete(o.Cache.RepoPRListETag, &o.Cache.repoOrder, key)
		delete(o.Cache.LastSyncCursor, key)
	}
}

// match returns the orchestrator session whose plan has pr as its final PR: the
// PR at the plan's registered URL or, when the plan names none, the one from
// the issue branch into the default branch of the same repository. Only an
// active orchestrator of the plan's project can match, and the newest plan wins.
func (plans finalPRPlans) match(candidates []sessionRepo, pr ports.SCMPRObservation, repo string) (sessionRepo, bool) {
	for i := len(plans) - 1; i >= 0; i-- {
		plan := plans[i]
		if !isFinalPR(plan, pr, repo) {
			continue
		}
		for _, sr := range candidates {
			if sr.session.Kind == domain.KindOrchestrator && sr.session.ID == plan.OrchestratorSessionID && sr.session.ProjectID == plan.ProjectID {
				return sr, true
			}
		}
	}
	return sessionRepo{}, false
}

func isFinalPR(plan domain.WorkflowPlan, pr ports.SCMPRObservation, repo string) bool {
	if plan.FinalPRURL != "" {
		return plan.FinalPRURL == pr.URL || plan.FinalPRURL == pr.HTMLURL
	}
	return plan.IssueBranch != "" && pr.SourceBranch == plan.IssueBranch &&
		plan.DefaultBranch != "" && pr.TargetBranch == plan.DefaultBranch &&
		strings.EqualFold(pr.HeadRepo, repo)
}
