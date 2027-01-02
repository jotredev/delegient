package workerqueue

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/cdc"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func queueLen(t *testing.T, h *harness) int {
	t.Helper()
	list, err := h.store.ListQueuedSpawns(context.Background(), "p")
	if err != nil {
		t.Fatal(err)
	}
	return len(list)
}

func dispatch(t *testing.T, h *harness) {
	t.Helper()
	if err := h.svc.Dispatch(context.Background(), "p"); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
}

func TestDispatchStartsAQueuedTaskWhenAWorkerMerges(t *testing.T) {
	h := newHarness(1, 1)
	if ticket := admit(t, h, fromOrchestrator(12)); !ticket.Queued {
		t.Fatal("expected the spawn to wait")
	}
	dispatch(t, h)
	if h.sessions.spawnCount() != 0 {
		t.Fatal("started while the only place is held")
	}
	h.sessions.setStatus("p-a1", domain.StatusMerged)
	dispatch(t, h)
	if h.sessions.spawnCount() != 1 || queueLen(t, h) != 0 {
		t.Fatalf("spawned=%d queue=%d", h.sessions.spawnCount(), queueLen(t, h))
	}
	cfg := h.sessions.spawned[0]
	if cfg.IssueID != "12" || cfg.Kind != domain.KindWorker || cfg.ProjectID != "p" || cfg.ParentSessionID != "p-orch" || cfg.DisplayName != "task 12" {
		t.Fatalf("spawn config = %+v", cfg)
	}
	msgs := h.sessions.messages()
	if len(msgs) != 1 || msgs[0].to != "p-orch" || msgs[0].text != "Queued task #12 started as session p-w1." {
		t.Fatalf("messages = %+v", msgs)
	}
	if got := ports.MessageOriginFromContext(msgs[0].ctx); got != "delegient" {
		t.Fatalf("notice origin = %q", got)
	}
}

func TestDispatchStartsADependentTaskOnceItsDependencyMerges(t *testing.T) {
	h := newHarness(5, 0)
	h.deps.set(6, []int{4})
	admit(t, h, fromOrchestrator(6))
	dispatch(t, h)
	if h.sessions.spawnCount() != 0 {
		t.Fatal("started before its dependency merged")
	}
	h.deps.set(6, []int{})
	dispatch(t, h)
	if h.sessions.spawnCount() != 1 || queueLen(t, h) != 0 {
		t.Fatalf("spawned=%d queue=%d", h.sessions.spawnCount(), queueLen(t, h))
	}
}

func TestDispatchDoesNotLetAWaitingDependencyBlockLaterTasks(t *testing.T) {
	h := newHarness(1, 1)
	h.deps.set(6, []int{4})
	admit(t, h, fromOrchestrator(6))
	admit(t, h, fromOrchestrator(7))
	h.sessions.setStatus("p-a1", domain.StatusTerminated)
	dispatch(t, h)
	if h.sessions.spawnCount() != 1 || h.sessions.spawned[0].IssueID != "7" {
		t.Fatalf("spawned = %+v; want only #7", h.sessions.spawned)
	}
	list, _ := h.store.ListQueuedSpawns(context.Background(), "p")
	if len(list) != 1 || list[0].IssueNumber != 6 || list[0].Reason != domain.QueueReasonDependencies {
		t.Fatalf("queue = %+v", list)
	}
}

func TestDispatchStartsOnlyAsManyAsThereArePlaces(t *testing.T) {
	h := newHarness(2, 2)
	admit(t, h, fromOrchestrator(10))
	admit(t, h, fromOrchestrator(11))
	admit(t, h, fromOrchestrator(12))
	h.sessions.setStatus("p-a1", domain.StatusMerged)
	dispatch(t, h)
	if h.sessions.spawnCount() != 1 || h.sessions.spawned[0].IssueID != "10" {
		t.Fatalf("spawned = %+v; want only the oldest", h.sessions.spawned)
	}
	list, _ := h.store.ListQueuedSpawns(context.Background(), "p")
	if len(list) != 2 || list[0].Reason != domain.QueueReasonCapacity {
		t.Fatalf("queue = %+v", list)
	}
}

