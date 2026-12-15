package sessionmanager

import (
	"context"
	"os"
	"path/filepath"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// sessionGitWorktrees lists the linked git worktrees of a session workspace:
// the workspace itself, plus each child repository's worktree for a workspace
// project. Only linked worktrees (a .git file, not a directory) are listed, so
// a person's own checkout is never touched.
func (m *Manager) sessionGitWorktrees(ctx context.Context, project domain.ProjectRecord, root string) []string {
	var out []string
	if isLinkedWorktree(root) {
		out = append(out, root)
	}
	if project.Kind.WithDefault() != domain.ProjectKindWorkspace {
		return out
	}
	repos, err := m.store.ListWorkspaceRepos(ctx, project.ID)
	if err != nil {
		m.logger.Warn("attribution: list workspace repos", "project", project.ID, "error", err)
		return out
	}
	for _, repo := range repos {
		child := filepath.Join(root, filepath.FromSlash(repo.RelativePath))
		if child != root && isLinkedWorktree(child) {
			out = append(out, child)
		}
	}
	return out
}

func isLinkedWorktree(dir string) bool {
	info, err := os.Lstat(filepath.Join(dir, ".git"))
	if err != nil {
		return false
	}
	return info.Mode().IsRegular()
}

// prAttributionPrompt asks the agent to end every PR body with the footer.
