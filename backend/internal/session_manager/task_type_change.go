package sessionmanager

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// ChangeTaskTypeResult reports what a task type change did to the branch.
type ChangeTaskTypeResult struct {
	// BranchRenamed is true when the task's branch moved to the new type.
	BranchRenamed bool
}

// ChangeTaskType stores a worker's new task type. While naming is still on the
// way it stores only: the pending rename reads the type from the row. Otherwise
// a branch Delegient generated, and not yet pushed, is renamed to
// "<type>/<slug>"; a branch the person or agent chose is never touched.
func (m *Manager) ChangeTaskType(ctx context.Context, id domain.SessionID, t domain.TaskType) (ChangeTaskTypeResult, error) {
	if !t.Valid() {
		return ChangeTaskTypeResult{}, fmt.Errorf("change task type %s: %w", id, ErrInvalidTaskType)
	}
	rec, found, err := m.store.GetSession(ctx, id)
	if err != nil {
		return ChangeTaskTypeResult{}, fmt.Errorf("change task type %s: %w", id, err)
	}
	if !found {
		return ChangeTaskTypeResult{}, fmt.Errorf("change task type %s: %w", id, ErrNotFound)
	}
	if rec.Kind != domain.KindWorker {
		return ChangeTaskTypeResult{}, fmt.Errorf("change task type %s: %w", id, ErrTaskTypeNotApplicable)
	}
	if err := m.store.SetSessionTaskType(ctx, id, t, m.clock()); err != nil {
		return ChangeTaskTypeResult{}, fmt.Errorf("change task type %s: %w", id, err)
	}
	if rec.IsTerminated || rec.BranchNaming || rec.Metadata.WorkspacePath == "" {
		return ChangeTaskTypeResult{}, nil
	}
	namer, ok := m.workspace.(ports.WorkspaceTaskNamer)
	if !ok {
		return ChangeTaskTypeResult{}, nil
	}
	slug, ok := m.generatedTaskSlug(rec)
	if !ok || strings.HasPrefix(rec.Metadata.Branch, string(t)+"/") {
		return ChangeTaskTypeResult{}, nil
	}
	var project *ports.WorkspaceProjectInfo
	rows, isProject, err := m.workspaceProjectRows(ctx, rec)
	if err != nil {
		return ChangeTaskTypeResult{}, fmt.Errorf("change task type %s: %w", id, err)
	}
	if isProject {
		project = &ports.WorkspaceProjectInfo{Root: workspaceInfo(rec), Worktrees: rows}
	}
	branch, err := m.renameTaskBranch(namer, rec, workspaceInfo(rec), project, slug)
	if errors.Is(err, ports.ErrTaskBranchPushed) {
		// A pushed branch keeps its name: renaming it would split the remote.
		m.logger.Info("task type change: branch is pushed, keeping its name", "sessionID", id, "branch", rec.Metadata.Branch)
		return ChangeTaskTypeResult{}, nil
	}
	if err != nil {
		return ChangeTaskTypeResult{}, fmt.Errorf("change task type %s: rename branch: %w", id, err)
	}
	return ChangeTaskTypeResult{BranchRenamed: branch != rec.Metadata.Branch}, nil
}

var taskBranchCollisionSuffix = regexp.MustCompile(`-\d+$`)

// generatedTaskSlug recovers the slug of a branch Delegient named: a typed
// "<type>/<slug>" (with its "-N" collision suffix dropped) that naming produced,
// or an untyped "orchestrator/<slug>/root". It reports false for a branch the
// person or agent chose, and for the temporary branch still waiting for a name.
func (m *Manager) generatedTaskSlug(rec domain.SessionRecord) (string, bool) {
	branch := rec.Metadata.Branch
	if first, rest, ok := strings.Cut(branch, "/"); ok && domain.TaskType(first).Valid() {
		if rec.TemporaryBranch == "" || rec.TemporaryBranch == branch || strings.Contains(rest, "/") {
			return "", false
		}
		if trimmed := taskBranchCollisionSuffix.ReplaceAllString(rest, ""); trimmed != "" {
			rest = trimmed
		}
		return rest, true
	}
	for _, prefix := range domain.SessionBranchPrefixes {
		rest, ok := strings.CutPrefix(branch, prefix+"/")
		if !ok {
			continue
		}
		rest = strings.TrimSuffix(rest, "/root")
		if namespace := generatedBranchNamespace(m.dataDir); namespace != "" {
			rest = strings.TrimPrefix(rest, namespace+"/")
		}
		if rest == "" || rest == string(rec.ID) || strings.Contains(rest, "/") {
			return "", false
		}
		return rest, true
	}
	return "", false
}
