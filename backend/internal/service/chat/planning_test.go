package chat_test

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	chatsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/chat"
)

// Whatever the caller asked for, a planning chat's provider starts read-only.
func TestPlanningChatStartsReadOnly(t *testing.T) {
	st := openStore(t)
	var started ports.ChatStartConfig
	svc := chatsvc.New(chatsvc.Options{
		Store: st, Sessions: st,
		Drivers: fakeRegistry{driver: fakeDriver{conv: newFakeConversation(), startCfg: &started}},
		Log:     slog.New(slog.DiscardHandler),
		NewID:   func() string { return "planning-conversation" },
	})
	t.Cleanup(func() { svc.StopAll(context.Background()) })
	if _, err := svc.Start(context.Background(), chatsvc.StartConfig{
		SessionID: testSession, ProjectID: testProject, Kind: domain.KindPlanner,
		Harness: domain.HarnessCodex, WorkspacePath: t.TempDir(),
	}); err != nil {
		t.Fatal(err)
	}
	if !started.ReadOnly {
		t.Fatal("a planning chat was not launched read-only")
	}
}

// A resumed, restored or woken agent is announced, so what was waiting for it
// can be sent.
func TestAStartedControllerIsAnnounced(t *testing.T) {
	st := openStore(t)
	svc := chatsvc.New(chatsvc.Options{
		Store: st, Sessions: st,
		Drivers: fakeRegistry{driver: fakeDriver{conv: newFakeConversation()}},
		Log:     slog.New(slog.DiscardHandler),
		NewID:   func() string { return "announced-conversation" },
	})
	t.Cleanup(func() { svc.StopAll(context.Background()) })
	var announced []domain.SessionID
	svc.SetControllerStartedObserver(func(id domain.SessionID) {
		if !svc.HasLiveChatController(id) {
			t.Error("announced before the controller could take a message")
		}
		announced = append(announced, id)
	})
	if _, err := svc.Start(context.Background(), chatsvc.StartConfig{
		SessionID: testSession, ProjectID: testProject, Kind: domain.KindPlanner,
		Harness: domain.HarnessCodex, WorkspacePath: t.TempDir(),
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(announced, []domain.SessionID{testSession}) {
		t.Fatalf("announced %v", announced)
	}
}

// The person's answer to a planning question is their message, whether the chat
// takes it at once or keeps it for a sleeping agent. Nothing else AO relays is,
// even when the person wrote it.
func TestPlanningAnswerReadsAsThePersonsMessage(t *testing.T) {
	for _, asleep := range []bool{false, true} {
		t.Run(fmt.Sprintf("asleep=%v", asleep), func(t *testing.T) {
			h := newHarness(t)
			ctx := context.Background()
			if asleep {
				if err := h.svc.Stop(ctx, testSession); err != nil {
					t.Fatal(err)
				}
				record, _, err := h.st.GetSession(ctx, testSession)
				if err != nil {
					t.Fatal(err)
				}
				now := time.Now()
				if ok, err := h.st.SetSessionHibernated(ctx, testSession, record.Revision, &now); err != nil || !ok {
					t.Fatalf("hibernate: %v, %v", ok, err)
				}
			}
			relay := func(text, id string, byUser bool) {
				t.Helper()
				if _, err := h.svc.RelaySessionChatTurn(ctx, testSession, text, id,
					ports.MessageDeliveryOptions{AuthoredByUser: byUser}); err != nil {
					t.Fatal(err)
				}
			}
			answer := ports.PlanningAnswerMessagePrefix + "q1"
			relay("Phones", answer, true)
			relay("Phones", answer, true)
			relay("from delegient send", "cli-1", true)
			relay("not the person", ports.PlanningAnswerMessagePrefix+"q2", false)

			snapshot, err := h.st.LoadConversationSnapshot(ctx, h.ctrl.ConversationID())
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]domain.MessageOrigin{}
			for _, message := range snapshot.Messages {
				if _, twice := got[message.Text]; twice {
					t.Fatalf("%q was stored twice", message.Text)
				}
				got[message.Text] = message.Origin
			}
			want := map[string]domain.MessageOrigin{
				"Phones":              domain.MessageOriginHuman,
				"from delegient send": domain.MessageOriginAutomation,
				"not the person":      domain.MessageOriginAutomation,
			}
			if !maps.Equal(got, want) {
				t.Fatalf("origins = %v, want %v", got, want)
			}
		})
	}
}
