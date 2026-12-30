package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// A planning question is shown with the chat's ordinary question card. Delegient
// raises it itself, so its answer goes to planning instead of the provider.

// PlanningAnswers takes what the person did with a planning question's card.
type PlanningAnswers interface {
	AnswerCard(ctx context.Context, session domain.SessionID, requestID string, response ports.ChatInputResponse) error
}

// SetPlanningAnswers supplies the planning service. Call it before serving.
func (s *Service) SetPlanningAnswers(answers PlanningAnswers) { s.planningAnswers = answers }

var errNoRunningTurn = errors.New("the chat has no running turn to show a question in")

// RaiseQuestion shows a question card in the chat's running turn.
func (s *Service) RaiseQuestion(ctx context.Context, id domain.SessionID, requestID, text string, options []string) error {
	controller, err := s.Controller(id)
	if err != nil {
		return err
	}
	return controller.raiseQuestion(ctx, requestID, text, options)
}

// CloseQuestion closes a question card, with no answer when it was dismissed.
// live reports whether the turn that raised it is still running.
func (s *Service) CloseQuestion(ctx context.Context, id domain.SessionID, requestID, answer string) (bool, error) {
	controller, err := s.Controller(id)
	if err != nil {
		// A stopped chat has no live card; a restart already closed it.
		return false, nil //nolint:nilerr // no controller means nothing is waiting
	}
	return controller.closeQuestion(ctx, requestID, answer)
}

// SetControllerStartedObserver late-binds a callback told of each session whose
// agent can take messages again: spawned, resumed, restored, woken or
// reconnected. It must not block.
func (s *Service) SetControllerStartedObserver(observer func(domain.SessionID)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.controllerStarted = observer
}

// QuestionLive reports whether an open question card's turn is still running.
func (s *Service) QuestionLive(id domain.SessionID, requestID string) bool {
	controller, err := s.Controller(id)
	if err != nil {
		return false
	}
	controller.mu.Lock()
	defer controller.mu.Unlock()
	turn, raised := controller.questionTurns[requestID]
	return raised && turn == controller.pendingTurnID
}

// questionSchema is the form an AskUserQuestion bridge sends, which the card
// draws as its usual question with options and a free-text answer.
func questionSchema(options []string) map[string]any {
	question := map[string]any{"type": "string"}
	properties := map[string]any{"question_0": question}
	if len(options) > 0 {
		choices := make([]any, len(options))
		for i, option := range options {
			choices[i] = map[string]any{"const": option, "title": option}
		}
		question["oneOf"] = choices
		properties["question_0_custom"] = map[string]any{
			"type": "string", "title": "Other",
			"_meta": map[string]any{"_askUserQuestionCustomAnswer": map[string]any{"questionId": "question_0", "isCustomAnswer": true}},
		}
	}
	return map[string]any{"type": "object", "properties": properties, "required": []any{"question_0"}}
}

func (c *Controller) raiseQuestion(ctx context.Context, requestID, text string, options []string) error {
	c.mu.Lock()
	turn := c.pendingTurnID
	c.mu.Unlock()
	if turn == "" {
		return errNoRunningTurn
	}
	detail, err := json.Marshal(map[string]any{
		"inputMode": ports.ChatInputModeForm, "message": text, "schema": questionSchema(options),
	})
	if err != nil {
		return err
	}
	now := c.now()
	if err := c.store.UpsertActivity(ctx, c.conversation.ID, turn, domain.ConversationActivity{
		ID: c.newID(), Kind: domain.ActivityKindUserInput, Status: domain.ActivityStatusPending,
		Summary: text, Detail: detail, RequestID: requestID,
	}, now); err != nil {
		return fmt.Errorf("record question %s: %w", requestID, err)
	}
	c.mu.Lock()
	if c.questionTurns == nil {
		c.questionTurns = map[string]string{}
	}
	c.questionTurns[requestID] = turn
	c.mu.Unlock()
	c.reportActivity(ctx, domain.ActivityWaitingInput, "chat.input.requested", now)
	return nil
}

func (c *Controller) closeQuestion(ctx context.Context, requestID, answer string) (bool, error) {
	c.mu.Lock()
	turn, raised := c.questionTurns[requestID]
	live := raised && turn == c.pendingTurnID
	delete(c.questionTurns, requestID)
	c.mu.Unlock()
	if !raised {
		return false, nil
	}
	response := map[string]any{"action": ports.ChatInputActionCancel}
	if answer != "" {
		response = map[string]any{"action": ports.ChatInputActionAccept, "content": map[string]any{"question_0": answer}}
	}
	detail, err := json.Marshal(response)
	if err != nil {
		return live, err
	}
	now := c.now()
	if err := c.store.ResolveApproval(ctx, c.conversation.ID, requestID, string(detail), now); err != nil {
		return live, fmt.Errorf("close question %s: %w", requestID, err)
	}
	c.reportInteractionResolved(ctx, "chat.input.resolved", now)
	return live, nil
}
