package store_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// The chain of replaced orchestrators follows the chat, even for one that never
// talked, and undoing a replacement that failed forgets it.
func TestOrchestratorPredecessorsFollowTheChat(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	seedProject(t, s, "del")
	first := terminalSession(t, s, "del", 0)
	now := time.Now()
	conversation, err := s.CreateConversation(ctx, "conv", domain.ConversationScopeProject, "del", first.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	successor := func() domain.SessionRecord {
		t.Helper()
		rec := sampleRecord("del")
		rec.Kind = domain.KindOrchestrator
		created, err := s.CreateSession(ctx, rec)
		if err != nil {
			t.Fatal(err)
		}
		return created
	}
	retire := func(rec domain.SessionRecord) {
		t.Helper()
		rec.IsTerminated = true
		if err := s.UpdateSession(ctx, rec); err != nil {
			t.Fatal(err)
		}
	}
	// The first one is terminal but not an orchestrator until it is made one.
	first.Kind = domain.KindOrchestrator
	retire(first)
	second := successor()
	if err := s.TransferOrchestratorConversation(ctx, first.ID, second.ID, now); err != nil {
		t.Fatal(err)
	}
	want := func(id domain.SessionID, ids ...domain.SessionID) {
		t.Helper()
		got, err := s.OrchestratorPredecessors(ctx, id)
		if err != nil || !slices.Equal(got, ids) {
			t.Fatalf("predecessors of %s = %v (%v), want %v", id, got, err, ids)
		}
	}
	want(second.ID, first.ID)
	retire(second)
	third := successor()
	if err := s.TransferOrchestratorConversation(ctx, second.ID, third.ID, now); err != nil {
		t.Fatal(err)
	}
	want(third.ID, first.ID, second.ID)
	for _, id := range []domain.SessionID{first.ID, second.ID} {
		if got, found, err := s.OrchestratorSuccessor(ctx, id); err != nil || !found || got != third.ID {
			t.Fatalf("successor of %s = %q %v (%v), want %s", id, got, found, err, third.ID)
		}
	}

	// The third one failed to start: the chat goes back.
	if err := s.ReturnOrchestratorConversation(ctx, third.ID, second.ID, now); err != nil {
		t.Fatal(err)
	}
	want(second.ID, first.ID)
	want(third.ID)
	if got, found, err := s.OrchestratorSuccessor(ctx, second.ID); err != nil || found {
		t.Fatalf("successor after returning the chat = %q (%v), want none", got, err)
	}

	// Deleting the chat remembers whom it replaced, so a repeat finds them.
	retire(third)
	if err := s.DeleteOrchestratorConversation(ctx, second.ID, []domain.SessionID{first.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.HasConversationTurns(ctx, conversation.ID); err != nil {
		t.Fatal(err)
	}
	want(second.ID, first.ID)
	if shared, found, err := s.SharedSessionHistory(ctx, []domain.SessionID{second.ID, first.ID}); err != nil || found {
		t.Fatalf("shared history = %q (%v), want none", shared, err)
	}
	// One running again is an orchestrator of its own.
	rec, _, err := s.GetSession(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	rec.IsTerminated = false
	if err := s.UpdateSession(ctx, rec); err != nil {
		t.Fatal(err)
	}
	want(second.ID)
}
