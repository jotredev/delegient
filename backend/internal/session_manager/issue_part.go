package sessionmanager

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// spawnBaseKey carries the base a spawn asked for, before the session records it.
type spawnBaseKey struct{}

// isIssuePart reports whether the worker builds one part of an issue, by
// domain.IsIssueBranch on its base: the one a spawn asked for, else the one the
// session recorded. A session that recorded no base is identified by its node,
// in plans that have an issue branch.
func (m *Manager) isIssuePart(ctx context.Context, projectID domain.ProjectID, sessionID domain.SessionID) (bool, error) {
	plans, err := m.activeWorkflowPlans(ctx)
	if err != nil {
		return false, err
	}
	if base, spawning := ctx.Value(spawnBaseKey{}).(string); spawning {
		return domain.IsIssueBranch(plans, projectID, base), nil
	}
	rec, found, err := m.store.GetSession(ctx, sessionID)
	if err != nil || !found {
		return false, err
	}
	// HEAD is what resolveSpawnDiffBase records when it cannot tell the base.
	if base := rec.Metadata.DiffBaseRef; base != "" && base != "HEAD" {
		return domain.IsIssueBranch(plans, projectID, branchOfRef(base)), nil
	}
	number, hasNumber := domain.ParseIssueNumber(rec.IssueID)
	return slices.ContainsFunc(plans, func(plan domain.WorkflowPlan) bool {
		return plan.ProjectID == projectID && plan.IssueBranch != "" && slices.ContainsFunc(plan.Nodes, func(n domain.WorkflowNode) bool {
			return n.WorkerSessionID == sessionID || hasNumber && n.SubIssueNumber == number
		})
	}), nil
}

// branchOfRef names the branch of a recorded diff base, which is its
// remote-tracking ref when origin has it. Only one prefix is removed.
func branchOfRef(ref string) string {
	for _, prefix := range []string{"refs/remotes/origin/", "origin/"} {
		if name, ok := strings.CutPrefix(ref, prefix); ok {
			return name
		}
	}
	return ref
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
