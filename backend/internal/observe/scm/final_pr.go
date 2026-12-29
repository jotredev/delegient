package scm

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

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

// prReader is the optional store read that says whether a PR is already
// recorded, under any session.
type prReader interface {
	GetPR(ctx context.Context, url string) (domain.PullRequest, bool, error)
}

// recordPastFinalPRs stores, under its orchestrator, a plan's registered final
// PR that merged or closed before anything recorded it: GitHub lists open PRs
// only, so discovery can never find it. It is history, so lifecycle is not told
// and no notification or message follows. An open one is left to discovery.
// Each PR is asked for once per daemon run; a failed read is retried.
func (o *Observer) recordPastFinalPRs(ctx context.Context, plans finalPRPlans, now time.Time) {
	store, ok := o.store.(prReader)
	if !ok {
		return
	}
	var sessions map[domain.SessionID]domain.SessionRecord
	for _, plan := range plans {
		if plan.FinalPRURL == "" || plan.OrchestratorSessionID == "" || o.pastFinalPRs[plan.FinalPRURL] {
			continue
		}
		if _, found, err := store.GetPR(ctx, plan.FinalPRURL); err != nil {
			o.logger.Warn("scm observer: read final PR failed", "pr", plan.FinalPRURL, "err", err)
			continue
		} else if found {
			o.pastFinalPRs[plan.FinalPRURL] = true
			continue
		}
		if sessions == nil {
			all, err := o.store.ListAllSessions(ctx)
			if err != nil {
				o.logger.Warn("scm observer: list sessions failed", "err", err)
				return
			}
			sessions = make(map[domain.SessionID]domain.SessionRecord, len(all))
			for _, sess := range all {
				sessions[sess.ID] = sess
			}
		}
		sess, ok := sessions[plan.OrchestratorSessionID]
		if !ok || sess.ProjectID != plan.ProjectID {
			continue
		}
		ref, ok := o.finalPRRef(ctx, plan)
		if !ok || o.inRateLimitCooldown(now, ref.Repo.Provider) {
			continue
		}
		batch, err := o.provider.FetchPullRequests(ctx, []ports.SCMPRRef{ref})
		if err == nil && len(batch) > 0 && !batch[0].Fetched {
			err = batch[0].Error
		}
		if cooldown, limited := rateLimitCooldown(now, err); limited {
			o.setRateLimitCooldown(now, ref.Repo.Provider, cooldown)
			o.logger.Warn("scm observer: provider rate-limited; entering cooldown", "provider", ref.Repo.Provider, "cooldown", cooldown, "err", err)
			continue
		}
		if err != nil || len(batch) == 0 || !batch[0].Fetched {
			o.logger.Debug("scm observer: past final PR fetch failed", "pr", ref.URL, "err", err)
			continue
		}
		obs := batch[0]
		obs.ObservedAt, obs.Error = now, nil
		if obs.PR.Merged || obs.PR.Closed {
			prepared := o.prepareForPersistence(obs, domain.PullRequest{}, persistenceOptions{}, now)
			pr, checks, _, _, _ := domainFromObservation(sess.ID, sess, prepared, domain.PullRequest{}, persistenceOptions{}, now)
			if err := o.store.WriteSCMObservation(ctx, pr, checks, nil, nil, nil, ports.ReviewWritePreserve); err != nil {
				o.logger.Warn("scm observer: record past final PR failed", "session", sess.ID, "pr", pr.URL, "err", err)
				continue
			}
		}
		o.pastFinalPRs[plan.FinalPRURL] = true
	}
}

// hasPastFinalPRs says whether a plan names a final PR this run has not settled.
func (o *Observer) hasPastFinalPRs(plans finalPRPlans) bool {
	return slices.ContainsFunc(plans, func(p domain.WorkflowPlan) bool {
		return p.FinalPRURL != "" && !o.pastFinalPRs[p.FinalPRURL]
	})
}

// finalPRRef names the plan's final PR when its URL belongs to a repository of
// the plan's project.
func (o *Observer) finalPRRef(ctx context.Context, plan domain.WorkflowPlan) (ports.SCMPRRef, bool) {
	project, found, err := o.store.GetProject(ctx, string(plan.ProjectID))
	// A removed project keeps its plans and sessions; it is not observed.
	if err != nil || !found || !project.ArchivedAt.IsZero() {
		return ports.SCMPRRef{}, false
	}
	origin, ok := o.provider.ParseRepository(project.RepoOriginURL)
	if !ok {
		return ports.SCMPRRef{}, false
	}
	for _, repo := range o.resolveScanRepos(ctx, project, origin) {
		marker := "/pull/"
		if repo.Provider == "gitlab" {
			marker = "/-/merge_requests/"
		}
		rest, ok := strings.CutPrefix(plan.FinalPRURL, "https://"+repo.Host+"/"+repo.Repo+marker)
		if number, err := strconv.Atoi(rest); ok && err == nil && number > 0 {
			return ports.SCMPRRef{Repo: repo, Number: number, URL: plan.FinalPRURL}, true
		}
	}
	return ports.SCMPRRef{}, false
}