func TestDispatchDropsATaskThatFailsToStartAndSaysSo(t *testing.T) {
	h := newHarness(1, 0)
	h.sessions.sessions = append(h.sessions.sessions, worker("p-a1", "p", domain.StatusWorking))
	admit(t, h, fromOrchestrator(12))
	h.sessions.setStatus("p-a1", domain.StatusMerged)
	h.sessions.spawnErr = errors.New("no worktree")
	dispatch(t, h)
	dispatch(t, h)
	if queueLen(t, h) != 0 {
		t.Fatal("a failed start stayed in the queue")
	}
	msgs := h.sessions.messages()
	if len(msgs) != 1 || msgs[0].text != "Queued task #12 failed to start: no worktree." {
		t.Fatalf("messages = %+v", msgs)
	}
}

func TestDispatchTellsTheNewestLiveOrchestratorOrNobody(t *testing.T) {
	h := newHarness(1, 1)
	admit(t, h, fromOrchestrator(12))
	h.sessions.mu.Lock()
	h.sessions.sessions[0].IsTerminated = true
	newer := orchestrator("p-orch2", "p")
	newer.CreatedAt = newer.CreatedAt.Add(time.Hour)
	h.sessions.sessions = append(h.sessions.sessions, newer)
	h.sessions.mu.Unlock()
	h.sessions.setStatus("p-a1", domain.StatusMerged)
	dispatch(t, h)
	if msgs := h.sessions.messages(); len(msgs) != 1 || msgs[0].to != "p-orch2" {
		t.Fatalf("messages = %+v; want the newest live orchestrator", msgs)
	}

	h2 := newHarness(1, 1)
	admit(t, h2, fromOrchestrator(12))
	h2.sessions.mu.Lock()
	h2.sessions.sessions[0].IsTerminated = true
	h2.sessions.mu.Unlock()
	h2.sessions.setStatus("p-a1", domain.StatusMerged)
	dispatch(t, h2)
	if h2.sessions.spawnCount() != 1 || len(h2.sessions.messages()) != 0 {
		t.Fatalf("spawned=%d messages=%+v; the task starts and nobody is told", h2.sessions.spawnCount(), h2.sessions.messages())
	}
}

func TestPlanChangedDropsTheEntriesOfRemovedNodesSilently(t *testing.T) {
	h := newHarness(1, 1)
	admit(t, h, fromOrchestrator(6))
	manual := fromOrchestrator(8)
	manual.ParentSessionID, manual.Request.ParentSessionID, manual.WantsQueue = "", "", true
	admit(t, h, manual)
	h.svc.PlanChanged(context.Background(), "p", []int{6, 8})
	list, _ := h.store.ListQueuedSpawns(context.Background(), "p")
	if len(list) != 1 || list[0].IssueNumber != 8 {
		t.Fatalf("queue = %+v; only the orchestrator's entry of a removed node goes", list)
	}
	if len(h.sessions.messages()) != 0 || h.sessions.spawnCount() != 0 {
		t.Fatal("removing a node from the plan sent a notice or started something")
	}
}

func TestDispatchKeepsAPlanningTaskWhosePlanCannotBeChecked(t *testing.T) {
	h := newHarness(1, 1)
	planned := fromOrchestrator(12)
	planned.Request.ClientRequestID = "planning:p:r1"
	admit(t, h, planned)
	admit(t, h, fromOrchestrator(13))
	var asked []string
	checkErr := errors.New("database is busy")
	h.svc.SetPlanCheck(func(_ context.Context, _ domain.ProjectID, id string) (bool, error) {
		asked = append(asked, id)
		return false, checkErr
	})

	h.sessions.setStatus("p-a1", domain.StatusMerged)
	dispatch(t, h)
	if h.sessions.spawnCount() != 0 || queueLen(t, h) != 2 {
		t.Fatalf("spawned=%d queue=%d, want the task kept", h.sessions.spawnCount(), queueLen(t, h))
	}
	checkErr = nil
	dispatch(t, h)
	if h.sessions.spawnCount() != 1 || queueLen(t, h) != 1 || h.sessions.spawned[0].IssueID != "12" {
		t.Fatalf("spawned=%+v queue=%d", h.sessions.spawned, queueLen(t, h))
	}
	if len(asked) != 2 {
		t.Fatalf("asked = %v, want only about the planning task", asked)
	}
}

type fakeBus struct {
	mu       sync.Mutex
	handlers []func(cdc.Event)
}

