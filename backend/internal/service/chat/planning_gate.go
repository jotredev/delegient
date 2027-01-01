package chat

import (
	"context"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Gate refuses messages to a planning chat whose plans are all implemented.
type Gate interface {
	RequireOpenChat(ctx context.Context, id domain.SessionID) error
}

// SetChatGate late-binds Planning's gate. Call it before serving.
func (s *Service) SetChatGate(gate Gate) { s.chatGate = gate }

func (s *Service) requireOpenChat(ctx context.Context, id domain.SessionID) error {
	if s.chatGate == nil {
		return nil
	}
	return s.chatGate.RequireOpenChat(ctx, id)
}

// requireOpenChat guards the dispatches a controller makes on its own, which
// never pass through the service: queued work and retries.
func (c *Controller) requireOpenChat(ctx context.Context) error {
	if c.openChat == nil {
		return nil
	}
	return c.openChat(ctx, c.sessionID)
}
