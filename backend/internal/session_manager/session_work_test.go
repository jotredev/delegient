package sessionmanager

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// inspectedWorkspace answers the read-only checks from fixed readings.
type inspectedWorkspace struct {
	*fakeWorkspace
	observation ports.WorkspaceObservation
	observeErr  error
	branches    map[string]ports.BranchWork
	branchErr   error
}

func (w inspectedWorkspace) ObserveWorkspace(context.Context, ports.WorkspaceInfo) (ports.WorkspaceObservation, error) {
	return w.observation, w.observeErr
}

func (w inspectedWorkspace) BranchWork(_ context.Context, info ports.WorkspaceInfo, _ string, _ []string) (ports.BranchWork, error) {
	got := w.branches[info.Branch]
	got.Branch = info.Branch
	return got, w.branchErr
}

func TestInspectSessionWork(t *testing.T) {
	broken := errors.New("git failed")
	dir := t.TempDir()
	// Archiving removes the worktree, and git then fails with a plain error.
	removed := filepath.Join(dir, "removed")
	ahead := map[string]ports.BranchWork{
		"b":      {HeadSHA: "tip", Unintegrated: 2},
		"other":  {HeadSHA: "tip2", Unintegrated: 1},
		"merged": {HeadSHA: "tip"},
	}
	for name, tc := range map[string]struct {
		workspace    inspectedWorkspace
		path, branch string
		base         string
		wantDirty    bool
		wantBranches []string
		wantErr      bool
	}{
		"clean and integrated":         {path: dir, branch: "merged"},
		"uncommitted":                  {path: dir, branch: "merged", workspace: inspectedWorkspace{observation: ports.WorkspaceObservation{Dirty: true}}, wantDirty: true},
		"unintegrated":                 {path: dir, branch: "b", wantBranches: []string{"b"}},
		"switched to another branch":   {path: dir, branch: "b", workspace: inspectedWorkspace{observation: ports.WorkspaceObservation{Branch: "other"}}, wantBranches: []string{"b", "other"}},
		"never changed from its start": {path: dir, branch: "b", base: "tip"},
		"worktree released":            {path: removed, branch: "b", workspace: inspectedWorkspace{observeErr: broken}, wantBranches: []string{"b"}},
		"no workspace":                 {},
		"unreadable worktree":          {path: dir, branch: "b", workspace: inspectedWorkspace{observeErr: broken}, wantBranches: []string{"b"}, wantErr: true},
		"unreadable repository":        {path: dir, branch: "b", workspace: inspectedWorkspace{branchErr: broken}, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			_, st, _, ws := newManager()
			workspace := tc.workspace
			workspace.fakeWorkspace, workspace.branches = ws, ahead
			m := New(Deps{Workspace: workspace, Store: st, Lifecycle: &fakeLCM{store: st}})
			st.sessions["mer-1"] = domain.SessionRecord{ID: "mer-1", ProjectID: "mer", Metadata: domain.SessionMetadata{WorkspacePath: tc.path, Branch: tc.branch, DiffBaseSHA: tc.base}}

			got, err := m.InspectSessionWork(context.Background(), "mer-1", nil)
			branches := []string{}
			for _, b := range got.Branches {
				branches = append(branches, b.Branch)
			}
			want := tc.wantBranches
			if want == nil {
				want = []string{}
			}
			if (err != nil) != tc.wantErr || got.Dirty != tc.wantDirty || !slices.Equal(branches, want) {
				t.Fatalf("InspectSessionWork = %+v, %v; want dirty=%v branches=%v err=%v", got, err, tc.wantDirty, want, tc.wantErr)
			}
		})
	}
}

