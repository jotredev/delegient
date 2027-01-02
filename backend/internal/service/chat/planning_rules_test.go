package chat_test

// The real chat and planning services together over one store, one case per
// combination of chat state, queue and action. Two rules decide them all: a chat
// with live work is not stopped, and only the queue Planning held is resumed.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	chatsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/chat"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/store"
)

type planningSessions struct {
	planning.Sessions
	w *planningWorld
}

func (s planningSessions) Kill(ctx context.Context, id domain.SessionID) (bool, error) {
	// As a real kill does, it leaves the chat with no controller.
	err := s.w.h.svc.Stop(ctx, id)
	s.w.update(func(rec *domain.SessionRecord) { rec.IsTerminated = true })
	return true, err
}

func (s planningSessions) Restore(context.Context, domain.SessionID) (sessionsvc.RestoreOutcome, error) {
	s.w.update(func(rec *domain.SessionRecord) { rec.IsTerminated = false })
	return sessionsvc.RestoreOutcome{}, nil
}

type planningWorld struct {
	t    *testing.T
	h    *harness
	p    *planning.Service
	dir  string
	idea string
}

func newPlanningWorld(t *testing.T) *planningWorld { return newPlanningWorldOn(t, newHarness(t)) }

func newPlanningWorldOn(t *testing.T, h *harness) *planningWorld {
	w := &planningWorld{t: t, h: h, dir: t.TempDir()}
	w.update(func(rec *domain.SessionRecord) {
		rec.Kind = domain.KindPlanner
		rec.Activity.State = domain.ActivityIdle
	})
	w.restart()
	idea, err := w.p.CreateIdea(context.Background(), testProject, planning.IdeaInput{Title: "Offline"}, planning.Actor{Session: testSession})
	w.must(err)
	w.idea = idea.ID
	return w
}

// restart builds Planning anew over the same store, as a daemon start does.
func (w *planningWorld) restart() {
	w.p = planning.New(planning.Deps{Store: w.h.st, Sessions: planningSessions{w: w}, DataDir: w.dir})
	w.h.svc.SetChatGate(w.p)
	w.p.SetChats(w.h.svc)
}

func (w *planningWorld) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *planningWorld) record() domain.SessionRecord {
	w.t.Helper()
	rec, ok, err := w.h.st.GetSession(context.Background(), testSession)
	if err != nil || !ok {
		w.t.Fatalf("session: %v, %v", ok, err)
	}
	return rec
}

func (w *planningWorld) update(change func(*domain.SessionRecord)) {
	w.t.Helper()
	rec := w.record()
	change(&rec)
	w.must(w.h.st.UpdateSession(context.Background(), rec))
}

func (w *planningWorld) activity(state domain.ActivityState) {
	w.update(func(rec *domain.SessionRecord) { rec.Activity.State = state })
}

func (w *planningWorld) send(text string) {
	w.t.Helper()
	_, err := w.h.svc.Send(context.Background(), testSession, ports.ChatUserMessage{
		Text: text, ClientMessageID: text, Origin: domain.MessageOriginHuman,
	})
	w.must(err)
}

// respond leaves the agent answering a first message.
func (w *planningWorld) respond() {
	w.send("first")
	w.h.conv.emit(ports.ChatEvent{Kind: ports.ChatEventTurnStarted, ProviderTurnID: "provider-turn-1"})
	w.activity(domain.ActivityActive)
}

// end finishes the first turn and waits until the controller is done with it.
func (w *planningWorld) end(state domain.TurnState, cause error) {
	w.t.Helper()
	w.h.conv.emit(ports.ChatEvent{Kind: ports.ChatEventTurnCompleted, ProviderTurnID: "provider-turn-1", TurnState: state, Err: cause})
	w.settled()
	if errors.Is(cause, ports.ErrChatAuthRequired) {
		w.activity(domain.ActivityWaitingInput)
	} else {
		w.activity(domain.ActivityIdle)
	}
}

