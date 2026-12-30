package sessionmanager

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// observedWorkspace answers ObserveWorkspace from a fixed reading.
type observedWorkspace struct {
	*fakeWorkspace
	observation ports.WorkspaceObservation
	err         error
}

func (w observedWorkspace) ObserveWorkspace(context.Context, ports.WorkspaceInfo) (ports.WorkspaceObservation, error) {
	return w.observation, w.err
}

func TestCheckWorkspaceClean(t *testing.T) {
	broken := errors.New("git status failed")
	dir := t.TempDir()
	// Archiving removes the worktree, and git then fails with a plain error
	// rather than a typed one.
	removed := filepath.Join(dir, "removed")
	for name, tc := range map[string]struct {
		observation ports.WorkspaceObservation
		err         error
		path        string
		want        error
	}{
		"clean":               {path: dir},
		"uncommitted changes": {path: dir, observation: ports.WorkspaceObservation{Dirty: true}, want: ports.ErrWorkspaceDirty},
		"no workspace":        {observation: ports.WorkspaceObservation{Dirty: true}},
		"stale worktree":      {path: dir, err: ports.ErrWorkspaceStale},
		"worktree removed":    {path: removed, err: broken},
		"unreadable":          {path: dir, err: broken, want: broken},
	} {
		t.Run(name, func(t *testing.T) {
			_, st, _, ws := newManager()
			m := New(Deps{Workspace: observedWorkspace{fakeWorkspace: ws, observation: tc.observation, err: tc.err}, Store: st, Lifecycle: &fakeLCM{store: st}})
			st.sessions["mer-1"] = domain.SessionRecord{ID: "mer-1", ProjectID: "mer", Kind: domain.KindOrchestrator, Metadata: domain.SessionMetadata{WorkspacePath: tc.path, Branch: "b"}}

			err := m.CheckWorkspaceClean(context.Background(), "mer-1")
			if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
				t.Fatalf("CheckWorkspaceClean = %v, want %v", err, tc.want)
			}
		})
	}
}
