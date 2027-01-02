package autoreview

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// The review does not wait for CI, nor for a worker that is still at something:
// it starts once the head has stood for the pause.
func TestReviewStartsWhileCIRunsAndTheWorkerWaitsForIt(t *testing.T) {
	now := time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC)
	waiting := now.Add(-time.Hour)
	for _, activity := range []domain.ActivityState{domain.ActivityIdle, domain.ActivityActive, domain.ActivityWaitingInput} {
		t.Run(string(activity), func(t *testing.T) {
			clock := now
			store := &fakeStore{
				session: domain.SessionRecord{ID: "s1", ProjectID: "p1", Kind: domain.KindWorker, Harness: domain.HarnessClaudeCode, AutoReviewEnabled: true,
					BackgroundTaskSince: &waiting, Activity: domain.Activity{State: activity, LastActivityAt: now}},
				project: domain.ProjectRecord{ID: "p1"},
				prs:     []domain.PullRequest{{URL: "pr1", Number: 1, HeadSHA: "sha1", CI: domain.CIPending}},
			}
			trigger := &fakeTrigger{}
			coordinator := New(store, trigger, Config{Clock: func() time.Time { return clock }, HeadSettle: DefaultHeadSettle})
			// The first round and the next one wait only for the pause.
			for round, sha := range []string{"sha1", "sha2"} {
				store.prs[0].HeadSHA = sha
				result, err := coordinator.EvaluateSession(context.Background(), "s1")
				if err != nil || result.Triggered || result.Reason != "head_settling" {
					t.Fatalf("%s just pushed: result=%+v err=%v", sha, result, err)
				}
				clock = clock.Add(DefaultHeadSettle)
				result, err = coordinator.EvaluateSession(context.Background(), "s1")
				if err != nil || !result.Triggered || trigger.calls != round+1 {
					t.Fatalf("%s settled: result=%+v calls=%d err=%v", sha, result, trigger.calls, err)
				}
			}
		})
	}
}
