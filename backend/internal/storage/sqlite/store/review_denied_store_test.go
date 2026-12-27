package store_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

func denialFixture(t *testing.T, s *sqlite.Store) domain.SessionRecord {
	t.Helper()
	ctx := context.Background()
	seedProject(t, s, "mer")
	rec, err := s.CreateSession(ctx, sampleRecord("mer"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := s.UpsertReview(ctx, domain.Review{ID: "rev-1", SessionID: rec.ID, ProjectID: rec.ProjectID, Harness: domain.ReviewerCodex, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	return rec
}

// startPass inserts a queued pass and starts it under launchID, as a trigger does.
func startPass(t *testing.T, s *sqlite.Store, session domain.SessionID, id, launchID string) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	if err := s.InsertReviewRun(ctx, domain.ReviewRun{ID: id, ReviewID: "rev-1", SessionID: session, Harness: domain.ReviewerCodex, PRURL: "https://example/pr/" + id, TargetSHA: "sha1", Status: domain.ReviewRunQueued, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	move(t, s, id, domain.ReviewRunQueued, domain.ReviewRunLaunching, domain.ReviewRunPatch{LaunchID: launchID, LaunchingAt: &now})
	move(t, s, id, domain.ReviewRunLaunching, domain.ReviewRunRunning, domain.ReviewRunPatch{StartedAt: &now})
}

func move(t *testing.T, s *sqlite.Store, id string, from, to domain.ReviewRunStatus, patch domain.ReviewRunPatch) {
	t.Helper()
	if ok, err := s.TransitionReviewRun(context.Background(), id, []domain.ReviewRunStatus{from}, to, patch); err != nil || !ok {
		t.Fatalf("move %s to %s: ok=%v err=%v", id, to, ok, err)
	}
}

func fail(t *testing.T, s *sqlite.Store, id string) domain.ReviewRun {
	t.Helper()
	move(t, s, id, domain.ReviewRunRunning, domain.ReviewRunFailed, domain.ReviewRunPatch{FailureReason: domain.ReviewFailureTurnEndedWithoutSubmit})
	run, ok, err := s.GetReviewRun(context.Background(), id)
	if err != nil || !ok {
		t.Fatalf("get %s: ok=%v err=%v", id, ok, err)
	}
	return run
}

func TestQueuedReviewDenialsAreStoredBeforeThePassEnds(t *testing.T) {
	s := newTestStore(t)
	rec := denialFixture(t, s)
	startPass(t, s, rec.ID, "run-1", "launch-1")

	s.QueueReviewDenial("rev-1", "git push")
	s.QueueReviewDenial("rev-1", "git push s3cr3t")
	labels := []string{"git log", "git add", "git fetch", "git tag", "git rm", "git mv", "git init", "git grep", "git stash", "git reset", "git clean", "git merge", "git pull", "git rebase"}
	for i := range 200 {
		s.QueueReviewDenial("rev-1", labels[i%len(labels)])
	}
	got := fail(t, s, "run-1")

	if got.DeniedCommandCount != 202 {
		t.Errorf("count = %d, want 202", got.DeniedCommandCount)
	}
	if len(got.DeniedCommands) != domain.MaxReviewDeniedLabels || !slices.Equal(got.DeniedCommands[:3], []string{"git push", "other", "git log"}) {
		t.Errorf("labels = %q", got.DeniedCommands)
	}
	if encoded, _ := json.Marshal(got); strings.Contains(string(encoded), "s3cr3t") {
		t.Errorf("run keeps command text: %s", encoded)
	}
}

func TestLateReviewDenialIsNotAddedToAnotherPass(t *testing.T) {
	s := newTestStore(t)
	rec := denialFixture(t, s)
	startPass(t, s, rec.ID, "run-1", "launch-1")
	fail(t, s, "run-1")

	s.QueueReviewDenial("rev-1", "curl") // arrives with no pass active
	startPass(t, s, rec.ID, "run-2", "launch-1")
	if got := fail(t, s, "run-2"); got.DeniedCommandCount != 0 || got.DeniedCommands == nil || len(got.DeniedCommands) != 0 {
		t.Fatalf("next pass = %d %#v, want none", got.DeniedCommandCount, got.DeniedCommands)
	}
	if first, _, err := s.GetReviewRun(context.Background(), "run-1"); err != nil || first.DeniedCommandCount != 0 {
		t.Fatalf("finished pass changed: %+v %v", first, err)
	}
}

// The terminal hook writes denials to a file in the data directory; they are on
// their pass before anything moves it.
func TestSpooledReviewDenialsAreStoredBeforeThePassEnds(t *testing.T) {
	dir := t.TempDir()
	s, err := sqlite.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	rec := denialFixture(t, s)
	before := time.Now().Add(-time.Hour)
	startPass(t, s, rec.ID, "run-1", "launch-1")

	path := domain.ReviewDenialPath(dir, "rev-1")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	lines := ""
	for _, d := range []domain.ReviewDenial{
		{At: before, LaunchID: "launch-1", Label: "wget"}, // from before this pass
		{At: time.Now(), LaunchID: "old-launch", Label: "curl"},
		{At: time.Now(), LaunchID: "launch-1", Label: "git push"},
	} {
		lines += d.Line()
	}
	if err := os.WriteFile(path, []byte(lines+"garbage\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := fail(t, s, "run-1")
	if got.DeniedCommandCount != 1 || !slices.Equal(got.DeniedCommands, []string{"git push"}) {
		t.Fatalf("run = %d %q, want only this pass's git push", got.DeniedCommandCount, got.DeniedCommands)
	}
	if left, _ := os.ReadDir(filepath.Dir(path)); len(left) != 0 {
		t.Fatalf("spool not consumed: %v", left)
	}
}

func TestChatTurnEndKeepsTheDenialJustBeforeIt(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	rec := denialFixture(t, s)
	now := time.Now().UTC().Truncate(time.Second)
	conversation, err := s.CreateReviewConversation(ctx, "denial-conversation", "rev-1", rec.ProjectID, rec.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.ClaimReviewChatController(ctx, "rev-1", "provider", "generation", now); err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
	if err := s.InsertReviewRun(ctx, domain.ReviewRun{ID: "run-1", ReviewID: "rev-1", SessionID: rec.ID, Harness: domain.ReviewerCodex, BatchID: "batch-1", Status: domain.ReviewRunRunning, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.AppendReviewUserMessage(ctx, conversation.ID, rec.ID, "rev-1", "generation", domain.ConversationMessage{ID: "m", ClientMessageID: "review-batch:batch-1", Text: "Review", Origin: domain.MessageOriginDaemon}, "turn", now); err != nil || !ok {
		t.Fatalf("append: %v %v", ok, err)
	}
	if err := s.BindTurnToProvider(ctx, "turn", "provider-turn", now); err != nil {
		t.Fatal(err)
	}

	s.QueueReviewDenial("rev-1", "git push")
	if err := s.SettleTurn(ctx, conversation.ID, "provider-turn", domain.TurnStateCompleted, "", now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	got, _, err := s.GetReviewRun(ctx, "run-1")
	if err != nil || got.Status != domain.ReviewRunFailed || got.DeniedCommandCount != 1 {
		t.Fatalf("run = %s with %d denials, err=%v", got.Status, got.DeniedCommandCount, err)
	}
}
