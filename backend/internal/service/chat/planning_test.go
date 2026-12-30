package chat_test

import (
	"context"
	"log/slog"
	"slices"
	"testing"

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
