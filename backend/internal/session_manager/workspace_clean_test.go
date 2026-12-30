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

// Several orchestrators may be live: restoring an archived one leaves them be.
func TestRestoringAnOrchestratorLeavesLiveOnesRunning(t *testing.T) {
	m, st, rt, ws := newManager()
	seedTerminal(st, "mer-1", domain.SessionMetadata{WorkspacePath: "/ws/mer-1", Branch: "b"})
	rec := st.sessions["mer-1"]
	rec.Kind = domain.KindOrchestrator
	st.sessions["mer-1"] = rec
	live := mkLive("mer-2")
	live.Kind = domain.KindOrchestrator
	st.sessions["mer-2"] = live

	if _, err := m.RestoreWithMode(context.Background(), "mer-1"); err != nil {
		t.Fatal(err)
	}
	if got := st.sessions["mer-2"]; got.IsTerminated || got.Activity != live.Activity || got.Metadata.RuntimeHandleID != "h1" {
		t.Fatalf("live orchestrator changed: %+v", got)
	}
	if rt.destroyed != 0 || ws.destroyed != 0 {
		t.Fatalf("destroyed runtimes=%d worktrees=%d", rt.destroyed, ws.destroyed)
	}
}
