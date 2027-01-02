package session

import (
	"context"
	"errors"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// planningChats is what Planning knows about its chats' names and closing, and
// about the sessions its plans were launched into.
type planningChats interface {
	RequireOpenChat(ctx context.Context, id domain.SessionID) error
	ChatRenamed(ctx context.Context, id domain.SessionID) error
	HoldLaunch(ctx context.Context, id domain.SessionID) (func(), error)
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

// AgentRunning reports whether an agent runs on the session now. An error means
// that it could not be told.
func (s *Service) AgentRunning(ctx context.Context, id domain.SessionID) (bool, error) {
	probe, ok := s.manager.(interface {
		AgentRunning(context.Context, domain.SessionID) (bool, error)
	})
	if !ok {
		return false, errors.New("this build cannot tell whether an agent is running")
	}
	return probe.AgentRunning(ctx, id)
}

// holdLaunch refuses to bring back a plan's session that was replaced, and keeps
// the plan from being launched until the returned func is called.
func (s *Service) holdLaunch(ctx context.Context, id domain.SessionID) (func(), error) {
	if s.planningChats == nil {
		return func() {}, nil
	}
	return s.planningChats.HoldLaunch(ctx, id)
}

// ResumeHoldingLaunch runs a resume that does not go through ResumeAgent, under
// the same refusal for a plan's replaced session.
func (s *Service) ResumeHoldingLaunch(ctx context.Context, id domain.SessionID, resume func(context.Context) error) error {
	release, err := s.holdLaunch(ctx, id)
	if err != nil {
		return err
	}
	defer release()
	return resume(ctx)
}
