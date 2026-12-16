package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestSessionTaskTypeRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	seedProject(t, s, "p1")

	rec := sampleRecord("p1")
	rec.TaskType = domain.TaskTypeFix
	created, err := s.CreateSession(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.GetSession(ctx, created.ID)
	if err != nil || !ok || got.TaskType != domain.TaskTypeFix {
		t.Fatalf("read after insert = %q ok=%t err=%v", got.TaskType, ok, err)
	}

	if err := s.SetSessionTaskType(ctx, created.ID, domain.TaskTypeDocs, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	got, _, err = s.GetSession(ctx, created.ID)
	if err != nil || got.TaskType != domain.TaskTypeDocs {
		t.Fatalf("read after set = %q err=%v", got.TaskType, err)
	}

	plain, err := s.CreateSession(ctx, sampleRecord("p1"))
	if err != nil {
		t.Fatal(err)
	}
	got, _, err = s.GetSession(ctx, plain.ID)
	if err != nil || got.TaskType != "" {
		t.Fatalf("NULL task type read as %q err=%v", got.TaskType, err)
	}
	all, err := s.ListSessions(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[domain.SessionID]domain.TaskType{}
	for _, r := range all {
		seen[r.ID] = r.TaskType
	}
	if seen[created.ID] != domain.TaskTypeDocs || seen[plain.ID] != "" {
		t.Fatalf("list task types = %v", seen)
	}
}

func TestSetSessionTaskTypeIfUnset(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	seedProject(t, s, "p1")
	created, err := s.CreateSession(ctx, sampleRecord("p1"))
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.SetSessionTaskTypeIfUnset(ctx, created.ID, domain.TaskTypeFix, time.Now().UTC()); err != nil || !ok {
		t.Fatalf("first set = %t err=%v, want true", ok, err)
	}
	if ok, err := s.SetSessionTaskTypeIfUnset(ctx, created.ID, domain.TaskTypeDocs, time.Now().UTC()); err != nil || ok {
		t.Fatalf("second set = %t err=%v, want false", ok, err)
	}
	got, _, err := s.GetSession(ctx, created.ID)
	if err != nil || got.TaskType != domain.TaskTypeFix {
		t.Fatalf("type = %q err=%v, want fix", got.TaskType, err)
	}
	if _, err := s.SetSessionTaskTypeIfUnset(ctx, created.ID, "bug", time.Now().UTC()); err == nil {
		t.Fatal("unknown type accepted")
	}
}
