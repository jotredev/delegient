package workerqueue

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// A start cut short by the daemon stopping keeps the task queued for the next run.
func TestDispatchKeepsATaskWhoseStartWasCutShort(t *testing.T) {
	h := newHarness(1, 1)
	admit(t, h, fromOrchestrator(12))
	h.sessions.setStatus("p-a1", domain.StatusMerged)
	h.sessions.spawnErr = fmt.Errorf("spawn: %w", context.Canceled)
	dispatch(t, h)
	if queueLen(t, h) != 1 {
		t.Fatal("a start cut short by shutdown dropped the queued task")
	}
	if msgs := h.sessions.messages(); len(msgs) != 0 {
		t.Fatalf("messages = %+v; a cut-short start is not a failure", msgs)
	}
	h.sessions.spawnErr = nil
	dispatch(t, h)
	if queueLen(t, h) != 0 || h.sessions.spawnCount() != 1 {
		t.Fatalf("queue=%d spawned=%d; the kept task starts on the next pass", queueLen(t, h), h.sessions.spawnCount())
	}
}

// A task the person queued from the app was asked by no orchestrator: none is told about it.
func TestATaskTheUserQueuedTellsNoOrchestrator(t *testing.T) {
	h := newHarness(1, 1)
	in := fromOrchestrator(12)
	in.ParentSessionID, in.Request.ParentSessionID, in.WantsQueue = "", "", true
	ticket := admit(t, h, in)
	h.sessions.setStatus("p-a1", domain.StatusMerged)
	dispatch(t, h)
	if h.sessions.spawnCount() != 1 {
		t.Fatal("the user's queued task did not start")
	}
	in2 := fromOrchestrator(13)
	in2.ParentSessionID, in2.Request.ParentSessionID, in2.WantsQueue = "", "", true
	h.sessions.setStatus(domain.SessionID("p-w1"), domain.StatusWorking)
	t2 := admit(t, h, in2)
	if err := h.svc.Remove(context.Background(), "p", t2.Entry.ID, true); err != nil {
		t.Fatal(err)
	}
	if msgs := h.sessions.messages(); len(msgs) != 0 {
		t.Fatalf("messages = %+v; an orchestrator was told about the user's own task", msgs)
	}
	_ = ticket
}

// A retried request with the same client request id returns its queued entry instead of a second one.
func TestAdmitDedupesARetriedRequestByClientRequestID(t *testing.T) {
	h := newHarness(1, 1)
	in := fromOrchestrator(0)
	in.ParentSessionID, in.Request.ParentSessionID, in.WantsQueue = "", "", true
	in.Request.ClientRequestID, in.Request.ClientRequestHash = "cid-1", "hash-1"
	first := admit(t, h, in)
	again := admit(t, h, in)
	if !first.Queued || !again.Queued || again.Entry.ID != first.Entry.ID || queueLen(t, h) != 1 {
		t.Fatalf("first=%+v again=%+v queue=%d", first.Entry, again.Entry, queueLen(t, h))
	}
	h.sessions.setStatus("p-a1", domain.StatusMerged)
	dispatch(t, h)
	if got := h.sessions.spawned[0]; got.ClientRequestID != "cid-1" || got.ClientRequestHash != "hash-1" {
		t.Fatalf("started spawn lost its client request id: %+v", got)
	}
}

// A retry whose first attempt already started a session is not queued: Spawn replays that session.
func TestAdmitLetsAReplayedRequestThrough(t *testing.T) {
	h := newHarness(1, 1)
	h.svc.d.ClientRequests = fakeClientRequests{"cid-1": true}
	in := fromOrchestrator(12)
	in.Request.ClientRequestID = "cid-1"
	if ticket := admit(t, h, in); ticket.Queued {
		t.Fatal("a retry of a request that already started a session was queued")
	}
}

type fakeClientRequests map[string]bool

func (f fakeClientRequests) GetSessionByClientRequestID(_ context.Context, id string) (domain.SessionRecord, bool, error) {
	if f[id] {
		return domain.SessionRecord{ID: "p-done"}, true, nil
	}
	return domain.SessionRecord{}, false, nil
}

var _ = errors.New
