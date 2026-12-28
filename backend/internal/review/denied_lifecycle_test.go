package review

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// The whole path over the real store: a denial is counted on the pass being
// worked on, and only a pass that then ends without a verdict costs the
// reviewer its conversation.
func TestDenialsOnlyReplaceTheReviewerWhenThePassHasNoVerdict(t *testing.T) {
	for _, verdict := range []bool{true, false} {
		t.Run(map[bool]string{true: "verdict", false: "no verdict"}[verdict], func(t *testing.T) {
			ctx := context.Background()
			launcher := &fakeLauncher{alive: true, handle: "review-mer-1", agentSessionID: "conversation-1", reportsActivity: true}
			s := newLifecycleEngine(t, launcher)
			run := s.trigger(t)
			review := s.review(t)
			// What the terminal hook does, right before the turn ends.
			dir := t.TempDir()
			s.store.SetReviewDenialDir(dir)
			denial := domain.ReviewDenial{At: *s.now, LaunchID: review.ReviewerLaunchID, Label: "git push"}
			if err := os.WriteFile(filepath.Join(dir, domain.ReviewDenialFileName(review.ID, "1")), []byte(denial.Line()), 0o600); err != nil {
				t.Fatal(err)
			}
			if verdict {
				if _, err := s.store.TransitionReviewRun(ctx, run.ID, []domain.ReviewRunStatus{domain.ReviewRunRunning}, domain.ReviewRunCompleted, domain.ReviewRunPatch{Verdict: domain.VerdictApproved}); err != nil {
					t.Fatal(err)
				}
			}
			for _, state := range []domain.ActivityState{domain.ActivityActive, domain.ActivityIdle} {
				if _, err := s.store.UpdateReviewActivity(ctx, review.ID, state, "", review.ReviewerLaunchID); err != nil {
					t.Fatal(err)
				}
				if err := s.ObserveReviewActivity(ctx, s.review(t), review.ReviewerLaunchID, state); err != nil {
					t.Fatal(err)
				}
			}
			s.wait(t, 30*time.Minute)

			got := s.run(t, run.ID)
			want := domain.ReviewRunFailed
			if verdict {
				want = domain.ReviewRunCompleted
			}
			if got.Status != want || got.DeniedCommandCount != 1 {
				t.Fatalf("run = %s with %d denials, want %s with 1", got.Status, got.DeniedCommandCount, want)
			}
			spawned := launcher.spawnCount
			if _, err := s.TriggerWithOptions(ctx, s.worker.ID, TriggerOptions{Rerun: true}); err != nil {
				t.Fatal(err)
			}
			if replaced := launcher.spawnCount > spawned; replaced == verdict {
				t.Fatalf("reviewer replaced = %v after verdict = %v", replaced, verdict)
			}
		})
	}
}
