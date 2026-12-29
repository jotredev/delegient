package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestSessionBackgroundTaskSurvivesUpdatesAndNotifiesOnChange(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	seedProject(t, s, "mer")
	created, err := s.CreateSession(ctx, sampleRecord("mer"))
	if err != nil {
		t.Fatal(err)
	}
	read := func() domain.SessionRecord {
		t.Helper()
		rec, ok, err := s.GetSession(ctx, created.ID)
		if err != nil || !ok {
			t.Fatalf("get session = %v, %v", ok, err)
		}
		return rec
	}
	seq := func() int64 {
		t.Helper()
		n, err := s.LatestSeq(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	before, beforeSeq := read(), seq()
	since := time.Now().UTC().Truncate(time.Millisecond)
	if err := s.SetSessionBackgroundTask(ctx, created.ID, &since, nil, `{"id":"t"}`); err != nil {
		t.Fatal(err)
	}
	got := read()
	if got.BackgroundTaskSince == nil || !got.BackgroundTaskSince.Equal(since) || got.BackgroundTaskEndedAt != nil || got.BackgroundTaskRun != `{"id":"t"}` {
		t.Fatalf("since = %v, ended = %v", got.BackgroundTaskSince, got.BackgroundTaskEndedAt)
	}
	if !got.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatal("recording a wait must not move the board recency")
	}
	if seq() != beforeSeq+1 {
		t.Fatalf("a new wait must notify clients once, seq %d -> %d", beforeSeq, seq())
	}

	got.DisplayName = "renamed"
	if err := s.UpdateSession(ctx, got); err != nil {
		t.Fatal(err)
	}
	if read().BackgroundTaskSince == nil {
		t.Fatal("an ordinary update must keep the wait")
	}

	beforeSeq = seq()
	ended := since.Add(time.Minute)
	if err := s.SetSessionBackgroundTask(ctx, created.ID, nil, &ended, ""); err != nil {
		t.Fatal(err)
	}
	got = read()
	if got.BackgroundTaskSince != nil || got.BackgroundTaskEndedAt == nil || !got.BackgroundTaskEndedAt.Equal(ended) || got.BackgroundTaskRun != "" {
		t.Fatalf("since = %v, ended = %v", got.BackgroundTaskSince, got.BackgroundTaskEndedAt)
	}
	if seq() != beforeSeq+1 {
		t.Fatalf("the end of a wait must notify clients, seq %d -> %d", beforeSeq, seq())
	}
}
