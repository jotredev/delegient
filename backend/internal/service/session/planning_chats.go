package session

import (
	"context"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// planningChats is what Planning knows about its chats' names and closing.
type planningChats interface {
	RequireOpenChat(ctx context.Context, id domain.SessionID) error
	ChatRenamed(ctx context.Context, id domain.SessionID) error
}

// SetPlanningChats supplies Planning's view of its chats. Call it before
// serving.
func (s *Service) SetPlanningChats(chats planningChats) { s.planningChats = chats }

// requireOpenChat refuses to reopen, or send to, a planning chat whose plans are
// all implemented.
func (s *Service) requireOpenChat(ctx context.Context, id domain.SessionID) error {
	if s.planningChats == nil {
		return nil
	}
	return s.planningChats.RequireOpenChat(ctx, id)
}
