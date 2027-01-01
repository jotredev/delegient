package chat_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	chatsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/chat"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/store"
)

var errClosedByPlanning error = apierr.Conflict(domain.PlanningChatImplementedCode, "implemented", nil)

type closedChats struct{}

func (closedChats) RequireOpenChat(context.Context, domain.SessionID) error {
	return errClosedByPlanning
}

// A planning chat whose plans are implemented takes no message by any route.
func TestAClosedPlanningChatRefusesEveryMessage(t *testing.T) {
	h := newHarness(t)
	h.svc.SetChatGate(closedChats{})
	ctx := context.Background()
	msg := ports.ChatUserMessage{Text: "una más", ClientMessageID: "m1"}
	for name, send := range map[string]func() error{
		"send":  func() error { _, err := h.svc.Send(ctx, testSession, msg); return err },
		"steer": func() error { _, err := h.svc.Steer(ctx, testSession, msg); return err },
		"steer or send": func() error {
			_, err := h.svc.SteerOrSend(ctx, testSession, msg, false)
			return err
		},
		"relay": func() error { _, err := h.svc.RelayChatTurn(ctx, testSession, msg.Text); return err },
		"retry": func() error { _, err := h.svc.RetryTurn(ctx, testSession, "turn"); return err },
		"queue": func() error { _, err := h.svc.QueueUserMessage(ctx, testSession, msg); return err },
		"edit":  func() error { _, err := h.svc.EditMessage(ctx, testSession, "turn", msg); return err },
		"edit queued": func() error {
			return h.svc.EditQueuedTurn(ctx, testSession, "turn", chatsvc.QueuedMessageEdit{Text: "x"})
		},
		"switch and send": func() error {
			_, _, err := h.svc.SwitchProviderAndSend(ctx, testSession,
				domain.ProviderSwitchRequest{TargetHarness: domain.HarnessClaudeCode}, msg)
			return err
		},
	} {
		if err := send(); !errors.Is(err, errClosedByPlanning) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

// laterClosedChats closes once the last plan is marked, mid-response.
type laterClosedChats struct{ closed atomic.Bool }

func (c *laterClosedChats) RequireOpenChat(context.Context, domain.SessionID) error {
	if c.closed.Load() {
		return errClosedByPlanning
	}
	return nil
}

func TestAQueuedMessageStaysPendingOnceTheChatIsImplemented(t *testing.T) {
	h := newHarness(t)
	gate := &laterClosedChats{}
	h.svc.SetChatGate(gate)
	ctx := context.Background()
	send := func(id string) domain.ConversationTurn {
		turn, err := h.svc.Send(ctx, testSession, ports.ChatUserMessage{
			Text: id, ClientMessageID: id, Origin: domain.MessageOriginHuman,
		})
		if err != nil {
			t.Fatal(err)
		}
		return turn
	}
	send("active")
	h.conv.emit(ports.ChatEvent{Kind: ports.ChatEventTurnStarted, ProviderTurnID: "provider-turn-1"})
	queued := send("follow-up")
	gate.closed.Store(true)

	if _, err := h.svc.PromoteQueuedTurn(ctx, testSession, queued.ID); !errors.Is(err, errClosedByPlanning) {
		t.Errorf("promote: err = %v", err)
	}

	h.conv.emit(ports.ChatEvent{Kind: ports.ChatEventTurnCompleted,
		ProviderTurnID: "provider-turn-1", TurnState: domain.TurnStateCompleted})
	h.awaitSnapshot(t, func(s store.ConversationSnapshot) bool {
		return len(s.Turns) > 0 && s.Turns[0].State == domain.TurnStateCompleted
	})
	// The controller's own retry takes the dispatch lock, so it also waits for
	// the completion's drain to finish.
	controller, err := h.svc.Controller(testSession)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := controller.RetryTurn(ctx, queued.ID); !errors.Is(err, errClosedByPlanning) {
		t.Errorf("retry: err = %v", err)
	}
	if sent := h.conv.sentTexts(); len(sent) != 1 {
		t.Fatalf("provider got %v after the chat was implemented", sent)
	}
	turn, err := h.st.TurnByID(ctx, queued.ID)
	if err != nil || turn.State != domain.TurnStateQueued {
		t.Fatalf("follow-up = %+v, %v; want still queued", turn, err)
	}
	// Reopened, Planning sends what waited.
	if waiting, err := h.svc.HasQueued(ctx, testSession); err != nil || !waiting {
		t.Fatalf("HasQueued = %v, %v", waiting, err)
	}
	if live, err := h.svc.HasLiveWork(ctx, testSession); err != nil || live {
		t.Fatalf("HasLiveWork = %v, %v after the turn ended", live, err)
	}
	gate.closed.Store(false)
	if err := h.svc.DrainQueued(ctx, testSession); err != nil {
		t.Fatal(err)
	}
	if sent := h.conv.sentTexts(); len(sent) != 2 {
		t.Fatalf("provider got %v after reopening", sent)
	}
	if live, err := h.svc.HasLiveWork(ctx, testSession); err != nil || !live {
		t.Fatalf("HasLiveWork = %v, %v with a turn running", live, err)
	}
}

// The provider has the message before the controller records its turn ID.
func TestATurnBeingDispatchedIsLiveWork(t *testing.T) {
	h := newHarness(t)
	entered, release := make(chan struct{}), make(chan struct{})
	h.conv.onSend = func(string) { close(entered); <-release }
	ctx := context.Background()
	sent := make(chan error, 1)
	go func() {
		_, err := h.svc.Send(ctx, testSession, ports.ChatUserMessage{
			Text: "go", ClientMessageID: "go", Origin: domain.MessageOriginHuman,
		})
		sent <- err
	}()
	<-entered
	live, err := h.svc.HasLiveWork(ctx, testSession)
	close(release)
	if err != nil || !live {
		t.Errorf("HasLiveWork = %v, %v during dispatch", live, err)
	}
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
}

func (closedChats) AdmitQueue(context.Context, domain.SessionID) (bool, error) { return false, nil }

func (c *laterClosedChats) AdmitQueue(context.Context, domain.SessionID) (bool, error) {
	return !c.closed.Load(), nil
}

// A refused resume is not a failure: the consent stays for when the chat reopens.
func TestAUsageLimitResumeWaitsForAnImplementedChat(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	source := failUsageLimitedTurn(t, h, timedUsageLimit)
	if err := h.svc.SetTurnAutoResume(ctx, testSession, source.ID, true); err != nil {
		t.Fatal(err)
	}
	gate := &laterClosedChats{}
	gate.closed.Store(true)
	h.svc.SetChatGate(gate)
	h.advance(time.Minute)
	if err := h.svc.ResumeUsageLimitedTurns(ctx); err != nil {
		t.Fatalf("refusal reported as a failure: %v", err)
	}
	after, err := h.st.TurnByID(ctx, source.ID)
	if err != nil || after.UsageLimit == nil || !after.UsageLimit.AutoResume || after.UsageLimit.ResumeError != "" {
		t.Fatalf("source = %+v, %v; want consent kept", after.UsageLimit, err)
	}
	gate.closed.Store(false)
	h.advance(time.Hour)
	if err := h.svc.ResumeUsageLimitedTurns(ctx); err != nil {
		t.Fatal(err)
	}
	if got := len(h.conv.sentMessages()); got != 2 {
		t.Fatalf("provider received %d messages after reopening", got)
	}
}

func TestAnAccountHandoffRetryWaitsForAnImplementedChat(t *testing.T) {
	hh := newHandoffHarness(t, domain.HarnessCodex)
	source := failUsageLimitedTurn(t, hh.harness, usageLimitMessage(domain.HarnessCodex, true, hh.now()))
	gate := &laterClosedChats{}
	hh.svc.SetChatGate(gate)
	hh.tick(t)
	hh.mover.finish(t, domain.SessionInterfaceTransitionCompleted)
	gate.closed.Store(true)
	for range 10 {
		hh.tick(t)
		hh.advance(time.Minute)
	}
	if _, retry := handoffNotes(t, hh.harness, source.ID); retry == "skipped" || len(hh.conv.sentMessages()) != 1 {
		t.Fatalf("retry = %q, sent %d", retry, len(hh.conv.sentMessages()))
	}
	gate.closed.Store(false)
	hh.tick(t)
	if got := len(hh.conv.sentMessages()); got != 2 {
		t.Fatalf("provider received %d messages after reopening", got)
	}
}
