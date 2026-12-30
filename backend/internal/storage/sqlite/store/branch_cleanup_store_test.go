package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestBranchCleanupProgress(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	const url = "https://github.com/o/r/pull/1"
	check := func(wantDone, wantNotified bool) {
		t.Helper()
		done, notified, _, err := s.GetBranchCleanup(ctx, url)
		if err != nil || done != wantDone || notified != wantNotified {
			t.Fatalf("done = %v, notified = %v, err = %v", done, notified, err)
		}
	}
	check(false, false)
	if err := s.SaveBranchCleanup(ctx, url, false, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	check(false, true)
	if err := s.SaveBranchCleanup(ctx, url, true, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	check(true, true)

	// The notice is kept apart, so saving progress does not clear it.
	if err := s.SaveBranchCleanupNotice(ctx, url, "left alone", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveBranchCleanup(ctx, url, true, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, _, notice, err := s.GetBranchCleanup(ctx, url); err != nil || notice != "left alone" {
		t.Fatalf("notice = %q, err = %v", notice, err)
	}
}

func TestSessionCreatedBranch(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	seedProject(t, s, "mer")
	first, err := s.CreateSession(ctx, sampleRecord("mer"))
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateSession(ctx, sampleRecord("mer"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSessionCreatedBranch(ctx, first.ID, "fix/x"); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[domain.SessionID]string{first.ID: "fix/x", other.ID: ""} {
		if got, err := s.GetSessionCreatedBranch(ctx, id); err != nil || got != want {
			t.Errorf("%s: branch = %q, want %q, err = %v", id, got, want, err)
		}
	}
}
