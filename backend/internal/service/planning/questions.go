package planning

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	chatsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/chat"
)

const (
	maxQuestionRunes = 2000
	maxAnswerRunes   = 4000
	maxOptions       = 10
	maxOptionRunes   = 300
)

// AddQuestion records something still to decide about an idea.
func (s *Service) AddQuestion(ctx context.Context, ideaID, text string, options []string, actor Actor) (IdeaDetailView, error) {
	idea, err := s.idea(ctx, ideaID)
	if err != nil {
		return IdeaDetailView{}, err
	}
	_, caller, err := s.author(ctx, actor)
	if err != nil {
		return IdeaDetailView{}, err
	}
	if err := checkScope(caller, idea.ProjectID); err != nil {
		return IdeaDetailView{}, err
	}
	if err := s.requireUnimplemented(ctx, ideaID); err != nil {
		return IdeaDetailView{}, err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return IdeaDetailView{}, apierr.Invalid("PLANNING_QUESTION_REQUIRED", "A question needs text", nil)
	}
	if err := validText("question", text, maxQuestionRunes); err != nil {
		return IdeaDetailView{}, err
	}
	if len(options) > maxOptions {
		return IdeaDetailView{}, apierr.Invalid("PLANNING_TOO_LONG", fmt.Sprintf("A question takes at most %d options", maxOptions), nil)
	}
	clean := make([]string, 0, len(options))
	for _, option := range options {
		if option = strings.TrimSpace(option); option == "" {
			continue
		}
		if err := validText("option", option, maxOptionRunes); err != nil {
			return IdeaDetailView{}, err
		}
		clean = append(clean, option)
	}
	if err := s.store.AddPlanningQuestion(ctx, domain.PlanningQuestion{
		ID: uuid.NewString(), IdeaID: ideaID, Text: text, Options: clean, AskedAt: s.now(),
	}); err != nil {
		return IdeaDetailView{}, apiError(err)
	}
	s.writeFile(ctx, ideaID)
	return s.Idea(ctx, ideaID)
}

// AnswerQuestion records the first answer to a question and sends it to the
// idea's chat, reopening the chat if it was closed. Answering again changes
// nothing and sends nothing new.
func (s *Service) AnswerQuestion(ctx context.Context, ideaID, questionID, answer string, actor Actor) (IdeaDetailView, error) {
	idea, err := s.idea(ctx, ideaID)
	if err != nil {
		return IdeaDetailView{}, err
	}
	_, caller, err := s.author(ctx, actor)
	if err != nil {
		return IdeaDetailView{}, err
	}
	if err := checkScope(caller, idea.ProjectID); err != nil {
		return IdeaDetailView{}, err
	}
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return IdeaDetailView{}, apierr.Invalid("PLANNING_ANSWER_REQUIRED", "An answer needs text", nil)
	}
	if err := validText("answer", answer, maxAnswerRunes); err != nil {
		return IdeaDetailView{}, err
	}
	before, err := s.store.GetPlanningQuestion(ctx, ideaID, questionID)
	if err != nil {
		return IdeaDetailView{}, apiError(err)
	}
	// An agent still waiting on the chat card gets the answer as its tool's
	// result; the chat's own agent recording one already has it.
	waiting := false
	if before.Pending() {
		waiting = s.closeCard(ctx, idea.ChatSessionID, questionRequestID(ideaID, questionID), answer) && s.isWaiting(questionID)
	}
	view, err := s.Idea(ctx, ideaID)
	if err != nil {
		return IdeaDetailView{}, err
	}
	// Answering an implemented plan is only a record: its chat is not woken.
	needsDelivery := idea.ChatSessionID != "" && actor.Session != idea.ChatSessionID && !waiting &&
		view.Status != string(domain.PlanningIdeaDone)
	if _, err := s.store.AnswerPlanningQuestion(ctx, ideaID, questionID, answer, needsDelivery, s.now()); err != nil {
		return IdeaDetailView{}, apiError(err)
	}
	s.writeFile(ctx, ideaID)
	s.wake(questionID)
	question, err := s.store.GetPlanningQuestion(ctx, ideaID, questionID)
	if err != nil {
		return IdeaDetailView{}, apiError(err)
	}
	// The answer is saved either way; a failed delivery is retried when the
	// chat's agent starts again, when the daemon starts and when the question
	// is answered again.
	if question.NeedsDelivery && question.DeliveredAt == nil {
		if err := s.deliver(context.WithoutCancel(ctx), idea.ChatSessionID, true); err != nil {
			s.log.Warn("planning: deliver answer", "idea", ideaID, "question", questionID, "error", err)
		}
	}
	return s.Idea(ctx, ideaID)
}

// DeliverPendingAnswers sends the answers a stopped daemon still owed.
func (s *Service) DeliverPendingAnswers(ctx context.Context) {
	pending, err := s.store.ListUndeliveredPlanningAnswers(ctx)
	if err != nil {
		s.log.Warn("planning: list undelivered answers", "error", err)
		return
	}
	tried := map[domain.SessionID]bool{}
	for _, question := range pending {
		idea, err := s.store.GetPlanningIdea(ctx, question.IdeaID)
		if err != nil {
			s.log.Warn("planning: deliver answer", "question", question.ID, "error", err)
			continue
		}
		if idea.ChatSessionID == "" || tried[idea.ChatSessionID] {
			continue
		}
		tried[idea.ChatSessionID] = true
		if err := s.deliver(ctx, idea.ChatSessionID, true); err != nil {
			s.log.Warn("planning: deliver answer", "question", question.ID, "error", err)
		}
	}
}

