package sessionmanager

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// A planning chat (domain.KindPlanner) is always Chat and read-only, and runs
// in the project's own folder. That folder is the person's: nothing here may
// create, stash, provision, clean or remove it, or write agent files into it.

var (
	// ErrPlannerUnsupported rejects a spawn a planning chat cannot be.
	ErrPlannerUnsupported = errors.New("planning chats do not support this")
)

// PlannerHarnessSupported reports whether an agent can run a planning chat.
// Only these can run a Chat read-only.
func PlannerHarnessSupported(harness domain.AgentHarness) bool {
	return harness == domain.HarnessClaudeCode || harness == domain.HarnessCodex
}

// preparePlannerSpawn fixes everything about a planning chat that the caller
// does not get to choose.
func preparePlannerSpawn(cfg *ports.SpawnConfig, project domain.ProjectRecord) error {
	if cfg.ProjectID == "" || strings.TrimSpace(project.Path) == "" {
		return fmt.Errorf("%w: a project folder is required", ErrPlannerUnsupported)
	}
	if strings.TrimSpace(cfg.Prompt) == "" {
		return fmt.Errorf("%w: a first message is required", ErrPlannerUnsupported)
	}
	if cfg.ParentSessionID != "" || cfg.Branch != "" || cfg.BaseBranch != "" || cfg.Fork != nil || cfg.Transfer != nil || cfg.IssueID != "" {
		return fmt.Errorf("%w: no parent, branch, fork or issue", ErrPlannerUnsupported)
	}
	if cfg.Harness == "" {
		cfg.Harness = project.Config.Orchestrator.Harness
		if !PlannerHarnessSupported(cfg.Harness) {
			cfg.Harness = domain.HarnessClaudeCode
		}
	}
	if !PlannerHarnessSupported(cfg.Harness) {
		return fmt.Errorf("%w: %s cannot run read-only; use Claude Code or Codex", ErrPlannerUnsupported, cfg.Harness)
	}
	cfg.RequestedMode = domain.SessionModeChat
	// The reply to the request must not wait on the agent's start.
	cfg.Async = true
	cfg.TaskPreparation = ""
	cfg.AgentConfig.Permissions = ports.PermissionModeDefault
	keepOpen := false
	cfg.TerminateOnPRMerge = &keepOpen
	return nil
}

// plannerWorkspace is the project folder itself, with no branch.
func plannerWorkspace(project domain.ProjectRecord, projectID domain.ProjectID, id domain.SessionID) (ports.WorkspaceInfo, error) {
	if info, err := os.Stat(project.Path); err != nil || !info.IsDir() {
		return ports.WorkspaceInfo{}, fmt.Errorf("project folder %q is not available", project.Path)
	}
	return ports.WorkspaceInfo{Path: project.Path, RepoPath: project.Path, SessionID: id, ProjectID: projectID}, nil
}

// usesProjectFolder reports whether a session runs in the project's own folder.
// A failed read answers true, so doubt never leads to removing a folder.
func (m *Manager) usesProjectFolder(ctx context.Context, id domain.SessionID) bool {
	rec, ok, err := m.store.GetSession(ctx, id)
	if err != nil {
		return true
	}
	return ok && rec.Kind.UsesProjectFolder()
}

// plannerFilesDir holds a planning chat's attachments, outside the project.
func (m *Manager) plannerFilesDir(id domain.SessionID) string {
	return filepath.Join(m.dataDir, "planning", "files", string(id))
}

// ensurePlannerFilesDir creates that folder; attachment writes need it.
func (m *Manager) ensurePlannerFilesDir(id domain.SessionID) (string, error) {
	dir := m.plannerFilesDir(id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("planning chat attachments: %w", err)
	}
	return dir, nil
}

// plannerAttachmentRefs names attachments by absolute path: they are not in the
// folder the agent runs in.
func (m *Manager) plannerAttachmentRefs(id domain.SessionID, refs []string) []string {
	out := make([]string, len(refs))
	for i, ref := range refs {
		out[i] = filepath.Join(m.plannerFilesDir(id), filepath.FromSlash(ref))
	}
	return out
}
