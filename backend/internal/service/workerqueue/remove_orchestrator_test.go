package workerqueue

import (
	"context"
	"errors"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func queuedParents(t *testing.T, h *harness) []domain.SessionID {
	t.Helper()
	entries, err := h.store.ListQueuedSpawns(context.Background(), "p")
	if err != nil {
		t.Fatal(err)
	}
	out := []domain.SessionID{}
	for _, e := range entries {
		out = append(out, e.Request.ParentSessionID)
	}
	return out
}

// twoOrchestratorsQueued is a full project with one task queued by each of two
// orchestrators.
func twoOrchestratorsQueued(t *testing.T) (*harness, domain.SessionID, domain.SessionID) {
	t.Helper()
	h := newHarness(1, 1)
	first := fromOrchestrator(10)
	mine := first.ParentSessionID
	other := domain.SessionID("p-other")
	h.sessions.sessions = append(h.sessions.sessions, orchestrator(other, "p"))
	second := fromOrchestrator(11)
	second.ParentSessionID, second.Request.ParentSessionID = other, other
	admit(t, h, first)
	admit(t, h, second)
	return h, mine, other
}

func TestRemoveOrchestratorCancelsOnlyItsQueuedTasks(t *testing.T) {
	h, mine, other := twoOrchestratorsQueued(t)

	err := h.svc.RemoveOrchestrator(context.Background(), "p", mine, func(cancelQueued func() error) error {
		// A place frees while the orchestrator is being deleted: its task must
		// not start.
		h.sessions.setStatus("p-a1", domain.StatusTerminated)
		if err := h.svc.Dispatch(context.Background(), "p"); err != nil {
			return err
		}
		for _, cfg := range h.sessions.spawned {
			if cfg.ParentSessionID == mine {
				t.Fatalf("a task of the orchestrator being deleted started: %+v", cfg)
			}
		}
		return cancelQueued()
	})
	if err != nil {
		t.Fatalf("RemoveOrchestrator: %v", err)
	}
	if got := queuedParents(t, h); len(got) != 0 {
		t.Fatalf("queue = %v, want the deleted orchestrator's task cancelled", got)
	}
	if len(h.sessions.spawned) != 1 || h.sessions.spawned[0].ParentSessionID != other {
		t.Fatalf("spawned = %+v, want only the other orchestrator's task", h.sessions.spawned)
	}
	for _, m := range h.sessions.messages() {
		if m.to == mine {
			t.Fatalf("told the deleted orchestrator: %+v", m)
		}
	}
}

func TestRemoveOrchestratorKeepsItsTasksWhenItIsNotStopped(t *testing.T) {
	h, mine, other := twoOrchestratorsQueued(t)
	boom := errors.New("boom")

	if err := h.svc.RemoveOrchestrator(context.Background(), "p", mine, func(func() error) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	got := queuedParents(t, h)
	if len(got) != 2 || got[0] != mine || got[1] != other {
		t.Fatalf("queue = %v, want both tasks", got)
	}
}

// Once stopped, its tasks must not start even if the deletion then fails, and
// deleting again finds nothing left to cancel.
func TestRemoveOrchestratorCancelsItsTasksOnceStopped(t *testing.T) {
	h, mine, other := twoOrchestratorsQueued(t)
	boom := errors.New("boom")
	stopThenFail := func(cancelQueued func() error) error {
		if err := cancelQueued(); err != nil {
			return err
		}
		return boom
	}

	for range 2 {
		if err := h.svc.RemoveOrchestrator(context.Background(), "p", mine, stopThenFail); !errors.Is(err, boom) {
			t.Fatalf("err = %v, want boom", err)
		}
		if got := queuedParents(t, h); len(got) != 1 || got[0] != other {
			t.Fatalf("queue = %v, want only the other orchestrator's task", got)
		}
	}
}