func (w *planningWorld) settled() {
	w.t.Helper()
	w.h.awaitSnapshot(w.t, func(s store.ConversationSnapshot) bool {
		return len(s.Turns) > 0 && s.Turns[0].State != domain.TurnStateRunning
	})
	controller, err := w.h.svc.Controller(testSession)
	w.must(err)
	// Takes the dispatch lock, so the completion's drain has finished.
	_, _ = controller.RetryTurn(context.Background(), "none")
}

func (w *planningWorld) implement(done bool) {
	w.t.Helper()
	_, err := w.p.SetDone(context.Background(), w.idea, done)
	w.must(err)
}

func (w *planningWorld) sweep() { w.p.SettleChats(context.Background(), testProject) }

func (w *planningWorld) expect(stopped bool, sent int) {
	w.t.Helper()
	if got := w.record().IsTerminated; got != stopped {
		w.t.Errorf("stopped = %v, want %v", got, stopped)
	}
	if got := w.h.conv.sentTexts(); len(got) != sent {
		w.t.Errorf("provider got %v, want %d messages", got, sent)
	}
}

// disconnect loses the provider connection without proof that its work ended,
// which leaves no controller and any running turn as it was.
func (w *planningWorld) disconnect() {
	w.t.Helper()
	w.h.conv.emit(ports.ChatEvent{
		Kind: ports.ChatEventControllerState, ControllerState: ports.ChatControllerStopped,
		Err: ports.ErrChatRecoveryInconclusive,
	})
	w.must(w.h.conv.Close())
	w.h.ctrl.Wait()
	// The registry drops the controller from its own goroutine.
	w.eventually("the controller to be dropped", func() bool {
		_, err := w.h.svc.Controller(testSession)
		return errors.Is(err, chatsvc.ErrNoController)
	})
	w.activity(domain.ActivityExited)
}

