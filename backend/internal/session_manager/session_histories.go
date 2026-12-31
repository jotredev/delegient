package sessionmanager

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

type agentAccountLister interface {
	ListAgentAccounts(context.Context) ([]domain.AgentAccount, error)
}

// SessionHistories reports the Claude Code histories of a session's worktrees
// that deleting it would leave, because they may not be its own.
func (m *Manager) SessionHistories(ctx context.Context, id domain.SessionID) ([]string, error) {
	rec, ok, err := m.store.GetSession(ctx, id)
	if err != nil || !ok {
		return nil, err
	}
	return m.sessionHistories(ctx, rec, false)
}

// sessionHistories asks Claude Code about the conversations it saved for the
// session's worktrees, whatever agent the session runs now, and with remove
// deletes them. It returns the ones it leaves.
func (m *Manager) sessionHistories(ctx context.Context, rec domain.SessionRecord, remove bool) ([]string, error) {
	if m.agents == nil || rec.Metadata.WorkspacePath == "" {
		return nil, nil
	}
	agent, ok := m.agents.Agent(domain.HarnessClaudeCode)
	if !ok {
		return nil, nil
	}
	remover, ok := agent.(ports.AgentHistoryRemover)
	if !ok {
		return nil, nil
	}
	dirs, err := m.ownWorktrees(ctx, rec)
	if err != nil || len(dirs) == 0 {
		return nil, err
	}
	configs, err := m.claudeConfigDirs(ctx, rec.ProjectID)
	if err != nil {
		return nil, err
	}
	return remover.RemoveHistories(configs, dirs, remove)
}

// ownWorktrees are the folders AO made for this session's family: inside the
// data folder, and used by no session of another one.
func (m *Manager) ownWorktrees(ctx context.Context, rec domain.SessionRecord) ([]string, error) {
	infos, _, err := m.sessionRepos(ctx, rec)
	if err != nil {
		return nil, err
	}
	dirs := []string{rec.Metadata.WorkspacePath}
	for _, info := range infos {
		if !slices.Contains(dirs, info.Path) {
			dirs = append(dirs, info.Path)
		}
	}
	// A session can run in a repository itself: its history is the person's.
	project, err := m.loadProject(ctx, rec.ProjectID)
	if err != nil {
		return nil, err
	}
	sessions, err := m.cleanupRecords(ctx, rec.ProjectID)
	if err != nil {
		return nil, err
	}
	kin, err := m.deletionKin(ctx, rec)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(dirs, func(dir string) bool {
		inside, err := filepath.Rel(m.dataDir, dir)
		if m.dataDir == "" || err != nil || inside == "." || inside == ".." ||
			strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
			return true
		}
		return dir == project.Path || usedByAnotherFamily(sessions, rec, dir, kin)
	}), nil
}

// usedByAnotherFamily reports a folder that a session outside rec's family also
// records, live or archived: orchestrators once shared one per project. kin joins
// the families being deleted together, and is nil otherwise.
func usedByAnotherFamily(sessions []domain.SessionRecord, rec domain.SessionRecord, dir string, kin map[domain.SessionID]domain.SessionID) bool {
	family := func(s domain.SessionRecord) domain.SessionID {
		id := familyOf(s)
		if root, ok := kin[id]; ok {
			return root
		}
		return id
	}
	return dir != "" && slices.ContainsFunc(sessions, func(other domain.SessionRecord) bool {
		return other.ID != rec.ID && other.Metadata.WorkspacePath != "" &&
			normalizeWorkspacePath(other.Metadata.WorkspacePath) == normalizeWorkspacePath(dir) &&
			(family(other) == "" || family(other) != family(rec))
	})
}

// sharedWorktree is usedByAnotherFamily for the session's own folder, read
// under the project's workspace gate as cleanup does.
func (m *Manager) sharedWorktree(ctx context.Context, rec domain.SessionRecord, kin map[domain.SessionID]domain.SessionID) (bool, error) {
	release := m.acquireWorkspaceGate(rec.ProjectID)
	defer release()
	sessions, err := m.cleanupRecords(ctx, rec.ProjectID)
	if err != nil {
		return false, err
	}
	return usedByAnotherFamily(sessions, rec, rec.Metadata.WorkspacePath, kin), nil
}

// claudeConfigDirs are every folder Claude Code may have run with: the
// computer's own, each account's and the project's.
func (m *Manager) claudeConfigDirs(ctx context.Context, projectID domain.ProjectID) ([]string, error) {
	var dirs []string
	add := func(dir string) {
		if dir = strings.TrimSpace(dir); filepath.IsAbs(dir) && !slices.Contains(dirs, filepath.Clean(dir)) {
			dirs = append(dirs, filepath.Clean(dir))
		}
	}
	add(os.Getenv("CLAUDE_CONFIG_DIR"))
	if home, err := os.UserHomeDir(); err == nil {
		add(filepath.Join(home, ".claude"))
	}
	project, err := m.loadProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	add(project.Config.Env["CLAUDE_CONFIG_DIR"])
	if store, ok := m.store.(agentAccountLister); ok {
		accounts, err := store.ListAgentAccounts(ctx)
		if err != nil {
			return nil, fmt.Errorf("list agent accounts: %w", err)
		}
		for _, account := range accounts {
			if account.Provider == domain.AgentAccountProviderClaude {
				add(account.Home)
			}
		}
	}
	return dirs, nil
}
