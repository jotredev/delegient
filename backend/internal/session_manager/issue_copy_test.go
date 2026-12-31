package sessionmanager

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

type fakeIssueCopies struct {
	unsaved bool
	readErr error
	removed []string
}

func (f *fakeIssueCopies) Unsaved(context.Context, domain.SessionRecord) (bool, error) {
	return f.unsaved, f.readErr
}

func (f *fakeIssueCopies) Remove(_ context.Context, rec domain.SessionRecord, force bool) error {
	if f.unsaved && !force {
		return fmt.Errorf("copy: %w", ports.ErrWorkspaceDirty)
	}
	f.removed = append(f.removed, fmt.Sprintf("%s:%v", rec.ID, force))
	return nil
}

func issueCopyManager(t *testing.T, copies *fakeIssueCopies) (*Manager, *fakeStore) {
	t.Helper()
	_, st, rt, ws := newManager()
	m := New(Deps{Runtime: rt, Agents: fakeAgents{}, Workspace: ws, Store: st, Lifecycle: &fakeLCM{store: st},
		DataDir: t.TempDir(), IssueCopies: copies})
	seedTerminal(st, "mer-1", domain.SessionMetadata{})
	rec := st.sessions["mer-1"]
	rec.Kind = domain.KindOrchestrator
	st.sessions["mer-1"] = rec
	return m, st
}

func TestInspectSessionWorkCountsTheIssueCopy(t *testing.T) {
	broken := errors.New("git failed")
	for name, copies := range map[string]*fakeIssueCopies{
		"clean": {}, "unsaved": {unsaved: true}, "unreadable": {readErr: broken},
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := issueCopyManager(t, copies)
			work, err := m.InspectSessionWork(context.Background(), "mer-1", nil)
			if work.Dirty != copies.unsaved || !errors.Is(err, copies.readErr) {
				t.Fatalf("work = %+v, %v", work, err)
			}
		})
	}
}

func TestDeletingAnOrchestratorRemovesItsIssueCopy(t *testing.T) {
	ctx := context.Background()
	for _, force := range []bool{false, true} {
		copies := &fakeIssueCopies{unsaved: force}
		m, _ := issueCopyManager(t, copies)
		if err := m.ReleaseSessionForDelete(ctx, "mer-1", force); err != nil {
			t.Fatal(err)
		}
		if want := []string{fmt.Sprintf("mer-1:%v", force)}; !slices.Equal(copies.removed, want) {
			t.Fatalf("removed = %v, want %v", copies.removed, want)
		}
	}

	copies := &fakeIssueCopies{}
	m, st := issueCopyManager(t, copies)
	if err := m.DeleteSession(ctx, "mer-1", false); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.sessions["mer-1"]; ok || len(copies.removed) != 1 {
		t.Fatalf("session kept=%v removed=%v", ok, copies.removed)
	}
}

func TestUnconfirmedChangesInTheCopyStopADelete(t *testing.T) {
	ctx := context.Background()
	m, st := issueCopyManager(t, &fakeIssueCopies{unsaved: true})

	if err := m.ReleaseSessionForDelete(ctx, "mer-1", false); !errors.Is(err, ports.ErrWorkspaceDirty) {
		t.Fatalf("release = %v", err)
	}
	if err := m.DeleteSession(ctx, "mer-1", false); !errors.Is(err, ErrWorkspaceNotReleased) {
		t.Fatalf("delete = %v", err)
	}
	if _, ok := st.sessions["mer-1"]; !ok {
		t.Fatal("orchestrator deleted")
	}
}

func TestWorkersNeverTouchIssueCopies(t *testing.T) {
	copies := &fakeIssueCopies{unsaved: true}
	m, st := issueCopyManager(t, copies)
	seedTerminal(st, "mer-2", domain.SessionMetadata{})

	work, err := m.InspectSessionWork(context.Background(), "mer-2", nil)
	if err != nil || work.Dirty {
		t.Fatalf("work = %+v, %v", work, err)
	}
	if err := m.ReleaseSessionForDelete(context.Background(), "mer-2", false); err != nil {
		t.Fatal(err)
	}
	if len(copies.removed) != 0 {
		t.Fatalf("removed = %v", copies.removed)
	}
}

// Cleanup reclaims a clean copy and leaves one with unsaved changes.
func TestCleanupRemovesOnlyACleanIssueCopy(t *testing.T) {
	for _, unsaved := range []bool{false, true} {
		copies := &fakeIssueCopies{unsaved: unsaved}
		m, st := issueCopyManager(t, copies)
		rec := st.sessions["mer-1"]
		rec.Metadata.WorkspacePath = "/ws/mer-1"
		st.sessions["mer-1"] = rec

		res, err := m.Cleanup(context.Background(), "mer")
		if err != nil || len(res.Cleaned) != 1 || len(res.Skipped) != 0 {
			t.Fatalf("cleanup = %+v, %v", res, err)
		}
		want := []string{"mer-1:false"}
		if unsaved {
			want = nil
		}
		if !slices.Equal(copies.removed, want) {
			t.Fatalf("unsaved=%v removed = %v", unsaved, copies.removed)
		}
	}
}
