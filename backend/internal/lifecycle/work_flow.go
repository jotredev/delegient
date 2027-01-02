package lifecycle

import (
	"context"
	"slices"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// projectReader is the optional store read behind the project's flow settings.
type projectReader interface {
	GetProject(ctx context.Context, id string) (domain.ProjectRecord, bool, error)
}

func (m *Manager) projectConfig(ctx context.Context, id domain.ProjectID) (domain.ProjectConfig, bool, error) {
	store, ok := m.store.(projectReader)
	if !ok {
		return domain.ProjectConfig{}, false, nil
	}
	project, found, err := store.GetProject(ctx, string(id))
	return project.Config, found, err
}

// planReader is the optional store read that tells a part of an issue.
type planReader interface {
	ListActiveWorkflowPlans(ctx context.Context) ([]domain.WorkflowPlan, error)
}

// workFlowReader is the optional store read of what the work flow recorded.
type workFlowReader interface {
	GetWorkFlow(ctx context.Context, prURL string) (domain.WorkFlow, bool, error)
}

// flowIntegrated reports that Delegient itself is merging this PR, and says so
// in its own notice.
func (m *Manager) flowIntegrated(prURL string) bool {
	store, ok := m.store.(workFlowReader)
	if !ok {
		return false
	}
	flow, found, err := store.GetWorkFlow(context.Background(), prURL)
	return err == nil && found && flow.MergeAttemptSHA != ""
}

// flowSendsReadyNotice reports that the work flow, not the PR observation,
// says when this session's work is ready to integrate.
func (m *Manager) flowSendsReadyNotice(rec domain.SessionRecord, targetBranch string) bool {
	ctx := context.Background()
	config, ok, err := m.projectConfig(ctx, rec.ProjectID)
	if err != nil || !ok {
		return false
	}
	// A part Delegient joins by itself is not the person's to integrate. With
	// joining off it is, and the work flow says nothing about a part.
	if store, ok := m.store.(planReader); ok {
		plans, err := store.ListActiveWorkflowPlans(ctx)
		if err == nil && domain.IsIssueBranch(plans, rec.ProjectID, targetBranch) {
			return config.AutoMergeSubPRsEnabled()
		}
	}
	return domain.FlowNotifiesReady(rec, config)
}

// withoutHeldReviewComments drops Delegient's reviewer comments that must not
// reach the worker because the work has no correction round left. While the
// pass that could exhaust it is still running, everything waits. A pass a person
// asked for is always delivered. deferred says a comment was left out only
// because that pass is still running: it may be a person's, whose review is
// told apart from the pass's own only once the pass records it.
func (m *Manager) withoutHeldReviewComments(ctx context.Context, rec domain.SessionRecord, prURL string, comments []domain.PullRequestComment) (kept []domain.PullRequestComment, deferred bool, err error) {
	store, ok := m.store.(reviewRoundStore)
	if !ok || len(comments) == 0 {
		return comments, false, nil
	}
	config, ok, err := m.projectConfig(ctx, rec.ProjectID)
	if err != nil || !ok {
		return comments, false, err
	}
	runs, err := store.ListReviewRunsBySession(ctx, rec.ID)
	if err != nil {
		return nil, false, err
	}
	loop := domain.LoopFor(runs, prURL, config.ReviewRoundLimit())
	if loop.Limit == 0 || loop.Round < loop.Limit {
		return comments, false, nil
	}
	pending := slices.ContainsFunc(runs, func(r domain.ReviewRun) bool {
		return r.PRURL == prURL && r.TriggerSource != domain.ReviewTriggerManual && r.Status.IsActive()
	})
	if !pending && !loop.Exhausted() {
		return comments, false, nil
	}
	held := map[string]bool{}
	manual := map[string]bool{}
	for _, run := range runs {
		if run.PRURL != prURL || run.GithubReviewID == "" {
			continue
		}
		if run.TriggerSource == domain.ReviewTriggerManual {
			manual[run.GithubReviewID] = true
		} else {
			held[run.GithubReviewID] = true
		}
	}
	kept = slices.DeleteFunc(slices.Clone(comments), func(c domain.PullRequestComment) bool {
		// A comment of a pass not recorded yet belongs to the one running.
		drop := c.ReviewID != "" && !manual[c.ReviewID] && (held[c.ReviewID] || pending)
		deferred = deferred || drop && pending && !c.Resolved && !c.IsBot
		return drop
	})
	return kept, deferred, nil
}
