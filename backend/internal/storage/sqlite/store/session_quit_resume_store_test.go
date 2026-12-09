package store_test

import (
	"context"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestSessionQuitResumeMarksAreListedOnceAndCleared(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	seedProject(t, s, "repo")
	a, err := s.CreateSession(ctx, sampleRecord("repo"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateSession(ctx, sampleRecord("repo"))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []domain.SessionID{a.ID, b.ID, a.ID} {
		if err := s.MarkSessionQuitResume(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := s.ListSessionQuitResume(ctx)
	if err != nil || len(ids) != 2 {
		t.Fatalf("marks = %v, err = %v; want the two sessions once each", ids, err)
	}
	if err := s.ClearSessionQuitResume(ctx); err != nil {
		t.Fatal(err)
	}
	if ids, err := s.ListSessionQuitResume(ctx); err != nil || len(ids) != 0 {
		t.Fatalf("marks after clear = %v, err = %v", ids, err)
	}
}
