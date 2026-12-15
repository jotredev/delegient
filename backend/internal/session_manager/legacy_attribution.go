package sessionmanager

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/aoagents/agent-orchestrator/backend/internal/attribution"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// CleanupLegacyAttribution undoes the retired commit-attribution setup: it
// resets the worktree-scoped git config that earlier versions wrote into each
// session worktree, then removes the dispatcher hooks directory. The directory
// is kept when any worktree could not be reset, so a later start retries.
func (m *Manager) CleanupLegacyAttribution(ctx context.Context) error {
	hooksDir := attribution.HooksDir(m.dataDir)
	if _, err := os.Stat(hooksDir); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("legacy attribution: stat hooks dir: %w", err)
	}
	recs, err := m.store.ListAllSessions(ctx)
	if err != nil {
		return fmt.Errorf("legacy attribution: list sessions: %w", err)
	}
	var failed []error
	projects := map[domain.ProjectID]domain.ProjectRecord{}
	for _, rec := range recs {
		root := rec.Metadata.WorkspacePath
		if root == "" {
			continue
		}
		if _, err := os.Stat(root); err != nil {
			continue
		}
		project, ok := projects[rec.ProjectID]
		if !ok {
			var loadErr error
			project, loadErr = m.loadProject(ctx, rec.ProjectID)
			if loadErr != nil {
				// Still check the root worktree, but the child repositories of a
				// workspace project are unknown, so the hooks dir must stay.
				m.logger.Warn("legacy attribution: load project", "session", rec.ID, "project", rec.ProjectID, "error", loadErr)
				failed = append(failed, loadErr)
				project = domain.ProjectRecord{}
			} else {
				projects[rec.ProjectID] = project
			}
		}
		worktrees, listErr := m.sessionGitWorktrees(ctx, project, root)
		if listErr != nil {
			m.logger.Warn("legacy attribution: list worktrees", "session", rec.ID, "error", listErr)
			failed = append(failed, listErr)
		}
		for _, wt := range worktrees {
			configured, err := attribution.ConfiguredFor(ctx, wt, hooksDir)
			if err != nil {
				m.logger.Warn("legacy attribution: check worktree", "session", rec.ID, "worktree", wt, "error", err)
				failed = append(failed, err)
				continue
			}
			if !configured {
				continue
			}
			if err := attribution.RemoveFromWorktree(ctx, wt); err != nil {
				m.logger.Warn("legacy attribution: reset worktree", "session", rec.ID, "worktree", wt, "error", err)
				failed = append(failed, err)
			}
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("legacy attribution: %d worktree(s) not reset, keeping %s: %w", len(failed), hooksDir, errors.Join(failed...))
	}
	if err := os.RemoveAll(hooksDir); err != nil {
		return fmt.Errorf("legacy attribution: remove hooks dir: %w", err)
	}
	return nil
}

// sessionGitWorktrees lists the linked git worktrees of a session workspace:
// the workspace itself, plus each child repository's worktree for a workspace
// project. Only linked worktrees (a .git file, not a directory) are listed, so
// a person's own checkout is never touched.
func (m *Manager) sessionGitWorktrees(ctx context.Context, project domain.ProjectRecord, root string) ([]string, error) {
	var out []string
	if isLinkedWorktree(root) {
		out = append(out, root)
	}
	if project.Kind.WithDefault() != domain.ProjectKindWorkspace {
		return out, nil
	}
	repos, err := m.store.ListWorkspaceRepos(ctx, project.ID)
	if err != nil {
		return out, fmt.Errorf("list workspace repos of %s: %w", project.ID, err)
	}
	for _, repo := range repos {
		child := filepath.Join(root, filepath.FromSlash(repo.RelativePath))
		if child != root && isLinkedWorktree(child) {
			out = append(out, child)
		}
	}
	return out, nil
}

func isLinkedWorktree(dir string) bool {
	info, err := os.Lstat(filepath.Join(dir, ".git"))
	if err != nil {
		return false
	}
	return info.Mode().IsRegular()
}
