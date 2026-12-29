package sessionmanager

import (
	"context"
	"fmt"
	"slices"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// isIssuePart reports whether the worker builds one sub-issue of an active
// workflow plan: a node is bound to it, or names the issue it was spawned for.
// The plan is registered before its workers are spawned.
func (m *Manager) isIssuePart(ctx context.Context, projectID domain.ProjectID, sessionID domain.SessionID) (bool, error) {
	rec, found, err := m.store.GetSession(ctx, sessionID)
	if err != nil || !found {
		return false, err
	}
	plans, err := m.activeWorkflowPlans(ctx)
	if err != nil {
		return false, err
	}
	number, hasNumber := domain.ParseIssueNumber(rec.IssueID)
	return slices.ContainsFunc(plans, func(plan domain.WorkflowPlan) bool {
		return plan.ProjectID == projectID && slices.ContainsFunc(plan.Nodes, func(n domain.WorkflowNode) bool {
			return n.WorkerSessionID == sessionID || hasNumber && n.SubIssueNumber == number
		})
	}), nil
}

// activeWorkflowPlans reads the active workflow plans; a store without them has none.
func (m *Manager) activeWorkflowPlans(ctx context.Context) ([]domain.WorkflowPlan, error) {
	store, ok := m.store.(interface {
		ListActiveWorkflowPlans(ctx context.Context) ([]domain.WorkflowPlan, error)
	})
	if !ok {
		return nil, nil
	}
	plans, err := store.ListActiveWorkflowPlans(ctx)
	if err != nil {
		return nil, fmt.Errorf("list workflow plans: %w", err)
	}
	return plans, nil
}
