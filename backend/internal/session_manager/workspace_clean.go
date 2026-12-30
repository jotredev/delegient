package sessionmanager

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// CheckWorkspaceClean returns ports.ErrWorkspaceDirty when a session's
// worktree holds uncommitted changes. It only reads, so a caller about to stop
// and delete the session can refuse before touching anything. A worktree that
// is already gone, or an adapter that cannot observe one, is left to teardown.
func (m *Manager) CheckWorkspaceClean(ctx context.Context, id domain.SessionID) error {
	observer, ok := m.workspace.(ports.WorkspaceObserver)
	if !ok {
		return nil
	}
	rec, ok, err := m.store.GetSession(ctx, id)
	if err != nil || !ok {
		return err
	}
	if rec.Metadata.WorkspacePath == "" {
		return nil
	}
	infos := []ports.WorkspaceInfo{workspaceInfo(rec)}
	if rows, ok, err := m.workspaceProjectRows(ctx, rec); err != nil {
		return fmt.Errorf("check workspace %s: %w", id, err)
	} else if ok {
		infos = infos[:0]
		for _, row := range rows {
			if row.Path != "" {
				infos = append(infos, workspaceInfoFromRepoInfo(row))
			}
		}
	}
	for _, info := range infos {
		// Archiving already removed the worktree: nothing left to lose.
		if _, err := os.Stat(info.Path); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		observation, err := observer.ObserveWorkspace(ctx, info)
		if errors.Is(err, ports.ErrWorkspaceStale) || errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("check workspace %s: %w", id, err)
		}
		if observation.Dirty {
			return fmt.Errorf("check workspace %s: %w", id, ports.ErrWorkspaceDirty)
		}
	}
	return nil
}
