package store_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestDeliveredPromptsRoundTripInOrder(t *testing.T) {
	ctx := context.Background()
	s, orch := wfSeed(t)
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	for i, p := range []domain.DeliveredPrompt{
		{SessionID: orch.ID, Role: domain.PromptRoleSystem, Origin: domain.PromptOriginDelegient, Text: "rules"},
		{SessionID: orch.ID, Role: domain.PromptRoleTask, Origin: domain.PromptOriginPerson, Text: "do the thing"},
		{SessionID: orch.ID, Role: domain.PromptRoleCorrection, Origin: domain.PromptOriginReviewer, Text: "fix it"},
		{SessionID: orch.ID, Role: domain.PromptRoleCorrection, Text: "unknown source"},
	} {
		p.CreatedAt = at.Add(time.Duration(i) * time.Minute)
		if err := s.RecordDeliveredPrompt(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.ListDeliveredPrompts(ctx, orch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[0].Role != domain.PromptRoleSystem || got[1].Text != "do the thing" || got[1].Origin != domain.PromptOriginPerson ||
		got[2].Origin != domain.PromptOriginReviewer || got[3].Origin != domain.PromptOriginUnknown || !got[2].CreatedAt.Equal(at.Add(2*time.Minute)) {
		t.Fatalf("prompts = %+v", got)
	}
}

func TestDeliveredPromptRejectsBadRoleAndCaps(t *testing.T) {
	ctx := context.Background()
	s, orch := wfSeed(t)
	if err := s.RecordDeliveredPrompt(ctx, domain.DeliveredPrompt{SessionID: orch.ID, Role: "bogus", Text: "x"}); err == nil {
		t.Fatal("unknown role accepted")
	}
	if err := s.RecordDeliveredPrompt(ctx, domain.DeliveredPrompt{SessionID: orch.ID, Role: domain.PromptRoleTask, Origin: "alien", Text: "x"}); err == nil {
		t.Fatal("unknown origin accepted")
	}
	if err := s.RecordDeliveredPrompt(ctx, domain.DeliveredPrompt{SessionID: orch.ID, Role: domain.PromptRoleTask, Text: "   "}); err != nil {
		t.Fatalf("blank prompt must be skipped without error: %v", err)
	}
	if got, _ := s.ListDeliveredPrompts(ctx, orch.ID); len(got) != 0 {
		t.Fatalf("blank prompt stored: %+v", got)
	}
	long := strings.Repeat("a", domain.MaxDeliveredPromptBytes+10)
	if err := s.RecordDeliveredPrompt(ctx, domain.DeliveredPrompt{SessionID: orch.ID, Role: domain.PromptRoleSystem, Text: long}); err != nil {
		t.Fatal(err)
	}
	got, _ := s.ListDeliveredPrompts(ctx, orch.ID)
	if len(got) != 1 || len(got[0].Text) != domain.MaxDeliveredPromptBytes {
		t.Fatalf("cap not applied: %d", len(got[0].Text))
	}
}

func TestDeliveredPromptKeepsTheReviewRoundOfAReviewerCorrection(t *testing.T) {
	ctx := context.Background()
	s, orch := wfSeed(t)
	at := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	for i, p := range []domain.DeliveredPrompt{
		{SessionID: orch.ID, Role: domain.PromptRoleCorrection, Origin: domain.PromptOriginReviewer, Text: "round two", ReviewRound: 2},
		{SessionID: orch.ID, Role: domain.PromptRoleCorrection, Origin: domain.PromptOriginReviewer, Text: "no round known"},
		{SessionID: orch.ID, Role: domain.PromptRoleCorrection, Origin: domain.PromptOriginOrchestrator, Text: "orchestrator"},
	} {
		p.CreatedAt = at.Add(time.Duration(i) * time.Minute)
		if err := s.RecordDeliveredPrompt(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.ListDeliveredPrompts(ctx, orch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].ReviewRound != 2 || got[1].ReviewRound != 0 || got[2].ReviewRound != 0 {
		t.Fatalf("prompts = %+v", got)
	}
}

func TestDeliveredPromptRejectsARoundOutsideAReviewerCorrection(t *testing.T) {
	ctx := context.Background()
	s, orch := wfSeed(t)
	for _, p := range []domain.DeliveredPrompt{
		{SessionID: orch.ID, Role: domain.PromptRoleCorrection, Origin: domain.PromptOriginOrchestrator, Text: "x", ReviewRound: 1},
		{SessionID: orch.ID, Role: domain.PromptRoleCorrection, Origin: domain.PromptOriginPerson, Text: "x", ReviewRound: 1},
		{SessionID: orch.ID, Role: domain.PromptRoleCorrection, Origin: domain.PromptOriginReviewer, Text: "x", ReviewRound: -1},
	} {
		if err := s.RecordDeliveredPrompt(ctx, p); err == nil {
			t.Fatalf("accepted %+v", p)
		}
	}
	if got, _ := s.ListDeliveredPrompts(ctx, orch.ID); len(got) != 0 {
		t.Fatalf("stored = %+v", got)
	}
}
