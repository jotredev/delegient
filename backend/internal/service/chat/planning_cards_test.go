package chat_test

import (
	"context"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/store"
)

type recordedAnswers struct {
	mu       sync.Mutex
	requests []string
}

func (r *recordedAnswers) AnswerCard(_ context.Context, _ domain.SessionID, requestID string, _ ports.ChatInputResponse) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests = append(r.requests, requestID)
	return nil
}

func card(snapshot store.ConversationSnapshot, requestID string) (domain.ConversationActivity, bool) {
	for _, activity := range snapshot.Activities {
		if activity.RequestID == requestID {
			return activity, true
		}
	}
	return domain.ConversationActivity{}, false
}

func TestAPlanningQuestionIsAChatCardInTheRunningTurn(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	answers := &recordedAnswers{}
	h.svc.SetPlanningAnswers(answers)
	requestID := ports.PlanningQuestionRequestPrefix + "idea:question"

	if err := h.svc.RaiseQuestion(ctx, testSession, requestID, "Which store?", nil); err == nil {
		t.Fatal("a card without a running turn would never show")
	}
	if _, err := h.ctrl.Send(ctx, ports.ChatUserMessage{Text: "plan this"}); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.RaiseQuestion(ctx, testSession, requestID, "Which store?", []string{"SQLite", "Files"}); err != nil {
		t.Fatal(err)
	}
	raised := h.awaitSnapshot(t, func(s store.ConversationSnapshot) bool { _, ok := card(s, requestID); return ok })
	activity, _ := card(raised, requestID)
	if activity.Kind != domain.ActivityKindUserInput || activity.Status != domain.ActivityStatusPending {
		t.Fatalf("card = %+v", activity)
	}

	if !h.svc.QuestionLive(testSession, requestID) {
		t.Fatal("the card's turn is running")
	}
	// Answering the card goes to planning, not to the provider.
	if err := h.svc.ResolveInput(ctx, testSession, requestID, ports.ChatInputResponse{Action: ports.ChatInputActionAccept}); err != nil {
		t.Fatal(err)
	}
	if len(answers.requests) != 1 || answers.requests[0] != requestID {
		t.Fatalf("planning got %v", answers.requests)
	}

	live, err := h.svc.CloseQuestion(ctx, testSession, requestID, "SQLite")
	if err != nil || !live {
		t.Fatalf("close = %v, %v, want a live card", live, err)
	}
	closed := h.awaitSnapshot(t, func(s store.ConversationSnapshot) bool {
		got, _ := card(s, requestID)
		return got.Status != domain.ActivityStatusPending
	})
	if got, _ := card(closed, requestID); got.Status != "resolved" {
		t.Fatalf("status = %q", got.Status)
	}
}
