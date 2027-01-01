package chat

import (
	"context"
	"errors"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Gate refuses messages to a planning chat whose plans are all implemented.
type Gate interface {
	RequireOpenChat(ctx context.Context, id domain.SessionID) error
	// AdmitQueue is asked before queued messages are sent; false leaves them
	// pending, which is not a delivery failure.
	AdmitQueue(ctx context.Context, id domain.SessionID) (bool, error)
}

// SetChatGate late-binds Planning's gate. Call it before serving.
func (s *Service) SetChatGate(gate Gate) { s.chatGate = gate }

func (s *Service) requireOpenChat(ctx context.Context, id domain.SessionID) error {
	if s.chatGate == nil {
		return nil
	}
	return s.chatGate.RequireOpenChat(ctx, id)
}

func (s *Service) admitQueue(ctx context.Context, id domain.SessionID) (bool, error) {
	if s.chatGate == nil {
		return true, nil
	}
	return s.chatGate.AdmitQueue(ctx, id)
}

// HasQueued reports a message still waiting to be sent.
func (s *Service) HasQueued(ctx context.Context, id domain.SessionID) (bool, error) {
	conversation, err := s.store.ConversationForSession(ctx, id)
	if errors.Is(err, domain.ErrNoConversation) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = s.store.NextQueuedTurn(ctx, conversation.ID)
	if errors.Is(err, domain.ErrNoQueuedTurn) {
		return false, nil
	}
	return err == nil, err
}

// HasLiveWork reports a turn running or on its way to the provider, or a card still waiting on the person.
func (s *Service) HasLiveWork(ctx context.Context, id domain.SessionID) (bool, error) {
	conversation, err := s.store.ConversationForSession(ctx, id)
	if errors.Is(err, domain.ErrNoConversation) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if controller, err := s.Controller(id); err == nil {
		if controller.dispatchingOrBusy() {
			return true, nil
		}
	} else {
		// A lost connection drops the controller but not the provider's work: the
		// turn stays running until a reconnect settles it, as hibernation reads it.
		running, err := s.store.ListVisibleRunningTurnProviderIDs(ctx, conversation.ID)
		if err != nil || len(running) > 0 {
			return len(running) > 0, err
		}
	}
	return s.store.HasPendingConversationInteractions(ctx, conversation.ID)
}

func (c *Controller) admitQueuedTurns(ctx context.Context) (bool, error) {
	if c.admitQueue == nil {
		return true, nil
	}
	return c.admitQueue(ctx, c.sessionID)
}

// requireOpenChat guards the dispatches a controller makes on its own, which
// never pass through the service: queued work and retries.
func (c *Controller) requireOpenChat(ctx context.Context) error {
	if c.openChat == nil {
		return nil
	}
	return c.openChat(ctx, c.sessionID)
}

// dispatch holds sendMu until it has the turn's ID, so a held lock counts as
// work. It never waits: a caller retries later.
func (c *Controller) dispatchingOrBusy() bool {
	if !c.sendMu.TryLock() {
		return true
	}
	defer c.sendMu.Unlock()
	return c.busy()
}
