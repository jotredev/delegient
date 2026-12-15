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
	// BranchKept says why the branch kept its name; empty when it moved or the
	// session has no branch to move.
	BranchKept BranchKeptReason
}

// BranchKeptReason says why a task type change left the branch name alone.
type BranchKeptReason string

const (
	// BranchKeptPushed means the branch is already pushed, and renaming it would split the remote.
	BranchKeptPushed BranchKeptReason = "pushed"
	// BranchKeptManual means the person or agent chose the branch, not Delegient.
	BranchKeptManual BranchKeptReason = "manual"
	// BranchKeptUnchanged means the branch already carries the type's prefix.
	BranchKeptUnchanged BranchKeptReason = "unchanged"
	// BranchKeptPending means naming is still running and will read the new type.
	BranchKeptPending BranchKeptReason = "pending"
)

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
	if rec.Kind != domain.KindWorker || rec.ProjectID == "" {
		return ChangeTaskTypeResult{}, fmt.Errorf("change task type %s: %w", id, ErrTaskTypeNotApplicable)
	}
	// The project gate orders this change against naming and other renames. The
	// row is read again under it, so what is stored and renamed is current.
	gate := m.workspaceGate(rec.ProjectID)
	gate.Lock()
	defer gate.Unlock()
	rec, found, err = m.store.GetSession(ctx, id)
	if err != nil {
		return ChangeTaskTypeResult{}, fmt.Errorf("change task type %s: %w", id, err)
	}
	if !found {
		return ChangeTaskTypeResult{}, fmt.Errorf("change task type %s: %w", id, ErrNotFound)
	}
	if err := m.store.SetSessionTaskType(ctx, id, t, m.clock()); err != nil {
		return ChangeTaskTypeResult{}, fmt.Errorf("change task type %s: %w", id, err)
	}
	// From here the type is stored: nothing about the branch fails the change.
	if rec.IsTerminated || rec.Metadata.WorkspacePath == "" || rec.Metadata.Branch == "" {
		return ChangeTaskTypeResult{}, nil
	}
	if rec.BranchNaming {
		return ChangeTaskTypeResult{BranchKept: BranchKeptPending}, nil
	}
	namer, ok := m.workspace.(ports.WorkspaceTaskNamer)
	if !ok {
		return ChangeTaskTypeResult{}, nil
	}
	slug, ok := m.generatedTaskSlug(rec)
	if !ok {
		return ChangeTaskTypeResult{BranchKept: BranchKeptManual}, nil
	}
	if strings.HasPrefix(rec.Metadata.Branch, string(t)+"/") {
		return ChangeTaskTypeResult{BranchKept: BranchKeptUnchanged}, nil
	}
	var project *ports.WorkspaceProjectInfo
	rows, isProject, err := m.workspaceProjectRows(ctx, rec)
	if err != nil {
		m.logger.Warn("task type change: read workspace rows, keeping the branch", "sessionID", id, "error", err)
		return ChangeTaskTypeResult{}, nil
	}
	if isProject {
		project = &ports.WorkspaceProjectInfo{Root: workspaceInfo(rec), Worktrees: rows}
	}
	branch, err := m.renameTaskBranchLocked(namer, rec, workspaceInfo(rec), project, slug)
	if errors.Is(err, ports.ErrTaskBranchPushed) {
		// A pushed branch keeps its name: renaming it would split the remote.
		m.logger.Info("task type change: branch is pushed, keeping its name", "sessionID", id, "branch", rec.Metadata.Branch)
		return ChangeTaskTypeResult{BranchKept: BranchKeptPushed}, nil
	}
	if err != nil {
		m.logger.Warn("task type change: branch not renamed", "sessionID", id, "branch", rec.Metadata.Branch, "error", err)
		return ChangeTaskTypeResult{}, nil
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