func (b *fakeBus) Subscribe(fn func(cdc.Event)) func() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers = append(b.handlers, fn)
	return func() {}
}

func (b *fakeBus) publish(e cdc.Event) {
	b.mu.Lock()
	hs := append([]func(cdc.Event){}, b.handlers...)
	b.mu.Unlock()
	for _, h := range hs {
		h(e)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestStartRunsTasksLeftQueuedBeforeARestart(t *testing.T) {
	h := newHarness(1, 1)
	admit(t, h, fromOrchestrator(12))
	h.sessions.setStatus("p-a1", domain.StatusMerged)
	restarted := New(Deps{Store: h.store, Sessions: h.sessions, Projects: fakeProjects{"p": limitOf(1)}, Dependencies: h.deps})
	stop := restarted.Start(context.Background(), &fakeBus{})
	defer stop()
	waitFor(t, func() bool { return h.sessions.spawnCount() == 1 })
}

func TestStartReactsToAWorkerEvent(t *testing.T) {
	h := newHarness(1, 1)
	admit(t, h, fromOrchestrator(12))
	bus := &fakeBus{}
	stop := h.svc.Start(context.Background(), bus)
	defer stop()
	time.Sleep(50 * time.Millisecond)
	if h.sessions.spawnCount() != 0 {
		t.Fatal("started with no free place")
	}
	h.sessions.setStatus("p-a1", domain.StatusMerged)
	bus.publish(cdc.Event{ProjectID: "p", SessionID: "p-a1", Type: cdc.EventSessionUpdated})
	waitFor(t, func() bool { return h.sessions.spawnCount() == 1 })
}

func TestDispatchDropsTheQueueOfAProjectThatIsGone(t *testing.T) {
	h := newHarness(1, 1)
	admit(t, h, fromOrchestrator(12))
	gone := New(Deps{Store: h.store, Sessions: h.sessions, Projects: fakeProjects{}, Dependencies: h.deps})
	if err := gone.Dispatch(context.Background(), "p"); err != nil {
		t.Fatal(err)
	}
	if queueLen(t, h) != 0 || h.sessions.spawnCount() != 0 || len(h.sessions.messages()) != 0 {
		t.Fatalf("queue=%d spawned=%d messages=%d", queueLen(t, h), h.sessions.spawnCount(), len(h.sessions.messages()))
	}
}

func TestDispatchStartsAQueuedTaskWithItsTaskType(t *testing.T) {
	h := newHarness(1, 1)
	in := fromOrchestrator(12)
	in.Request.TaskType = domain.TaskTypeFix
	if ticket := admit(t, h, in); !ticket.Queued {
		t.Fatal("expected the spawn to wait")
	}
	h.sessions.setStatus("p-a1", domain.StatusMerged)
	dispatch(t, h)
	if h.sessions.spawnCount() != 1 {
		t.Fatalf("spawned=%d, want 1", h.sessions.spawnCount())
	}
	if got := h.sessions.spawned[0].TaskType; got != domain.TaskTypeFix {
		t.Fatalf("SpawnConfig.TaskType = %q, want fix", got)
	}
}

func TestNoticesGoToTheAskersOrchestrator(t *testing.T) {
	h := newHarness(1, 0)
	newer := orchestrator("p-newer", "p")
	newer.CreatedAt = newer.CreatedAt.Add(time.Hour)
	child := worker("p-child", "p", domain.StatusWorking)
	child.OrchestratorSessionID = "p-orch"
	h.sessions.sessions = append(h.sessions.sessions, newer, child)
	for parent, want := range map[domain.SessionID]domain.SessionID{
		"p-orch":  "p-orch",  // the orchestrator that asked
		"p-child": "p-orch",  // the asking worker's orchestrator
		"p-gone":  "p-newer", // nobody to prefer: the newest
	} {
		before := len(h.sessions.messages())
		h.svc.tellOrchestrator(context.Background(), domain.QueuedSpawn{ProjectID: "p", Request: domain.QueuedSpawnRequest{ParentSessionID: parent}}, "hi")
		msgs := h.sessions.messages()
		if len(msgs) != before+1 || msgs[before].to != want {
			t.Fatalf("parent %s: messages = %v, want %s", parent, msgs[before:], want)
		}
	}
}