// ChatAgentStarted sends a chat the answers that waited for its agent.
func (s *Service) ChatAgentStarted(ctx context.Context, chat domain.SessionID) {
	// Never starts an agent: one that dies on arrival would be started forever.
	if err := s.deliver(ctx, chat, false); err != nil {
		s.log.Warn("planning: deliver answer", "chat", chat, "error", err)
	}
}

// deliver sends a chat the answers it is still owed, in the order they were
// given, and stops at the first that fails so none overtakes it. With start it
// reopens a closed chat or a stopped agent; without it the answers wait.
func (s *Service) deliver(ctx context.Context, chatID domain.SessionID, start bool) error {
	if s.messenger == nil {
		return nil
	}
	s.deliverMu.Lock()
	defer s.deliverMu.Unlock()
	pending, err := s.store.ListUndeliveredPlanningAnswers(ctx)
	if err != nil {
		return err
	}
	for _, question := range pending {
		idea, err := s.store.GetPlanningIdea(ctx, question.IdeaID)
		if err != nil {
			return err
		}
		if idea.ChatSessionID != chatID {
			continue
		}
		// An implemented chat keeps what it is owed until a plan is unmarked.
		implemented, err := s.chatImplemented(ctx, chatID)
		if err != nil || implemented {
			return err
		}
		chat, ok, err := s.store.GetSession(ctx, chatID)
		if err != nil || !ok {
			return err
		}
		if chat.IsTerminated {
			if !start {
				return nil
			}
			if _, err := s.sessions.Restore(ctx, chat.ID); err != nil {
				return fmt.Errorf("reopen chat %s: %w", chat.ID, err)
			}
		}
		quoted := "> " + strings.ReplaceAll(question.Text, "\n", "\n> ")
		// The message ID makes the chat keep one copy however often this runs.
		err = s.sendToChat(ctx, chat.ID, quoted+"\n\n"+question.Answer, ports.PlanningAnswerMessagePrefix+question.ID, start)
		// Implemented since the check above: the answer stays owed.
		if apierr.IsCode(err, domain.PlanningChatImplementedCode) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("send to chat %s: %w", chat.ID, err)
		}
		if err := s.store.MarkPlanningAnswerDelivered(ctx, question.ID, s.now()); err != nil {
			return err
		}
	}
	return nil
}

// DeleteQuestion removes a question that no longer needs deciding.
func (s *Service) DeleteQuestion(ctx context.Context, ideaID, questionID string, actor Actor) (IdeaDetailView, error) {
	idea, err := s.idea(ctx, ideaID)
	if err != nil {
		return IdeaDetailView{}, err
	}
	_, caller, err := s.author(ctx, actor)
	if err != nil {
		return IdeaDetailView{}, err
	}
	if err := checkScope(caller, idea.ProjectID); err != nil {
		return IdeaDetailView{}, err
	}
	if err := s.requireUnimplemented(ctx, ideaID); err != nil {
		return IdeaDetailView{}, err
	}
	if err := s.store.DeletePlanningQuestion(ctx, ideaID, questionID, s.now()); err != nil {
		return IdeaDetailView{}, apiError(err)
	}
	s.closeCard(ctx, idea.ChatSessionID, questionRequestID(ideaID, questionID), "")
	s.wake(questionID)
	s.writeFile(ctx, ideaID)
	return s.Idea(ctx, ideaID)
}

// releaseQuestions closes the cards of deleted ideas' unanswered questions and
// wakes whoever waits on them: nobody can answer them any more.
func (s *Service) releaseQuestions(ctx context.Context, ideas []domain.PlanningIdea, questions []domain.PlanningQuestion) {
	chats := map[string]domain.SessionID{}
	for _, idea := range ideas {
		chats[idea.ID] = idea.ChatSessionID
	}
	for _, q := range questions {
		if q.AnsweredAt != nil {
			continue
		}
		s.closeCard(context.WithoutCancel(ctx), chats[q.IdeaID], questionRequestID(q.IdeaID, q.ID), "")
		s.wake(q.ID)
	}
}

// sendToChat sends the person's words to a planning chat. With start it starts
// the agent first when the chat stayed open without one, as after a daemon
// restart. The message ID keeps one copy of a repeated send.
func (s *Service) sendToChat(ctx context.Context, id domain.SessionID, message, clientMessageID string, start bool) error {
	err := s.messenger.SendAsPerson(ctx, id, message, clientMessageID)
	if !start || !errors.Is(err, chatsvc.ErrNoController) {
		return err
	}
	if _, err := s.sessions.ResumeAgent(ctx, id); err != nil {
		var apiError *apierr.Error
		if !errors.As(err, &apiError) || apiError.Code != "AGENT_NOT_EXITED" {
			return fmt.Errorf("resume agent: %w", err)
		}
	}
	return s.messenger.SendAsPerson(ctx, id, message, clientMessageID)
}
