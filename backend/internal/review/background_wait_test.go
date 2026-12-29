package review

import (
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestAutoReviewSessionReasonWaitsForBackgroundTasks(t *testing.T) {
	now := time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { v := now.Add(-d); return &v }
	worker := domain.SessionRecord{Kind: domain.KindWorker,
		Activity: domain.Activity{State: domain.ActivityIdle, LastActivityAt: now.Add(-3 * time.Hour)}}
	worker.BackgroundTaskSince = at(time.Hour)
	if got := autoReviewSessionReason(worker, now); got != "background_task" {
		t.Fatalf("reason = %q, want background_task", got)
	}
	worker.BackgroundTaskSince, worker.BackgroundTaskEndedAt = nil, at(30*time.Second)
	if got := autoReviewSessionReason(worker, now); got != "idle_threshold_not_met" {
		t.Fatalf("reason = %q, want idle_threshold_not_met", got)
	}
	// Past the limit, before the monitor closes the wait.
	worker.BackgroundTaskSince, worker.BackgroundTaskEndedAt = at(domain.BackgroundTaskLimit+30*time.Second), nil
	if got := autoReviewSessionReason(worker, now); got != "idle_threshold_not_met" {
		t.Fatalf("reason just past the limit = %q, want idle_threshold_not_met", got)
	}
}
