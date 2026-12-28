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
	record := sampleRecord("mer")
	record.Mode = domain.SessionModeChat // so it can also hold an ordinary Chat turn
	rec, err := s.CreateSession(ctx, record)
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

// chatPass starts a pass served by a reviewer Chat, with its turn running.
func chatPass(t *testing.T, s *sqlite.Store, rec domain.SessionRecord, now time.Time) domain.ConversationRecord {
	t.Helper()
	ctx := context.Background()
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
	return conversation
}

// Every write that takes a pass out of launching or running stores the denial
// that came just before it.
func TestEndingAPassStoresTheDenialJustBeforeIt(t *testing.T) {
	ctx := context.Background()
	running := []domain.ReviewRunStatus{domain.ReviewRunRunning}
	failed := domain.ReviewRunPatch{FailureReason: domain.ReviewFailureTurnEndedWithoutSubmit}
	terminal := func(end func(*sqlite.Store, domain.SessionID) error) func(*testing.T, *sqlite.Store, domain.SessionRecord) {
		return func(t *testing.T, s *sqlite.Store, rec domain.SessionRecord) {
			startPass(t, s, rec.ID, "run-1", "launch-1")
			s.QueueReviewDenial("rev-1", "git push")
			if err := end(s, rec.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	chat := func(end func(*sqlite.Store, domain.SessionRecord, domain.ConversationRecord, time.Time) error) func(*testing.T, *sqlite.Store, domain.SessionRecord) {
		return func(t *testing.T, s *sqlite.Store, rec domain.SessionRecord) {
			now := time.Now().UTC().Truncate(time.Second)
			conversation := chatPass(t, s, rec, now)
			s.QueueReviewDenial("rev-1", "git push")
			if err := end(s, rec, conversation, now.Add(time.Second)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, run := range map[string]func(*testing.T, *sqlite.Store, domain.SessionRecord){
		"one run": terminal(func(s *sqlite.Store, _ domain.SessionID) error {
			_, err := s.TransitionReviewRun(ctx, "run-1", running, domain.ReviewRunFailed, failed)
			return err
		}),
		"by session": terminal(func(s *sqlite.Store, session domain.SessionID) error {
			_, err := s.TransitionReviewRunsBySession(ctx, session, nil, running, domain.ReviewRunFailed, failed)
			return err
		}),
		"older head": terminal(func(s *sqlite.Store, session domain.SessionID) error {
			_, err := s.TransitionReviewRunsForOlderSHA(ctx, session, "https://example/pr/run-1", "sha2", running, domain.ReviewRunFailed, failed)
			return err
		}),
		"chat turn": chat(func(s *sqlite.Store, _ domain.SessionRecord, c domain.ConversationRecord, now time.Time) error {
			return s.SettleTurn(ctx, c.ID, "provider-turn", domain.TurnStateCompleted, "", now)
		}),
		"projected chat turn": chat(func(s *sqlite.Store, rec domain.SessionRecord, c domain.ConversationRecord, now time.Time) error {
			_, err := s.ProjectReviewProviderEvent(ctx, c.ID, rec.ID, "rev-1", "generation", "event-1", "turn.completed", "{}", now,
				func(ctx context.Context) error {
					return s.SettleTurn(ctx, c.ID, "provider-turn", domain.TurnStateCompleted, "", now)
				})
			return err
		}),
	} {
		t.Run(name, func(t *testing.T) {
			s := newTestStore(t)
			run(t, s, denialFixture(t, s))
			got, _, err := s.GetReviewRun(ctx, "run-1")
			if err != nil || got.Status != domain.ReviewRunFailed || got.DeniedCommandCount != 1 {
				t.Fatalf("run = %s with %d denials, err=%v", got.Status, got.DeniedCommandCount, err)
			}
		})
	}
}

// A write that cannot end a pass neither reads the denial files nor empties the
// queue, so it pays nothing for them.
func TestOtherWritesLeaveReviewDenialsPending(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := sqlite.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	rec := denialFixture(t, s)
	startPass(t, s, rec.ID, "run-1", "launch-1")
	s.QueueReviewDenial("rev-1", "git push")
	path := domain.ReviewDenialPath(dir, "rev-1")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	line := domain.ReviewDenial{At: time.Now(), LaunchID: "launch-1", Label: "curl"}.Line()
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}

	// An ordinary Chat turn takes the same settle path as a reviewer's.
	now := time.Now().UTC()
	conversation, err := s.CreateConversation(ctx, "worker-conversation", domain.ConversationScopeSession, rec.ProjectID, rec.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ClaimChatControllerGeneration(ctx, rec.ID, "worker-generation"); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.AppendUserMessage(ctx, conversation.ID, rec.ID, "worker-generation", domain.ConversationMessage{ID: "wm", ClientMessageID: "c", Text: "Hi", Origin: domain.MessageOriginHuman}, "worker-turn", now); err != nil || !ok {
		t.Fatalf("append: %v %v", ok, err)
	}
	if err := s.BindTurnToProvider(ctx, "worker-turn", "worker-provider-turn", now); err != nil {
		t.Fatal(err)
	}
	if err := s.SettleTurn(ctx, conversation.ID, "worker-provider-turn", domain.TurnStateCompleted, "", now); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("denial file was read: %v", err)
	}
	if run, _, err := s.GetReviewRun(ctx, "run-1"); err != nil || run.DeniedCommandCount != 0 {
		t.Fatalf("queue was drained: %d denials, err=%v", run.DeniedCommandCount, err)
	}
	if got := fail(t, s, "run-1"); got.DeniedCommandCount != 2 {
		t.Fatalf("pending denials = %d, want 2", got.DeniedCommandCount)
	}
}

func TestCloseStoresQueuedReviewDenials(t *testing.T) {
	dir := t.TempDir()
	s, err := sqlite.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	rec := denialFixture(t, s)
	startPass(t, s, rec.ID, "run-1", "launch-1")
	s.QueueReviewDenial("rev-1", "git push")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := sqlite.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	if run, _, err := reopened.GetReviewRun(context.Background(), "run-1"); err != nil || run.DeniedCommandCount != 1 {
		t.Fatalf("after close = %d denials, err=%v", run.DeniedCommandCount, err)
	}
}
