package sessionmanager

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Orchestrators once shared one folder per project: deleting one of them must
// leave that folder to the others, live or archived, and still finish.
func TestDeletingASessionLeavesASharedWorktree(t *testing.T) {
	const folder = "/ws/shared"
	for name, tc := range map[string]struct {
		other       bool
		otherLive   bool
		wantRemoved bool
	}{
		"used by a live session":      {other: true, otherLive: true},
		"used by an archived session": {other: true},
		"its own":                     {wantRemoved: true},
	} {
		for mode, force := range map[string]bool{"forced": true, "unforced": false} {
			t.Run(name+" "+mode, func(t *testing.T) {
				_, st, rt, ws := newManager()
				m := New(Deps{Runtime: rt, Agents: fakeAgents{}, Workspace: ws, Store: st, Lifecycle: &fakeLCM{store: st}, DataDir: t.TempDir()})
				seed := func(id string) {
					seedTerminal(st, domain.SessionID(id), domain.SessionMetadata{WorkspacePath: folder, WorkspaceRepoPath: "/repo", Branch: "b"})
					rec := st.sessions[domain.SessionID(id)]
					rec.Kind = domain.KindOrchestrator
					st.sessions[rec.ID] = rec
				}
				seed("mer-1")
				if tc.other {
					seed("mer-2")
					other := st.sessions["mer-2"]
					other.IsTerminated = !tc.otherLive
					st.sessions["mer-2"] = other
				}

				for range 2 {
					if err := m.ReleaseSessionForDelete(context.Background(), "mer-1", force); err != nil {
						t.Fatal(err)
					}
				}
				if err := m.DeleteSession(context.Background(), "mer-1", true); err != nil {
					t.Fatalf("the delete was left blocked: %v", err)
				}
				removed := slices.ContainsFunc(ws.calls, func(call string) bool { return strings.Contains(call, "Destroy") })
				if removed != tc.wantRemoved {
					t.Fatalf("workspace calls = %v, want removed=%v", ws.calls, tc.wantRemoved)
				}
			})
		}
	}
}

// Deleting stops the orchestrator first, which must not take the folder either.
func TestKillingAnOrchestratorLeavesASharedWorktree(t *testing.T) {
	for name, shared := range map[string]bool{"shared with an archived one": true, "its own": false} {
		t.Run(name, func(t *testing.T) {
			m, st, _, ws := newManager()
			rec := mkLive("mer-1")
			rec.Kind, rec.Metadata.WorkspaceRepoPath = domain.KindOrchestrator, "/repo"
			st.sessions["mer-1"] = rec
			if shared {
				seedTerminal(st, "mer-2", domain.SessionMetadata{WorkspacePath: rec.Metadata.WorkspacePath})
			}
			if _, err := m.Kill(context.Background(), "mer-1"); err != nil {
				t.Fatal(err)
			}
			removed := slices.ContainsFunc(ws.calls, func(call string) bool { return strings.Contains(call, "Destroy") })
			if removed == shared || !st.sessions["mer-1"].IsTerminated {
				t.Fatalf("workspace calls = %v, terminated = %v", ws.calls, st.sessions["mer-1"].IsTerminated)
			}
		})
	}
}
