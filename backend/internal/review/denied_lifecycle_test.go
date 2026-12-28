package review

import (
	"context"
	"errors"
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

// A new head supersedes the running pass while its terminal reviewer is still
// working on it. What that reviewer is denied before the new task reaches it
// says nothing about the new pass, even when delivering the task then fails.
func TestDenialBeforeTheNewTaskArrivesCostsNothing(t *testing.T) {
	ctx := context.Background()
	launcher := &fakeLauncher{alive: true, handle: "review-mer-1", agentSessionID: "conversation-1", reportsActivity: true}
	s := newLifecycleEngine(t, launcher)
	s.trigger(t)
	review := s.review(t)
	dir := t.TempDir()
	s.store.SetReviewDenialDir(dir)
	s.prs = prAt("sha2")
	var next string
	launcher.notifyErr = errors.New("send failed")
	launcher.onNotify = func(string, LaunchSpec) {
		runs, err := s.store.ListReviewRunsBySession(ctx, s.worker.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, run := range runs {
			if run.TargetSHA == "sha2" {
				next = run.ID
			}
		}
		*s.now = s.now.Add(time.Second)
		denial := domain.ReviewDenial{At: *s.now, LaunchID: review.ReviewerLaunchID, Label: "git push"}
		if err := os.WriteFile(filepath.Join(dir, domain.ReviewDenialFileName(review.ID, "1")), []byte(denial.Line()), 0o600); err != nil {
			t.Fatal(err)
		}
		*s.now = s.now.Add(time.Second)
	}
	if _, err := s.TriggerWithOptions(ctx, s.worker.ID, TriggerOptions{}); err == nil {
		t.Fatal("want the delivery to fail")
	}
	if got := s.run(t, next); got.Status != domain.ReviewRunFailed || got.DeniedCommandCount != 0 {
		t.Fatalf("new pass = %s with %d denials, want failed with none", got.Status, got.DeniedCommandCount)
	}

	launcher.notifyErr, launcher.onNotify, launcher.notified = nil, nil, false
	spawned := launcher.spawnCount
	if _, err := s.TriggerWithOptions(ctx, s.worker.ID, TriggerOptions{Rerun: true}); err != nil {
		t.Fatal(err)
	}
	if launcher.spawnCount != spawned || !launcher.notified || launcher.gotSpec.AgentSessionID != "conversation-1" {
		t.Fatalf("conversation not kept: spawns %d -> %d, spec %+v", spawned, launcher.spawnCount, launcher.gotSpec)
	}
}
