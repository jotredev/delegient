package review

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestAutoReviewSessionReasonDoesNotWaitForTheWorker(t *testing.T) {
	waiting := time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC)
	worker := domain.SessionRecord{Kind: domain.KindWorker, BackgroundTaskSince: &waiting,
		Activity: domain.Activity{State: domain.ActivityActive}}
	if got := autoReviewSessionReason(worker); got != "" {
		t.Fatalf("reason = %q, want none", got)
	}
	worker.IsTerminated = true
	if got := autoReviewSessionReason(worker); got != "terminated" {
		t.Fatalf("reason = %q, want terminated", got)
	}
}

func TestAPushDuringAReviewReplacesIt(t *testing.T) {
	const prURL = "https://github.com/o/r/pull/1"
	for _, source := range []domain.ReviewTriggerSource{domain.ReviewTriggerAuto, domain.ReviewTriggerAgent} {
		t.Run(string(source), func(t *testing.T) {
			store := &fakeStore{
				review: &domain.Review{ID: "rev-1", SessionID: "mer-1", Harness: domain.ReviewerClaudeCode, ReviewerHandleID: "review-mer-1", AgentSessionID: "native-reviewer-1"},
				runs:   []domain.ReviewRun{{ID: "run-old", SessionID: "mer-1", Harness: domain.ReviewerClaudeCode, PRURL: prURL, TargetSHA: "sha0", TriggerSource: source, Status: domain.ReviewRunRunning}},
			}
			launcher := &fakeLauncher{alive: true, handle: "review-mer-1"}
			eng := newEngineForTest(store, fakeSessions{rec: liveWorker(), ok: true}, prAt("sha1"), fakeProjects{}, launcher)

			res, err := triggerWithSourceAndMode(context.Background(), eng, "mer-1", "", domain.AgentConfig{}, source, "")
			if err != nil {
				t.Fatalf("Trigger: %v", err)
			}
			if !launcher.cancelled || !res.Created || res.Run.TargetSHA != "sha1" {
				t.Fatalf("cancelled=%v res=%+v, want the old review interrupted and sha1 reviewed", launcher.cancelled, res)
			}
			active := 0
			for _, run := range store.runs {
				if run.Status.IsActive() {
					active++
				}
			}
			if active != 1 || store.runs[0].Status != domain.ReviewRunSuperseded {
				t.Fatalf("runs = %+v, want one review at a time", store.runs)
			}
			if round := domain.LoopFor(store.runs, prURL, 3).Round; round != 0 {
				t.Fatalf("round = %d, the interrupted review must spend none", round)
			}
		})
	}
}
