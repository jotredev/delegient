package workerqueue

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestListShowsEveryEntryWithItsPlaceReasonAndStart(t *testing.T) {
	h := newHarness(1, 1)
	h.deps.set(6, []int{4})
	first := fromOrchestrator(10)
	first.Request.Prompt = "Build the queue"
	admit(t, h, first)
	admit(t, h, fromOrchestrator(6))
	view, err := h.svc.List(context.Background(), "p")
	if err != nil {
		t.Fatal(err)
	}
	if view.Capacity.Active != 1 || view.Capacity.Limit != 1 || len(view.Entries) != 2 {
		t.Fatalf("view = %+v", view)
	}
	a, b := view.Entries[0], view.Entries[1]
	if a.Position != 1 || a.IssueNumber != 10 || a.Reason != domain.QueueReasonCapacity || !strings.HasPrefix(a.Preview.Prompt, "Build the queue") {
		t.Fatalf("first = %+v", a)
	}
	if b.Position != 2 || b.Reason != domain.QueueReasonDependencies || len(b.WaitingOn) != 1 || b.WaitingOn[0] != 4 {
		t.Fatalf("second = %+v", b)
	}
}

// The preview of a task based on a plan's issue branch says the part is not
// reviewed, as the started worker's task will; a stacked task does not.
func TestListPreviewMarksOnlyPlanBasesAsParts(t *testing.T) {
	h := newHarness(1, 1)
	admit(t, h, fromOrchestrator(10))
	for issue, base := range map[int]string{11: "feat/19", 12: "feature/a"} {
		in := fromOrchestrator(issue)
		in.Request.Prompt, in.Request.BaseBranch = "Add search", base
		admit(t, h, in)
	}
	view, err := h.svc.List(context.Background(), "p")
	if err != nil {
		t.Fatal(err)
	}
	if h.deps.planReads != 1 {
		t.Fatalf("plan reads = %d, want one per List", h.deps.planReads)
	}
	for _, e := range view.Entries[1:] {
		part := e.IssueNumber == 11
		if got := strings.Contains(e.Preview.Prompt, "Do not request a built-in review"); got != part {
			t.Errorf("base of #%d: told not to request = %v, want %v", e.IssueNumber, got, part)
		}
	}
}

func TestRemoveByTheUserTellsTheOrchestrator(t *testing.T) {
	h := newHarness(1, 1)
	ticket := admit(t, h, fromOrchestrator(12))
	if err := h.svc.Remove(context.Background(), "p", ticket.Entry.ID, true); err != nil {
		t.Fatal(err)
	}
	if queueLen(t, h) != 0 {
		t.Fatal("entry still queued")
	}
	msgs := h.sessions.messages()
	if len(msgs) != 1 || msgs[0].to != "p-orch" || msgs[0].text != "The user removed queued task #12 from the queue. Do not spawn it again unless the user asks." {
		t.Fatalf("messages = %+v", msgs)
	}
}

func TestRemoveByTheOrchestratorSendsNothing(t *testing.T) {
	h := newHarness(1, 1)
	ticket := admit(t, h, fromOrchestrator(12))
	if err := h.svc.Remove(context.Background(), "p", ticket.Entry.ID, false); err != nil {
		t.Fatal(err)
	}
	if queueLen(t, h) != 0 || len(h.sessions.messages()) != 0 {
		t.Fatalf("queue=%d messages=%+v", queueLen(t, h), h.sessions.messages())
	}
}

func TestRemoveAnUnknownEntryIsNotFound(t *testing.T) {
	h := newHarness(1, 1)
	ticket := admit(t, h, fromOrchestrator(12))
	if err := h.svc.Remove(context.Background(), "p", 999, true); !errors.Is(err, ErrEntryNotFound) {
		t.Fatalf("err = %v; want ErrEntryNotFound", err)
	}
	if err := h.svc.Remove(context.Background(), "other", ticket.Entry.ID, true); !errors.Is(err, ErrEntryNotFound) {
		t.Fatalf("removing through another project: err = %v", err)
	}
	if queueLen(t, h) != 1 {
		t.Fatal("an entry of the project was removed through another project")
	}
}
