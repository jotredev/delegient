package autoreview

import (
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestSessionGateWaitsForBackgroundTasks(t *testing.T) {
	now := time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { v := now.Add(-d); return &v }
	base := domain.SessionRecord{Kind: domain.KindWorker,
		Activity: domain.Activity{State: domain.ActivityIdle, LastActivityAt: now.Add(-3 * time.Hour)}}
	cases := []struct {
		name         string
		since, ended *time.Time
		want         string
	}{
		{"task running", at(time.Hour), nil, "background_task"},
		{"task just past the limit, not yet closed", at(domain.BackgroundTaskLimit + 59*time.Second), nil, "idle_threshold_not_met"},
		{"task past the limit", at(domain.BackgroundTaskLimit + time.Minute), nil, ""},
		{"task just ended", nil, at(59 * time.Second), "idle_threshold_not_met"},
		{"task ended a while ago", nil, at(time.Minute), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := base
			s.BackgroundTaskSince, s.BackgroundTaskEndedAt = tc.since, tc.ended
			if got := sessionGate(s, now, time.Minute); got != tc.want {
				t.Fatalf("gate = %q, want %q", got, tc.want)
			}
		})
	}
}
