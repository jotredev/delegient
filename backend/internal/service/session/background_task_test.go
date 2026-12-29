package session

import (
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// The session read model is what the sidebar, the board and the workflow view
// all draw, so this is where a background wait becomes their one status.
func TestSessionStatusForABackgroundTask(t *testing.T) {
	now := time.Now().UTC()
	since := now.Add(-time.Hour)
	rec := domain.SessionRecord{ID: "w", Kind: domain.KindWorker,
		Activity: domain.Activity{State: domain.ActivityIdle, LastActivityAt: since}, BackgroundTaskSince: &since}
	status := func(rec domain.SessionRecord) domain.DisplayStatus {
		return deriveKanbanPresentation(rec, false, nil, nil, false, now, false).DisplayStatus
	}
	if got := status(rec); got != "Background task" {
		t.Fatalf("status = %q, want Background task", got)
	}
	rec.BackgroundTaskSince = nil
	if got := status(rec); got != "Idle" {
		t.Fatalf("status = %q, want Idle once the task is over", got)
	}
}
