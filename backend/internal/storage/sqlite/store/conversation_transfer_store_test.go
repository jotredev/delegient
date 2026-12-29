package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

func transferOrchestrator(t *testing.T, s *sqlite.Store) domain.SessionRecord {
	t.Helper()
	record := sampleRecord("transfer")
	record.Kind = domain.KindOrchestrator
	record.Mode = domain.SessionModeChat
	created, err := s.CreateSession(context.Background(), record)
	if err != nil {
		t.Fatalf("create orchestrator: %v", err)
	}
	return created
}

func retireOrchestrator(t *testing.T, s *sqlite.Store, record domain.SessionRecord) {
	t.Helper()
	record.IsTerminated = true
	if err := s.UpdateSession(context.Background(), record); err != nil {
		t.Fatalf("retire orchestrator: %v", err)
	}
}

func orchestratorChat(t *testing.T, s *sqlite.Store, id string, owner domain.SessionID) domain.ConversationRecord {
	t.Helper()
	conversation, err := s.CreateConversation(context.Background(), id, domain.ConversationScopeProject,
		"transfer", owner, histClock)
	if err != nil {
		t.Fatalf("create conversation %s: %v", id, err)
	}
	return conversation
}

func TestTransferOrchestratorConversationMovesHistoryAndSettlesPredecessor(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	seedProject(t, s, "transfer")
	previous := transferOrchestrator(t, s)
	other := transferOrchestrator(t, s)
	chat := orchestratorChat(t, s, "previous-chat", previous.ID)
	otherChat := orchestratorChat(t, s, "other-chat", other.ID)
	for _, seed := range []struct {
		conversation string
		session      domain.SessionID
		turn         string
	}{{chat.ID, previous.ID, "previous-turn"}, {otherChat.ID, other.ID, "other-turn"}} {
		if _, err := s.AppendUserMessage(ctx, seed.conversation, seed.session, "gen", domain.ConversationMessage{
			ID: seed.turn + "-message", Text: seed.turn, Origin: domain.MessageOriginHuman,
		}, seed.turn, histClock); err != nil {
			t.Fatalf("append %s: %v", seed.turn, err)
		}
		if err := s.UpsertActivity(ctx, seed.conversation, "", domain.ConversationActivity{
			ID: seed.turn + "-approval", ProviderItemID: seed.turn + "-approval", Kind: domain.ActivityKindApproval,
			Status: domain.ActivityStatusPending, RequestID: seed.turn + "-request",
		}, histClock); err != nil {
			t.Fatalf("seed approval %s: %v", seed.turn, err)
		}
	}
	retireOrchestrator(t, s, previous)
	successor := transferOrchestrator(t, s)

	if err := s.TransferOrchestratorConversation(ctx, previous.ID, successor.ID, histClock); err != nil {
		t.Fatalf("transfer: %v", err)
	}

	moved, err := s.ConversationForSession(ctx, successor.ID)
	if err != nil || moved.ID != chat.ID {
		t.Fatalf("successor conversation = %+v, %v; want %s", moved, err, chat.ID)
	}
	if _, err := s.ConversationForSession(ctx, previous.ID); !errors.Is(err, domain.ErrNoConversation) {
		t.Fatalf("predecessor still holds a conversation: %v", err)
	}
	for conversation, want := range map[string]struct {
		turn     domain.TurnState
		approval domain.ActivityStatus
		items    int
	}{
		// The predecessor's work is settled and the reset boundary is added.
		chat.ID:      {domain.TurnStateFailed, domain.ActivityStatusFailed, 2},
		otherChat.ID: {domain.TurnStateQueued, domain.ActivityStatusPending, 1},
	} {
		rows, err := s.LoadConversationSnapshot(ctx, conversation)
		if err != nil || len(rows.Messages) != 1 || len(rows.Turns) != 1 || len(rows.Activities) != want.items {
			t.Fatalf("%s snapshot = %+v, %v", conversation, rows, err)
		}
		if rows.Turns[0].State != want.turn || rows.Activities[0].Status != want.approval {
			t.Fatalf("%s turn %s approval %s, want %s and %s", conversation,
				rows.Turns[0].State, rows.Activities[0].Status, want.turn, want.approval)
		}
	}
	if got, err := s.ConversationForSession(ctx, other.ID); err != nil || got.ID != otherChat.ID {
		t.Fatalf("other orchestrator conversation = %+v, %v", got, err)
	}

	// A successor whose spawn fails is kept, so the history stays reachable.
	if deleted, err := s.DeleteSession(ctx, successor.ID); err != nil || deleted {
		t.Fatalf("delete seed successor = %v, %v; want it kept", deleted, err)
	}
}

func TestTransferOrchestratorConversationRefusals(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	seedProject(t, s, "transfer")
	previous := transferOrchestrator(t, s)
	owner := transferOrchestrator(t, s)
	empty := transferOrchestrator(t, s)
	chat := orchestratorChat(t, s, "previous-chat", previous.ID)
	ownerChat := orchestratorChat(t, s, "owner-chat", owner.ID)

	if err := s.TransferOrchestratorConversation(ctx, previous.ID, empty.ID, histClock); err == nil {
		t.Fatal("transferred the chat of a running orchestrator")
	}
	retireOrchestrator(t, s, previous)
	if err := s.TransferOrchestratorConversation(ctx, previous.ID, owner.ID, histClock); !errors.Is(err, domain.ErrConversationOwned) {
		t.Fatalf("transfer to an owner = %v, want ErrConversationOwned", err)
	}
	retireOrchestrator(t, s, empty)
	successor := transferOrchestrator(t, s)
	if err := s.TransferOrchestratorConversation(ctx, empty.ID, successor.ID, histClock); !errors.Is(err, domain.ErrNoConversation) {
		t.Fatalf("transfer from a session without chat = %v, want ErrNoConversation", err)
	}
	for session, want := range map[domain.SessionID]string{previous.ID: chat.ID, owner.ID: ownerChat.ID} {
		if got, err := s.ConversationForSession(ctx, session); err != nil || got.ID != want {
			t.Fatalf("conversation of %s = %+v, %v; want %s", session, got, err, want)
		}
	}
}

func TestReturnOrchestratorConversationGivesHistoryBack(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	seedProject(t, s, "transfer")
	previous := transferOrchestrator(t, s)
	chat := orchestratorChat(t, s, "previous-chat", previous.ID)
	retireOrchestrator(t, s, previous)
	successor := transferOrchestrator(t, s)
	if err := s.TransferOrchestratorConversation(ctx, previous.ID, successor.ID, histClock); err != nil {
		t.Fatalf("transfer: %v", err)
	}

	if err := s.ReturnOrchestratorConversation(ctx, successor.ID, previous.ID, histClock); err != nil {
		t.Fatalf("return: %v", err)
	}

	if got, err := s.ConversationForSession(ctx, previous.ID); err != nil || got.ID != chat.ID {
		t.Fatalf("predecessor conversation = %+v, %v; want %s", got, err, chat.ID)
	}
	if _, err := s.ConversationForSession(ctx, successor.ID); !errors.Is(err, domain.ErrNoConversation) {
		t.Fatalf("successor still holds a conversation: %v", err)
	}
}
