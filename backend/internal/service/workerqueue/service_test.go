package workerqueue

import (
	"context"
	"reflect"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func admit(t *testing.T, h *harness, in AdmitInput) Ticket {
	t.Helper()
	ticket, err := h.svc.Admit(context.Background(), in)
	if err != nil {
		t.Fatalf("Admit: %v", err)
	}
	if ticket.Release == nil {
		t.Fatal("Admit returned no Release")
	}
	return ticket
}

func TestAdmitReservesTheLastPlaceForConcurrentSpawns(t *testing.T) {
	h := newHarness(3, 2)
	first := admit(t, h, fromOrchestrator(10))
	if first.Queued {
		t.Fatal("a spawn with a place left was queued")
	}
	second := admit(t, h, fromOrchestrator(11))
	if !second.Queued || second.Entry.Reason != domain.QueueReasonCapacity || second.Position != 1 {
		t.Fatalf("second = %+v; want queued for capacity at position 1", second)
	}
	if second.Capacity.Active != 2 || second.Capacity.Limit != 3 {
		t.Fatalf("capacity = %+v", second.Capacity)
	}
	first.Release()
	third := admit(t, h, fromOrchestrator(12))
	if !third.Queued || third.Position != 2 {
		t.Fatalf("third = %+v; with a capacity entry ahead it must queue behind it", third)
	}
}

func TestAdmitNeverQueuesWhatTheUserStartsWithoutAskingForTheQueue(t *testing.T) {
	h := newHarness(1, 3)
	in := fromOrchestrator(10)
	in.ParentSessionID, in.Request.ParentSessionID = "", ""
	if ticket := admit(t, h, in); ticket.Queued {
		t.Fatal("a manual spawn was queued without asking")
	}
	in.ParentSessionID = "p-a1" // a worker, not an orchestrator
	if ticket := admit(t, h, in); ticket.Queued {
		t.Fatal("a spawn asked by a worker session was queued")
	}
}

func TestAdmitQueuesWhenTheAppAsksForTheQueue(t *testing.T) {
	h := newHarness(1, 1)
	in := fromOrchestrator(0)
	in.ParentSessionID, in.Request.ParentSessionID, in.WantsQueue = "", "", true
	ticket := admit(t, h, in)
	if !ticket.Queued || ticket.Entry.Reason != domain.QueueReasonCapacity || ticket.Entry.IssueNumber != 0 {
		t.Fatalf("ticket = %+v", ticket)
	}
}

func TestAdmitHoldsADependentSubIssueEvenWithPlacesFree(t *testing.T) {
	h := newHarness(5, 0)
	h.deps.set(6, []int{4})
	ticket := admit(t, h, fromOrchestrator(6))
	if !ticket.Queued || ticket.Entry.Reason != domain.QueueReasonDependencies || !reflect.DeepEqual(ticket.Entry.WaitingOn, []int{4}) {
		t.Fatalf("ticket = %+v", ticket)
	}
	// The app asking for the queue does not apply plan dependencies.
	in := fromOrchestrator(7)
	h.deps.set(7, []int{4})
	in.ParentSessionID, in.Request.ParentSessionID, in.WantsQueue = "", "", true
	if ticket := admit(t, h, in); ticket.Queued {
		t.Fatalf("a manual spawn was held for plan dependencies: %+v", ticket)
	}
}

func TestAdmitReturnsTheEntryAlreadyQueuedForTheSameIssue(t *testing.T) {
	h := newHarness(1, 1)
	first := admit(t, h, fromOrchestrator(10))
	again := admit(t, h, fromOrchestrator(10))
	if !first.Queued || !again.Queued || again.Entry.ID != first.Entry.ID {
		t.Fatalf("first = %+v, again = %+v", first, again)
	}
	if list, _ := h.store.ListQueuedSpawns(context.Background(), "p"); len(list) != 1 {
		t.Fatalf("queue = %+v", list)
	}
}

func TestAdmitNeverQueuesAttachmentsOrchestratorsOrStandaloneSpawns(t *testing.T) {
	h := newHarness(1, 5)
	withFiles := fromOrchestrator(10)
	withFiles.HasAttachments = true
	orch := fromOrchestrator(11)
	orch.Kind = domain.KindOrchestrator
	standalone := fromOrchestrator(12)
	standalone.ProjectID = ""
	for name, in := range map[string]AdmitInput{"attachments": withFiles, "orchestrator": orch, "standalone": standalone} {
		if ticket := admit(t, h, in); ticket.Queued {
			t.Fatalf("%s spawn was queued", name)
		}
	}
}

func TestAdmitIgnoresTheLimitWhenUnlimited(t *testing.T) {
	h := newHarness(0, 40)
	if ticket := admit(t, h, fromOrchestrator(10)); ticket.Queued || !ticket.Capacity.Unlimited {
		t.Fatalf("ticket = %+v", ticket)
	}
}

func TestCapacityCountsOnlyWorkersHoldingAPlace(t *testing.T) {
	h := newHarness(5, 2)
	h.sessions.sessions = append(h.sessions.sessions, worker("p-m", "p", domain.StatusMerged), worker("q-1", "q", domain.StatusWorking))
	c, err := h.svc.Capacity(context.Background(), "p")
	if err != nil || c.Active != 2 || c.Limit != 5 || c.Unlimited {
		t.Fatalf("Capacity = %+v, %v", c, err)
	}
}
