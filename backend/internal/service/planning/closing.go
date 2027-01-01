package planning

import (
	"context"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
)

// An implemented plan no longer changes, and a chat whose plans are all
// implemented is closed. Both are derived when read; only the fact that Planning
// closed a chat is stored, so that unmarking a plan reopens it.

func (s *Service) requireUnimplemented(ctx context.Context, ideaID string) error {
	idea, err := s.Idea(ctx, ideaID)
	if err != nil {
		return err
	}
	if idea.Status == string(domain.PlanningIdeaDone) {
		return apierr.Conflict("PLANNING_IDEA_IMPLEMENTED", "This plan is implemented: it can only be renamed or deleted", nil)
	}
	return nil
}

// implementedChats are the chats that have plans, all of them implemented.
func implementedChats(ideas []IdeaView) map[domain.SessionID]bool {
	out := map[domain.SessionID]bool{}
	for _, idea := range ideas {
		if idea.ChatSessionID == nil {
			continue
		}
		chat := domain.SessionID(*idea.ChatSessionID)
		all, seen := out[chat]
		out[chat] = (all || !seen) && idea.Status == string(domain.PlanningIdeaDone)
	}
	return out
}

func (s *Service) chatImplemented(ctx context.Context, id domain.SessionID) (bool, error) {
	rec, ok, err := s.store.GetSession(ctx, id)
	if err != nil || !ok || rec.Kind != domain.KindPlanner {
		return false, err
	}
	ideas, err := s.ideaViews(ctx, rec.ProjectID)
	if err != nil {
		return false, err
	}
	return implementedChats(ideas)[id], nil
}

// RequireOpenChat refuses a message to, or the reopening of, a chat whose plans
// are all implemented. Every other session passes.
func (s *Service) RequireOpenChat(ctx context.Context, id domain.SessionID) error {
	implemented, err := s.chatImplemented(ctx, id)
	if err != nil || !implemented {
		return err
	}
	return apierr.Conflict("PLANNING_CHAT_IMPLEMENTED", "Every plan of this chat is implemented; unmark one to continue it", nil)
}

// SettleChat closes a chat whose plans are all implemented, once its agent stops
// answering, and reopens one Planning closed when that is no longer so.
func (s *Service) SettleChat(ctx context.Context, id domain.SessionID) error {
	s.settleMu.Lock()
	defer s.settleMu.Unlock()
	rec, ok, err := s.store.GetSession(ctx, id)
	if err != nil || !ok || rec.Kind != domain.KindPlanner {
		return err
	}
	implemented, err := s.chatImplemented(ctx, id)
	if err != nil {
		return err
	}
	if implemented {
		if rec.IsTerminated || answering(rec) {
			return nil
		}
		// Recorded first: a daemon stopping here still knows it closed the chat.
		if err := s.store.SetPlanningChatClosedImplemented(ctx, id, rec.ProjectID, true, s.now()); err != nil {
			return err
		}
		_, err = s.sessions.Kill(ctx, id)
		return err
	}
	state, err := s.store.PlanningChatState(ctx, id)
	if err != nil || !state.ClosedImplemented {
		return err
	}
	if err := s.store.SetPlanningChatClosedImplemented(ctx, id, rec.ProjectID, false, s.now()); err != nil {
		return err
	}
	if !rec.IsTerminated {
		return nil
	}
	_, err = s.sessions.Restore(ctx, id)
	return err
}

// answering reports whether the agent is in the middle of a response, including
// one that waits on a card.
func answering(rec domain.SessionRecord) bool {
	switch rec.Activity.State {
	case domain.ActivityActive, domain.ActivityWaitingInput, domain.ActivityBlocked:
		return true
	default:
		return rec.ProvisionState.IsProvisioning()
	}
}

// SettleChats settles every planning chat of a project.
func (s *Service) SettleChats(ctx context.Context, projectID domain.ProjectID) {
	sessions, err := s.store.ListSessions(ctx, projectID)
	if err != nil {
		s.log.Warn("planning: settle chats", "project", projectID, "error", err)
		return
	}
	for _, rec := range sessions {
		if rec.Kind == domain.KindPlanner {
			s.settleAfterWrite(ctx, rec.ID)
		}
	}
}

// settleAfterWrite settles a chat after something that may have implemented or
// unmarked its plans. The write is done either way; the sweep tries again.
func (s *Service) settleAfterWrite(ctx context.Context, chat domain.SessionID) {
	if chat == "" {
		return
	}
	if err := s.SettleChat(context.WithoutCancel(ctx), chat); err != nil {
		s.log.Warn("planning: settle chat", "sessionID", chat, "error", err)
	}
}

// ChatRenamed records that the person named a chat, even when what they wrote is
// the name it already had.
func (s *Service) ChatRenamed(ctx context.Context, id domain.SessionID) error {
	rec, ok, err := s.store.GetSession(ctx, id)
	if err != nil || !ok || rec.Kind != domain.KindPlanner {
		return err
	}
	return s.store.SetPlanningChatNameFixed(ctx, id, rec.ProjectID, s.now())
}

// nameChat gives a chat its short name with the first plan saved in it, unless
// the person wrote the one it has.
func (s *Service) nameChat(ctx context.Context, id domain.SessionID, name string) error {
	rec, ok, err := s.store.GetSession(ctx, id)
	if err != nil || !ok {
		return err
	}
	state, err := s.store.PlanningChatState(ctx, id)
	if err != nil || state.NameFixed {
		return err
	}
	// A name other than the first message's was written by hand before renames
	// were recorded.
	if rec.Metadata.Prompt != "" && rec.DisplayName != chatTitle(strings.TrimSpace(rec.Metadata.Prompt)) {
		return nil
	}
	renamed, err := s.store.RenameSessionIfDisplayName(ctx, id, rec.DisplayName, name, s.now())
	if err != nil || !renamed {
		return err
	}
	return s.store.SetPlanningChatNameFixed(ctx, id, rec.ProjectID, s.now())
}
