package planning

import (
	"context"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// Cards are a planning chat's question cards.
type Cards interface {
	// RaiseQuestion shows the question in the chat's running turn.
	RaiseQuestion(ctx context.Context, session domain.SessionID, requestID, text string, options []string) error
	// CloseQuestion closes a card, with no answer when it was not answered.
	// live reports whether the turn that raised it is still running.
	CloseQuestion(ctx context.Context, session domain.SessionID, requestID, answer string) (live bool, err error)
	// QuestionLive reports whether the turn that raised an open card still runs.
	QuestionLive(session domain.SessionID, requestID string) bool
}

// askLivenessInterval is how often a waiting question checks that its turn still
// runs.
const askLivenessInterval = 500 * time.Millisecond

// SetCards supplies the chat's cards. Call it before serving.
func (s *Service) SetCards(cards Cards) { s.cards = cards }

func questionRequestID(ideaID, questionID string) string {
	return ports.PlanningQuestionRequestPrefix + ideaID + ":" + questionID
}

// AskQuestion records a question the chat's agent asks, shows it in the chat and
// waits until it is answered, dismissed or ctx ends. From anyone else it only
// records it.
func (s *Service) AskQuestion(ctx context.Context, ideaID, text string, options []string, actor Actor) (IdeaDetailView, error) {
	idea, err := s.idea(ctx, ideaID)
	if err != nil {
		return IdeaDetailView{}, err
	}
	added, err := s.AddQuestion(ctx, ideaID, text, options, actor)
	if err != nil || s.cards == nil || actor.Session == "" || actor.Session != idea.ChatSessionID || len(added.Questions) == 0 {
		return added, err
	}
	question := added.Questions[len(added.Questions)-1]
	requestID := questionRequestID(ideaID, question.ID)
	done := s.startWaiting(question.ID)
	defer s.stopWaiting(question.ID)
	if err := s.cards.RaiseQuestion(ctx, actor.Session, requestID, question.Text, question.Options); err != nil {
		s.log.Warn("planning: show question in chat", "idea", ideaID, "question", question.ID, "error", err)
		return added, nil
	}
	s.awaitAnswer(ctx, actor.Session, requestID, done)
	return s.Idea(context.WithoutCancel(ctx), ideaID)
}

// awaitAnswer returns once the question is answered or dismissed, or once nobody
// can receive the answer as the tool's result: the request ended, or the turn
// was stopped. The tool server serves one call at a time, so it must not hang.
func (s *Service) awaitAnswer(ctx context.Context, session domain.SessionID, requestID string, done <-chan struct{}) {
	tick := time.NewTicker(askLivenessInterval)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return
		case <-ctx.Done():
		case <-tick.C:
			if s.cards.QuestionLive(session, requestID) {
				continue
			}
		}
		s.closeCard(context.WithoutCancel(ctx), session, requestID, "")
		return
	}
}

// AnswerCard takes what the person did with a question card in the chat.
func (s *Service) AnswerCard(ctx context.Context, session domain.SessionID, requestID string, response ports.ChatInputResponse) error {
	ideaID, questionID, ok := strings.Cut(strings.TrimPrefix(requestID, ports.PlanningQuestionRequestPrefix), ":")
	if !ok {
		return apiError(domain.ErrPlanningQuestionNotFound)
	}
	idea, err := s.idea(ctx, ideaID)
	if err != nil {
		return err
	}
	if idea.ChatSessionID != session {
		return apiError(domain.ErrPlanningQuestionNotFound)
	}
	answer := ""
	if response.Action == ports.ChatInputActionAccept {
		for _, key := range []string{"question_0_custom", "question_0"} {
			if text, _ := response.Content[key].(string); strings.TrimSpace(text) != "" {
				answer = text
				break
			}
		}
	}
	if answer == "" {
		s.closeCard(ctx, session, requestID, "")
		s.wake(questionID)
		return nil
	}
	_, err = s.AnswerQuestion(ctx, ideaID, questionID, answer, Actor{})
	return err
}

// closeCard reports whether the card's turn is still waiting for it.
func (s *Service) closeCard(ctx context.Context, session domain.SessionID, requestID, answer string) bool {
	if s.cards == nil || session == "" {
		return false
	}
	live, err := s.cards.CloseQuestion(ctx, session, requestID, answer)
	if err != nil {
		s.log.Warn("planning: close question card", "request", requestID, "error", err)
	}
	return live
}

func (s *Service) startWaiting(questionID string) <-chan struct{} {
	s.waitMu.Lock()
	defer s.waitMu.Unlock()
	if s.waiting == nil {
		s.waiting = map[string]chan struct{}{}
	}
	done := make(chan struct{})
	s.waiting[questionID] = done
	return done
}

func (s *Service) stopWaiting(questionID string) {
	s.waitMu.Lock()
	defer s.waitMu.Unlock()
	delete(s.waiting, questionID)
}

func (s *Service) isWaiting(questionID string) bool {
	s.waitMu.Lock()
	defer s.waitMu.Unlock()
	_, ok := s.waiting[questionID]
	return ok
}

// wake ends the wait for a question, if the agent is still waiting.
func (s *Service) wake(questionID string) {
	s.waitMu.Lock()
	defer s.waitMu.Unlock()
	if done, ok := s.waiting[questionID]; ok {
		close(done)
		delete(s.waiting, questionID)
	}
}
