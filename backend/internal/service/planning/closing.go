package planning

import (
	"context"
	"slices"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
)

// An implemented plan no longer changes, and a chat whose plans are all
// implemented is closed. Both are derived when read; only the fact that Planning
// closed a chat is stored, so that unmarking a plan reopens it.

func (s *Service) requireUnimplemented(ctx context.Context, ideaID string) error {
	done, err := s.implemented(ctx, ideaID)
	if err != nil {
		return err
	}
	if done {
		return apierr.Conflict("PLANNING_IDEA_IMPLEMENTED", "This plan is implemented: it can only be renamed or deleted", nil)
	}
	return nil
}

// implemented reports whether the plan is done: its work was integrated, its
// issue closed or a person marked it so.
func (s *Service) implemented(ctx context.Context, ideaID string) (bool, error) {
	idea, err := s.Idea(ctx, ideaID)
	return err == nil && idea.Status == string(domain.PlanningIdeaDone), err
}

// QueuedPlanImplemented tells the worker queue, before it starts a waiting
// launch, whether its plan was implemented meanwhile. A launch whose plan was
// deleted has none to check. It runs inside a dispatch, which a launch holding
// launchMu may be waiting on, so it takes no lock.
func (s *Service) QueuedPlanImplemented(ctx context.Context, project domain.ProjectID, clientRequestID string) (bool, error) {
	launches, err := s.store.ListPlanningProjectLaunches(ctx, project)
	if err != nil {
		return false, err
	}
	for _, launch := range launches {
		if domain.PlanningClientRequestID(project, launch.RequestID) == clientRequestID {
			return s.implemented(ctx, launch.IdeaID)
		}
	}
	return false, nil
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
	return apierr.Conflict(domain.PlanningChatImplementedCode, "Every plan of this chat is implemented; unmark one to continue it", nil)
}

// AdmitQueue decides whether a chat's queued messages may be sent now, and
// records when Planning is what holds them: only that queue is resumed. Holding
// one is not an error.
func (s *Service) AdmitQueue(ctx context.Context, id domain.SessionID) (bool, error) {
	rec, ok, err := s.store.GetSession(ctx, id)
	if err != nil || !ok || rec.Kind != domain.KindPlanner {
		return err == nil, err
	}
	implemented, err := s.chatImplemented(ctx, id)
	if err != nil {
		return false, err
	}
	held := false
	if implemented {
		if held, err = s.hasQueued(ctx, id); err != nil {
			return false, err
		}
	}
	if err := s.store.SetPlanningChatQueueHeld(ctx, id, rec.ProjectID, held, s.now()); err != nil {
		return false, err
	}
	return !implemented, nil
}

// Chats is what the chat service knows about a planning conversation.
type Chats interface {
	// HasLiveWork reports a running turn or a card still waiting on the person.
	HasLiveWork(ctx context.Context, id domain.SessionID) (bool, error)
	HasQueued(ctx context.Context, id domain.SessionID) (bool, error)
	DrainQueued(ctx context.Context, id domain.SessionID) error
	CancelScheduledRetries(ctx context.Context, id domain.SessionID) error
}

// SetChats late-binds the chat service. Call it before serving.
func (s *Service) SetChats(chats Chats) { s.chats = chats }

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
		return s.closeChat(ctx, rec)
	}
	return s.reopenChat(ctx, rec)
}

func (s *Service) closeChat(ctx context.Context, rec domain.SessionRecord) error {
	if rec.IsTerminated {
		return nil
	}
	// Even a chat that stays up must not start work again on its own.
	if s.chats != nil {
		if err := s.chats.CancelScheduledRetries(ctx, rec.ID); err != nil {
			return err
		}
	}
	if busy, err := s.answering(ctx, rec); err != nil || busy {
		return err
	}
	// Recorded first: a daemon stopping here still knows it closed the chat.
	if err := s.store.SetPlanningChatClosedImplemented(ctx, rec.ID, rec.ProjectID, true, s.now()); err != nil {
		return err
	}
	// Stopping the agent fails its queued messages, so it stays up while one waits.
	if queued, err := s.hasQueued(ctx, rec.ID); err != nil || queued {
		return err
	}
	_, err := s.sessions.Kill(ctx, rec.ID)
	return err
}

// reopenChat keeps the mark until the chat is open again, so a failure is
// retried by the next sweep. It sends only a queue Planning held, and the chat
// service admits it before sending, so a failed delivery is not followed by the
// next message.
func (s *Service) reopenChat(ctx context.Context, rec domain.SessionRecord) error {
	state, err := s.store.PlanningChatState(ctx, rec.ID)
	if err != nil || (!state.ClosedImplemented && !state.QueueHeld) {
		return err
	}
	switch {
	case rec.IsTerminated:
		// A chat the person closed is never brought back.
		if !state.ClosedImplemented {
			return nil
		}
		if _, err := s.sessions.Restore(ctx, rec.ID); err != nil {
			return err
		}
		// Stopping it left nothing queued to hold.
		if err := s.store.SetPlanningChatQueueHeld(ctx, rec.ID, rec.ProjectID, false, s.now()); err != nil {
			return err
		}
	case state.QueueHeld && s.chats != nil:
		if err := s.chats.DrainQueued(ctx, rec.ID); err != nil {
			return err
		}
	}
	return s.store.SetPlanningChatClosedImplemented(ctx, rec.ID, rec.ProjectID, false, s.now())
}

func (s *Service) hasQueued(ctx context.Context, id domain.SessionID) (bool, error) {
	if s.chats == nil {
		return false, nil
	}
	return s.chats.HasQueued(ctx, id)
}

// answering reports whether the agent is in the middle of a response. A session
// reading idle or waiting is asked too: a message on its way to the agent has not
// moved it yet, and a turn that ended asking to sign in leaves it waiting.
func (s *Service) answering(ctx context.Context, rec domain.SessionRecord) (bool, error) {
	if rec.Activity.State == domain.ActivityActive || rec.ProvisionState.IsProvisioning() {
		return true, nil
	}
	if s.chats == nil {
		return rec.Activity.State == domain.ActivityWaitingInput || rec.Activity.State == domain.ActivityBlocked, nil
	}
	return s.chats.HasLiveWork(ctx, rec.ID)
}

// SettleChats settles every planning chat of a project. It reads the project
// once and looks again only at the chats about to change.
func (s *Service) SettleChats(ctx context.Context, projectID domain.ProjectID) {
	warn := func(err error) { s.log.Warn("planning: settle chats", "project", projectID, "error", err) }
	sessions, err := s.store.ListSessions(ctx, projectID)
	if err != nil {
		warn(err)
		return
	}
	sessions = slices.DeleteFunc(sessions, func(rec domain.SessionRecord) bool { return rec.Kind != domain.KindPlanner })
	if len(sessions) == 0 {
		return
	}
	ideas, err := s.ideaViews(ctx, projectID)
	if err != nil {
		warn(err)
		return
	}
	implemented := implementedChats(ideas)
	for _, rec := range sessions {
		if implemented[rec.ID] && rec.IsTerminated {
			continue
		}
		if !implemented[rec.ID] {
			state, err := s.store.PlanningChatState(ctx, rec.ID)
			if err != nil {
				warn(err)
				continue
			}
			if !state.ClosedImplemented && !state.QueueHeld {
				continue
			}
		}
		s.settleAfterWrite(ctx, rec.ID)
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
