package chat_test

import (
	"context"
	"errors"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	chatsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/chat"
)

var errClosedByPlanning = errors.New("implemented")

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