func (w *planningWorld) eventually(what string, done func() bool) {
	w.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			w.t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// queued answers with two follow-ups waiting behind the first message.
func (w *planningWorld) queued() {
	w.respond()
	w.send("second")
	w.send("third")
}

// held leaves the queue waiting because the last plan was implemented mid-answer.
func (w *planningWorld) held() {
	w.queued()
	w.implement(true)
	w.end(domain.TurnStateCompleted, nil)
}

func TestImplementingAndUnmarkingAChat(t *testing.T) {
	for name, run := range map[string]func(*planningWorld){
		"idle, empty queue": func(w *planningWorld) {
			w.implement(true)
			w.expect(true, 0)
			w.implement(false)
			w.expect(false, 0)
		},
		"dispatched before the turn starts": func(w *planningWorld) {
			entered, release := make(chan struct{}), make(chan struct{})
			w.h.conv.onSend = func(string) { close(entered); <-release }
			sent := make(chan error, 1)
			go func() {
				_, err := w.h.svc.Send(context.Background(), testSession, ports.ChatUserMessage{
					Text: "first", ClientMessageID: "first", Origin: domain.MessageOriginHuman,
				})
				sent <- err
			}()
			<-entered
			w.implement(true)
			w.sweep()
			stopped := w.record().IsTerminated
			close(release)
			w.must(<-sent)
			if stopped {
				w.t.Fatal("stopped during the dispatch")
			}
			w.end(domain.TurnStateCompleted, nil)
			w.sweep()
			w.expect(true, 1)
		},
		"answering": func(w *planningWorld) {
			w.respond()
			w.implement(true)
			w.sweep()
			w.expect(false, 1)
			w.end(domain.TurnStateCompleted, nil)
			w.sweep()
			w.expect(true, 1)
		},
		"waiting on a card": func(w *planningWorld) {
			w.respond()
			w.h.conv.emit(ports.ChatEvent{
				Kind: ports.ChatEventApprovalRequested, ProviderTurnID: "provider-turn-1",
				ProviderItemID: "card", RequestID: "card", Summary: "Approve",
			})
			w.h.awaitSnapshot(w.t, func(s store.ConversationSnapshot) bool { return len(s.Activities) == 1 })
			w.activity(domain.ActivityWaitingInput)
			w.implement(true)
			w.sweep()
			w.expect(false, 1)
		},
		"waiting for sign-in": func(w *planningWorld) {
			w.respond()
			w.end(domain.TurnStateFailed, ports.ErrChatAuthRequired)
			w.implement(true)
			w.expect(true, 1)
		},
		"starting up": func(w *planningWorld) {
			_, err := w.h.st.SetSessionProvisionState(context.Background(), testSession, domain.SessionProvisionProvisioning, "", w.h.clock)
			w.must(err)
			w.implement(true)
			w.sweep()
			w.expect(false, 0)
		},
		"connection lost mid-answer": func(w *planningWorld) {
			w.respond()
			w.disconnect()
			w.implement(true)
			w.sweep()
			w.expect(false, 1)
		},
		"connection lost after the answer": func(w *planningWorld) {
			w.respond()
			w.end(domain.TurnStateCompleted, nil)
			w.disconnect()
			w.implement(true)
			w.expect(true, 1)
		},
		"recovery still inconclusive after a daemon restart": func(w *planningWorld) {
			w.respond()
			// A new daemon that has not reconnected yet: no controller, turn running.
			w.h.svc = chatsvc.New(chatsvc.Options{Store: w.h.st, Reader: fullSnapshotReader(w.h.st), Sessions: w.h.st})
			w.restart()
			w.activity(domain.ActivityExited)
			w.implement(true)
			w.sweep()
			w.expect(false, 1)
		},
		"closed by the person": func(w *planningWorld) {
			w.update(func(rec *domain.SessionRecord) { rec.IsTerminated = true })
			w.implement(true)
			w.implement(false)
			w.sweep()
			w.expect(true, 0)
		},
		"held queue, swept and unmarked": func(w *planningWorld) {
			w.held()
			w.sweep()
			w.sweep()
			// Waking, stopping and provisioning all drain: a held queue is no failure.
			w.must(w.h.svc.DrainQueued(context.Background(), testSession))
			w.expect(false, 1)
			w.implement(false)
			w.expect(false, 2)
		},
		"held queue, unmarked before any sweep": func(w *planningWorld) {
			w.held()
			w.implement(false)
			w.expect(false, 2)
		},
		"held queue, daemon restart": func(w *planningWorld) {
			w.held()
			w.sweep()
			w.restart()
			w.sweep()
			w.expect(false, 1)
			w.implement(false)
			w.expect(false, 2)
		},
		"held queue, delivery fails": func(w *planningWorld) {
			w.held()
			w.sweep()
			w.h.conv.sendErr = errors.New("offline")
			w.implement(false)
			w.h.conv.sendErr = nil
			w.sweep()
			w.sweep()
			w.expect(false, 1)
			if waiting, err := w.h.svc.HasQueued(context.Background(), testSession); err != nil || !waiting {
				w.t.Fatalf("the rest of the queue = %v, %v; want still paused", waiting, err)
			}
		},
		"queue paused by a failed turn": func(w *planningWorld) {
			w.queued()
			w.end(domain.TurnStateFailed, errors.New("outage"))
			w.implement(true)
			w.sweep()
			w.implement(false)
			w.sweep()
			w.expect(false, 1)
		},
		"queue paused by sign-in": func(w *planningWorld) {
			w.queued()
			w.end(domain.TurnStateFailed, ports.ErrChatAuthRequired)
			w.implement(true)
			w.sweep()
			w.implement(false)
			w.sweep()
			w.expect(false, 1)
		},
		"queue paused, daemon restart": func(w *planningWorld) {
			w.queued()
			w.end(domain.TurnStateFailed, errors.New("outage"))
			w.implement(true)
			w.restart()
			w.sweep()
			w.implement(false)
			w.sweep()
			w.expect(false, 1)
		},
	} {
		t.Run(name, func(t *testing.T) { run(newPlanningWorld(t)) })
	}
}

// hibernate puts the chat's agent to sleep and wires a service that wakes it,
// holding the wake until release is closed.
func hibernate(t *testing.T) (w *planningWorld, resumed *fakeConversation, release chan struct{}) {
	h, _ := settledHibernationHarness(t, domain.TurnStateCompleted)
	ctx := context.Background()
	w = newPlanningWorldOn(t, h)
	w.update(func(rec *domain.SessionRecord) { rec.Kind = domain.KindWorker })
	if slept, err := h.svc.HibernateChat(ctx, testSession); err != nil || !slept {
		t.Fatalf("hibernate = %v, %v", slept, err)
	}
	w.update(func(rec *domain.SessionRecord) { rec.Kind = domain.KindPlanner })
	resumed, release = newFakeConversation(), make(chan struct{})
	wake := chatsvc.New(chatsvc.Options{
		Store: h.st, Reader: fullSnapshotReader(h.st), Sessions: h.st,
		Drivers: fakeRegistry{driver: fakeDriver{conv: resumed}}, NewID: uuid.NewString, Now: h.now,
	})
	t.Cleanup(func() { _ = wake.Stop(context.Background(), testSession) })
	wake.SetWakeCallback(func(ctx context.Context, id domain.SessionID) error {
		<-release
		record, _, err := h.st.GetSession(ctx, id)
		if err != nil {
			return err
		}
		if applied, err := h.st.SetSessionHibernated(ctx, id, record.Revision, nil); err != nil || !applied {
			return errors.New("could not clear hibernation marker")
		}
		_, err = wake.Start(ctx, chatsvc.StartConfig{SessionID: testSession, ProjectID: testProject, Harness: domain.HarnessCodex, WorkspacePath: t.TempDir()})
		return err
	})
	h.svc = wake
	w.restart()
	return w, resumed, release
}

func TestImplementingAHibernatedChat(t *testing.T) {
	t.Run("asleep", func(t *testing.T) {
		w, resumed, _ := hibernate(t)
		w.implement(true)
		w.sweep()
		if !w.record().IsTerminated {
			t.Fatal("a sleeping chat with nothing queued was not closed")
		}
		w.implement(false)
		if w.record().IsTerminated || len(resumed.sentTexts()) != 0 {
			t.Fatalf("stopped = %v, sent %v", w.record().IsTerminated, resumed.sentTexts())
		}
	})
	t.Run("waking with a queued message", func(t *testing.T) {
		w, resumed, release := hibernate(t)
		ctx := context.Background()
		w.send("wake up")
		w.implement(true)
		w.sweep()
		close(release)
		// The drain after the wake is what records the hold.
		w.eventually("Planning to hold the queue", func() bool {
			state, err := w.h.st.PlanningChatState(ctx, testSession)
			w.must(err)
			return state.QueueHeld
		})
		if waiting, err := w.h.svc.HasQueued(ctx, testSession); err != nil || !waiting || len(resumed.sentTexts()) != 0 {
			t.Fatalf("queued = %v, %v; sent %v", waiting, err, resumed.sentTexts())
		}
		w.implement(false)
		if got := resumed.sentTexts(); len(got) != 1 {
			t.Fatalf("sent %v after unmarking", got)
		}
	})
}

// limit fails the first message at a usage limit, and returns its turn.
func (w *planningWorld) limit(message string) domain.ConversationTurn {
	w.t.Helper()
	w.h.conv.emit(ports.ChatEvent{
		Kind: ports.ChatEventTurnCompleted, ProviderTurnID: "provider-turn-1",
		TurnState: domain.TurnStateFailed, Err: errors.New(message),
	})
	w.settled()
	w.activity(domain.ActivityIdle)
	return w.firstTurn()
}

func (w *planningWorld) firstTurn() domain.ConversationTurn {
	w.t.Helper()
	conversation, err := w.h.st.ConversationForSession(context.Background(), testSession)
	w.must(err)
	snapshot, err := w.h.st.LoadConversationSnapshot(context.Background(), conversation.ID)
	w.must(err)
	return snapshot.Turns[0]
}

// autoResume schedules a retry of the limited turn, then lets its reset pass.
func (w *planningWorld) autoResume(turn domain.ConversationTurn) {
	w.t.Helper()
	w.must(w.h.svc.SetTurnAutoResume(context.Background(), testSession, turn.ID, true))
}

func (w *planningWorld) runRetries() {
	w.t.Helper()
	w.h.advance(time.Hour)
	for range 2 {
		w.must(w.h.svc.ResumeUsageLimitedTurns(context.Background()))
	}
}

// resume releases a paused queue the way a person does: by sending again.
func (w *planningWorld) resume() {
	w.t.Helper()
	w.send("third")
	w.eventually("the paused queue to be sent", func() bool { return len(w.h.conv.sentMessages()) == 2 })
	if got := w.h.conv.sentTexts()[1]; !strings.Contains(got, "second") {
		w.t.Fatalf("resumed with %q, want the queued message first", got)
	}
}

// cancelled checks the retry is gone and the failed turn still shows why.
func (w *planningWorld) cancelled() {
	w.t.Helper()
	turn := w.firstTurn()
	if turn.State != domain.TurnStateFailed || turn.ErrorMessage == "" || turn.UsageLimit == nil || turn.UsageLimit.AutoResume {
		w.t.Fatalf("turn = %+v, limit %+v; want failed, visible and with no retry", turn, turn.UsageLimit)
	}
}

func TestImplementingCancelsAScheduledUsageLimitRetry(t *testing.T) {
	t.Run("closed chat", func(t *testing.T) {
		w := newPlanningWorld(t)
		w.respond()
		w.autoResume(w.limit(timedUsageLimit))
		w.implement(true)
		w.expect(true, 1)
		w.cancelled()
		w.runRetries()
		w.implement(false)
		w.runRetries()
		w.expect(false, 1)
		w.cancelled()
	})
	t.Run("alive with a queued message", func(t *testing.T) {
		w := newPlanningWorld(t)
		w.respond()
		w.send("second")
		w.autoResume(w.limit(timedUsageLimit))
		w.implement(true)
		w.expect(false, 1)
		w.cancelled()
		w.sweep()
		w.runRetries()
		w.expect(false, 1)
		w.implement(false)
		w.runRetries()
		w.expect(false, 1)
		w.cancelled()
		w.resume()
	})
	t.Run("scheduled after implementing", func(t *testing.T) {
		w := newPlanningWorld(t)
		w.respond()
		w.send("second")
		w.implement(true)
		w.autoResume(w.limit(timedUsageLimit))
		w.runRetries()
		w.expect(false, 1)
		w.cancelled()
		w.implement(false)
		w.expect(false, 1)
		w.resume()
	})
}

func TestImplementingCancelsAnAccountHandoffRetry(t *testing.T) {
	world := func(t *testing.T) (*handoffHarness, *planningWorld) {
		hh := newHandoffHarness(t, domain.HarnessCodex)
		w := newPlanningWorldOn(t, hh.harness)
		w.respond()
		return hh, w
	}
	limited := func(hh *handoffHarness) string { return usageLimitMessage(domain.HarnessCodex, true, hh.now()) }
	ticks := func(t *testing.T, hh *handoffHarness) {
		for range 3 {
			hh.advance(time.Hour)
			hh.tick(t)
		}
	}
	t.Run("before the move, closed chat", func(t *testing.T) {
		hh, w := world(t)
		w.limit(limited(hh))
		w.implement(true)
		w.expect(true, 1)
		ticks(t, hh)
		w.implement(false)
		ticks(t, hh)
		w.expect(false, 1)
		if moves := hh.mover.moves(); len(moves) != 0 {
			t.Fatalf("moved a closed chat: %+v", moves)
		}
	})
	t.Run("after the move, closed chat", func(t *testing.T) {
		hh, w := world(t)
		turn := w.limit(limited(hh))
		hh.tick(t)
		hh.mover.finish(t, domain.SessionInterfaceTransitionCompleted)
		w.implement(true)
		ticks(t, hh)
		w.implement(false)
		ticks(t, hh)
		w.expect(false, 1)
		if _, retry := handoffNotes(t, hh.harness, turn.ID); retry != "skipped" {
			t.Fatalf("retry = %q", retry)
		}
	})
	t.Run("after the move, alive with a queued message", func(t *testing.T) {
		hh, w := world(t)
		w.send("second")
		turn := w.limit(limited(hh))
		hh.tick(t)
		hh.mover.finish(t, domain.SessionInterfaceTransitionCompleted)
		w.implement(true)
		ticks(t, hh)
		w.expect(false, 1)
		if _, retry := handoffNotes(t, hh.harness, turn.ID); retry != "skipped" {
			t.Fatalf("retry = %q", retry)
		}
		w.implement(false)
		ticks(t, hh)
		w.expect(false, 1)
		w.resume()
	})
	for name, target := range map[string]string{"closed while picking an account": handoffTarget, "closed while finding no account": ""} {
		t.Run(name, func(t *testing.T) {
			hh, w := world(t)
			w.send("second")
			w.limit(limited(hh))
			hh.accounts.target = target
			hh.accounts.onTarget = func() { w.implement(true) }
			hh.tick(t)
			if hh.accounts.calls != 1 {
				t.Fatalf("account lookups = %d, want 1", hh.accounts.calls)
			}
			if moves := hh.mover.moves(); len(moves) != 0 {
				t.Fatalf("moved a closed chat: %+v", moves)
			}
			w.cancelled()
			w.implement(false)
			w.runRetries()
			w.expect(false, 1)
		})
	}
}

// A queue paused by a failure nothing was going to retry stays paused, even with
// account handoff wired.
func TestImplementingKeepsAFailedQueuePausedWithHandoffWired(t *testing.T) {
	for _, tc := range []struct {
		name    string
		enabled bool
		message func(*handoffHarness) string
	}{
		{"outage", true, func(*handoffHarness) string { return "the provider is unavailable" }},
		{"signed out", true, func(*handoffHarness) string { return "not logged in" }},
		{"usage limit with handoff on", true, func(hh *handoffHarness) string {
			return usageLimitMessage(domain.HarnessCodex, true, hh.now())
		}},
		{"usage limit with handoff off", false, func(hh *handoffHarness) string {
			return usageLimitMessage(domain.HarnessCodex, true, hh.now())
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hh := newHandoffHarness(t, domain.HarnessCodex)
			hh.enabled.Store(tc.enabled)
			w := newPlanningWorldOn(t, hh.harness)
			w.respond()
			w.send("second")
			w.limit(tc.message(hh))
			w.implement(true)
			w.sweep()
			hh.enabled.Store(true)
			w.implement(false)
			hh.tick(t)
			w.expect(false, 1)
			if moves := hh.mover.moves(); len(moves) != 0 {
				t.Fatalf("moves = %+v", moves)
			}
			w.resume()
		})
	}
}

func TestImplementingEndsADrainHandoffThatWouldNeverDrain(t *testing.T) {
	w := newPlanningWorld(t)
	w.respond()
	w.send("second")
	controller, err := w.h.svc.Controller(testSession)
	w.must(err)
	w.must(controller.ArmHandoff(context.Background(), domain.SessionInterfaceTransitionDrain))
	w.implement(true)
	w.end(domain.TurnStateCompleted, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err = controller.BeginHandoff(ctx, domain.SessionInterfaceTransitionDrain)
	if err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("BeginHandoff = %v, want the hold reported", err)
	}
	w.expect(false, 1)
	// The fence is gone and the queue intact: unmarking sends it.
	w.implement(false)
	w.eventually("the held message to be sent", func() bool { return len(w.h.conv.sentMessages()) == 2 })
}

func TestAnAccountScanDoesNotReplaceACancellation(t *testing.T) {
	hh := newHandoffHarness(t, domain.HarnessCodex)
	w := newPlanningWorldOn(t, hh.harness)
	w.respond()
	w.send("second")
	w.limit(usageLimitMessage(domain.HarnessCodex, true, hh.now()))
	hh.accounts.onAccount = func() {
		w.implement(true)
		w.implement(false)
	}
	hh.tick(t)
	hh.tick(t)
	if moves := hh.mover.moves(); len(moves) != 0 || hh.accounts.calls != 0 {
		t.Fatalf("lookups = %d, moves = %+v; want a cancelled retry", hh.accounts.calls, moves)
	}
	w.expect(false, 1)
}

// armingStore runs a hook just before a retry is armed.
type armingStore struct {
	*sqlite.Store
	arming *func()
}

func (s armingStore) SetTurnAutoResume(ctx context.Context, conversationID, turnID string, resetsAt *time.Time, enabled bool, reason string) error {
	if hook := *s.arming; enabled && hook != nil {
		*s.arming = nil
		hook()
	}
	return s.Store.SetTurnAutoResume(ctx, conversationID, turnID, resetsAt, enabled, reason)
}

func TestClosingWhileAHandoffArmsItsFallbackLeavesNoRetry(t *testing.T) {
	var arming func()
	hh := handoffHarnessFor(t, newHarnessWithConversationAndStoreForHarness(t, nil, func(st *sqlite.Store) chatsvc.Store {
		return armingStore{Store: st, arming: &arming}
	}, domain.HarnessCodex), domain.HarnessCodex)
	w := newPlanningWorldOn(t, hh.harness)
	w.respond()
	w.send("second")
	w.limit(usageLimitMessage(domain.HarnessCodex, true, hh.now()))
	hh.accounts.target = ""
	closed := make(chan struct{})
	arming = func() {
		go func() {
			defer close(closed)
			w.implement(true)
		}()
		// The close either finishes here or has to wait for the arm.
		select {
		case <-closed:
		case <-time.After(time.Second):
		}
	}
	hh.tick(t)
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the chat never closed")
	}
	w.cancelled()
}

func TestClosingWhileAHandoffRetryWakesTheChatSendsNothing(t *testing.T) {
	hh := newHandoffHarness(t, domain.HarnessCodex)
	w := newPlanningWorldOn(t, hh.harness)
	w.respond()
	w.send("second")
	turn := w.limit(usageLimitMessage(domain.HarnessCodex, true, hh.now()))
	hh.tick(t)
	hh.mover.finish(t, domain.SessionInterfaceTransitionCompleted)
	hibernated := func(at *time.Time) error {
		record := w.record()
		_, err := w.h.st.SetSessionHibernated(context.Background(), testSession, record.Revision, at)
		return err
	}
	woken := 0
	w.h.svc.SetWakeCallback(func(context.Context, domain.SessionID) error {
		woken++
		w.implement(true)
		w.implement(false)
		return hibernated(nil)
	})
	asleep := hh.now()
	w.must(hibernated(&asleep))
	hh.tick(t)
	if woken != 1 {
		t.Fatalf("wakes = %d, want 1", woken)
	}
	w.expect(false, 1)
	if _, retry := handoffNotes(t, hh.harness, turn.ID); retry != "skipped" {
		t.Fatalf("retry = %q", retry)
	}
}