// Only work the person accepted losing is forced; nothing of the session stays
// in the data folder, and releasing again is not an error.
func TestReleaseSessionForDelete(t *testing.T) {
	for name, force := range map[string]bool{"accepted loss": true, "nothing to lose": false} {
		t.Run(name, func(t *testing.T) {
			_, st, rt, ws := newManager()
			dataDir := t.TempDir()
			m := New(Deps{Runtime: rt, Agents: fakeAgents{}, Workspace: ws, Store: st, Lifecycle: &fakeLCM{store: st}, DataDir: dataDir})
			seedTerminal(st, "mer-1", domain.SessionMetadata{WorkspacePath: filepath.Join(dataDir, "worktrees", "mer-1"), Branch: "b"})
			var files []string
			for _, parts := range [][]string{{"chat-hosts", "mer-1"}, {"chat-hosts", "review-mer-1"}, {"prompts", "review-mer-1"}, {"hooks", "mer-1"}, {"pi-acp", "mer-1"}, {"handoffs", "mer-1"}} {
				dir := filepath.Join(append([]string{dataDir}, parts...)...)
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				files = append(files, dir)
			}
			other := filepath.Join(dataDir, "hooks", "mer-10")
			if err := os.MkdirAll(other, 0o700); err != nil {
				t.Fatal(err)
			}

			for range 2 {
				if err := m.ReleaseSessionForDelete(context.Background(), "mer-1", force); err != nil {
					t.Fatal(err)
				}
			}
			if forced := slices.Contains(ws.calls, "ForceDestroy:mer-1"); forced != force {
				t.Fatalf("workspace calls = %v, want forced=%v", ws.calls, force)
			}
			if force && len(ws.calls) != 1 {
				t.Fatalf("workspace calls = %v, want one forced removal", ws.calls)
			}
			for _, dir := range files {
				if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("%s remains (%v)", dir, err)
				}
			}
			if _, err := os.Stat(other); err != nil {
				t.Fatalf("another session's files removed: %v", err)
			}
		})
	}
}

func TestReleaseSessionForDeleteRefusesALiveSession(t *testing.T) {
	m, st, _, ws := newManager()
	st.sessions["mer-1"] = mkLive("mer-1")
	if err := m.ReleaseSessionForDelete(context.Background(), "mer-1", true); !errors.Is(err, ErrSessionNotTerminated) {
		t.Fatalf("err = %v, want ErrSessionNotTerminated", err)
	}
	if len(ws.calls) != 0 {
		t.Fatalf("touched the workspace: %v", ws.calls)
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

// A finished session can still have processes: replacing a chat orchestrator
// leaves its host running. They stop before anything it holds is removed, and
// one that will not stop keeps everything for a later try.
func TestReleaseSessionForDeleteStopsItsProcesses(t *testing.T) {
	for name, stopErr := range map[string]error{"stops": nil, "will not stop": errors.New("host is hung")} {
		t.Run(name, func(t *testing.T) {
			_, st, rt, ws := newManager()
			chat := &stopRecordingChat{recordingLauncher: &recordingLauncher{}, err: stopErr}
			dataDir := t.TempDir()
			m := New(Deps{Runtime: rt, Agents: fakeAgents{}, Workspace: ws, Store: st, Chat: chat,
				Lifecycle: &fakeLCM{store: st}, DataDir: dataDir})
			seedTerminal(st, "mer-1", domain.SessionMetadata{WorkspacePath: filepath.Join(dataDir, "worktrees", "mer-1"), Branch: "b", RuntimeHandleID: "tmux-mer-1"})
			host := filepath.Join(dataDir, "chat-hosts", "mer-1")
			if err := os.MkdirAll(host, 0o700); err != nil {
				t.Fatal(err)
			}

			err := m.ReleaseSessionForDelete(context.Background(), "mer-1", true)
			if !errors.Is(err, stopErr) {
				t.Fatalf("err = %v, want %v", err, stopErr)
			}
			if !slices.Equal(chat.stopped, []domain.SessionID{"mer-1"}) {
				t.Fatalf("stopped chats = %v", chat.stopped)
			}
			_, statErr := os.Stat(host)
			if stopErr != nil {
				if statErr != nil || len(ws.calls) != 0 {
					t.Fatalf("removed before the process stopped: %v, %v", statErr, ws.calls)
				}
				return
			}
			if rt.destroyed != 1 || !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("destroyed = %d, host folder = %v", rt.destroyed, statErr)
			}
		})
	}
}

type stopRecordingChat struct {
	*recordingLauncher
	err error
}

func (c *stopRecordingChat) StopChat(ctx context.Context, id domain.SessionID) error {
	if err := c.recordingLauncher.StopChat(ctx, id); err != nil {
		return err
	}
	return c.err
}
