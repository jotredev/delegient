package store_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
	chatPass(t, s, rec, time.Now().UTC())

	s.QueueReviewDenial("rev-1", "", "git push")
	s.QueueReviewDenial("rev-1", "", "git push s3cr3t")
	labels := []string{"git log", "git add", "git fetch", "git tag", "git rm", "git mv", "git init", "git grep", "git stash", "git reset", "git clean", "git merge", "git pull", "git rebase"}
	for i := range 200 {
		s.QueueReviewDenial("rev-1", "", labels[i%len(labels)])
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

	s.QueueReviewDenial("rev-1", "", "curl") // arrives with no pass active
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

	for i, d := range []domain.ReviewDenial{
		{At: before, LaunchID: "launch-1", Label: "wget"}, // from before this pass
		{At: time.Now(), LaunchID: "old-launch", Label: "curl"},
		{At: time.Now(), LaunchID: "launch-1", Label: "git push"},
	} {
		publish(t, dir, "rev-1", strconv.Itoa(i), d.Line())
	}
	publish(t, dir, "rev-1", "junk", "garbage\n")
	// A hook still writing: not published, so neither read nor removed.
	partial := filepath.Join(domain.ReviewDenialDir(dir), ".tmp-9")
	if err := os.WriteFile(partial, []byte(domain.ReviewDenial{At: time.Now(), LaunchID: "launch-1", Label: "rm"}.Line()), 0o600); err != nil {
		t.Fatal(err)
	}

	got := fail(t, s, "run-1")
	if got.DeniedCommandCount != 1 || !slices.Equal(got.DeniedCommands, []string{"git push"}) {
		t.Fatalf("run = %d %q, want only this pass's git push", got.DeniedCommandCount, got.DeniedCommands)
	}
	if left, _ := os.ReadDir(domain.ReviewDenialDir(dir)); len(left) != 1 || left[0].Name() != ".tmp-9" {
		t.Fatalf("spool after drain: %v", left)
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
	if err := s.InsertReviewRun(ctx, domain.ReviewRun{ID: "run-1", ReviewID: "rev-1", SessionID: rec.ID, Harness: domain.ReviewerCodex, BatchID: "batch-1", PRURL: "https://example/pr/run-1", TargetSHA: "sha1", Status: domain.ReviewRunRunning, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.AppendReviewUserMessage(ctx, conversation.ID, rec.ID, "rev-1", "generation", domain.ConversationMessage{ID: "m", ClientMessageID: "review-batch:batch-1", Text: "Review", Origin: domain.MessageOriginDaemon}, "turn", now); err != nil || !ok {
		t.Fatalf("append: %v %v", ok, err)
	}
	if err := s.BindTurnToProvider(ctx, "turn", "provider-turn", now); err != nil {
		t.Fatal(err)
	}
	move(t, s, "run-1", domain.ReviewRunRunning, domain.ReviewRunRunning, domain.ReviewRunPatch{StartedAt: &now})
	return conversation
}

// Every write that takes a pass out of launching or running stores the denial
// that came just before it.
func TestEndingAPassStoresTheDenialJustBeforeIt(t *testing.T) {
	ctx := context.Background()
	running := []domain.ReviewRunStatus{domain.ReviewRunRunning}
	failed := domain.ReviewRunPatch{FailureReason: domain.ReviewFailureTurnEndedWithoutSubmit}
	transition := func(end func(*sqlite.Store, domain.SessionID) error) func(*testing.T, *sqlite.Store, domain.SessionRecord) {
		return func(t *testing.T, s *sqlite.Store, rec domain.SessionRecord) {
			chatPass(t, s, rec, time.Now().UTC())
			s.QueueReviewDenial("rev-1", "", "git push")
			if err := end(s, rec.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	chat := func(end func(*sqlite.Store, domain.SessionRecord, domain.ConversationRecord, time.Time) error) func(*testing.T, *sqlite.Store, domain.SessionRecord) {
		return func(t *testing.T, s *sqlite.Store, rec domain.SessionRecord) {
			conversation := chatPass(t, s, rec, time.Now().UTC())
			s.QueueReviewDenial("rev-1", "", "git push")
			if err := end(s, rec, conversation, time.Now().UTC()); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, run := range map[string]func(*testing.T, *sqlite.Store, domain.SessionRecord){
		"one run": transition(func(s *sqlite.Store, _ domain.SessionID) error {
			_, err := s.TransitionReviewRun(ctx, "run-1", running, domain.ReviewRunFailed, failed)
			return err
		}),
		"by session": transition(func(s *sqlite.Store, session domain.SessionID) error {
			_, err := s.TransitionReviewRunsBySession(ctx, session, nil, running, domain.ReviewRunFailed, failed)
			return err
		}),
		"older head": transition(func(s *sqlite.Store, session domain.SessionID) error {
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
	chatPass(t, s, rec, time.Now().UTC())
	s.QueueReviewDenial("rev-1", "", "git push")
	path := publish(t, dir, "rev-1", "1", domain.ReviewDenial{At: time.Now(), Label: "curl"}.Line())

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
	chatPass(t, s, rec, time.Now().UTC())
	s.QueueReviewDenial("rev-1", "", "git push")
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

// publish writes a terminal denial file the way the reviewer hook leaves it.
func publish(t *testing.T, dataDir, reviewID, unique, content string) string {
	t.Helper()
	path := filepath.Join(domain.ReviewDenialDir(dataDir), domain.ReviewDenialFileName(reviewID, unique))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A batch queued behind the executing turn is already marked running, and a
// replaced controller can still report while its successor launches.
func TestChatDenialCountsOnlyForTheExecutingTurnOfItsLaunch(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	rec := denialFixture(t, s)
	now := time.Now().UTC()
	conversation := chatPass(t, s, rec, now)
	if err := s.InsertReviewRun(ctx, domain.ReviewRun{ID: "run-2", ReviewID: "rev-1", SessionID: rec.ID, Harness: domain.ReviewerCodex, BatchID: "batch-2", PRURL: "https://example/pr/run-2", TargetSHA: "sha1", Status: domain.ReviewRunRunning, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.AppendReviewUserMessage(ctx, conversation.ID, rec.ID, "rev-1", "generation", domain.ConversationMessage{ID: "m2", ClientMessageID: "review-batch:batch-2", Text: "Review", Origin: domain.MessageOriginDaemon}, "turn-2", now.Add(time.Millisecond)); err != nil || !ok {
		t.Fatalf("append: %v %v", ok, err)
	}
	for _, id := range []string{"run-1", "run-2"} {
		move(t, s, id, domain.ReviewRunRunning, domain.ReviewRunRunning, domain.ReviewRunPatch{LaunchID: "launch-2"})
	}

	s.QueueReviewDenial("rev-1", "launch-1", "curl") // the replaced controller
	s.QueueReviewDenial("rev-1", "launch-2", "git push")

	if _, err := s.TransitionReviewRunsBySession(ctx, rec.ID, nil, []domain.ReviewRunStatus{domain.ReviewRunRunning}, domain.ReviewRunFailed, domain.ReviewRunPatch{}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string][]string{"run-1": {"git push"}, "run-2": {}} {
		if run, _, err := s.GetReviewRun(ctx, id); err != nil || !slices.Equal(run.DeniedCommands, want) || run.DeniedCommandCount != len(want) {
			t.Errorf("%s = %d %q, want %q (err=%v)", id, run.DeniedCommandCount, run.DeniedCommands, want, err)
		}
	}
}

// A caller that gives up while draining leaves the denials for the next one.
func TestCancelledWriteKeepsReviewDenialsPending(t *testing.T) {
	dir := t.TempDir()
	s, err := sqlite.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	rec := denialFixture(t, s)
	chatPass(t, s, rec, time.Now().UTC())
	s.QueueReviewDenial("rev-1", "", "git push")
	publish(t, dir, "rev-1", "1", domain.ReviewDenial{At: time.Now(), Label: "curl"}.Line())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.TransitionReviewRun(ctx, "run-1", []domain.ReviewRunStatus{domain.ReviewRunRunning}, domain.ReviewRunFailed, domain.ReviewRunPatch{}); err == nil {
		t.Fatal("want the cancelled write to fail")
	}
	if got := fail(t, s, "run-1"); got.DeniedCommandCount != 2 {
		t.Fatalf("denials = %d, want both kept", got.DeniedCommandCount)
	}
}

// A terminal reviewer works through its batches oldest first, though a relaunch
// stamps the passes it restarts later than the ones it adds.
func TestTerminalDenialCountsOnlyForTheOldestActiveBatch(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := sqlite.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	rec := denialFixture(t, s)
	created := time.Now().UTC().Add(-time.Minute)
	for i, id := range []string{"run-a", "run-b"} {
		if err := s.InsertReviewRun(ctx, domain.ReviewRun{ID: id, ReviewID: "rev-1", SessionID: rec.ID, Harness: domain.ReviewerCodex, BatchID: "batch-" + id, PRURL: "https://example/pr/" + id, TargetSHA: "sha1", Status: domain.ReviewRunQueued, CreatedAt: created.Add(time.Duration(i) * time.Second)}); err != nil {
			t.Fatal(err)
		}
	}
	// run-a was already running when a configuration change replaced its
	// reviewer: the new run-b is stamped launching first, then run-a again.
	stamp := func(id string, from domain.ReviewRunStatus, launchID string) {
		now := time.Now().UTC()
		move(t, s, id, from, domain.ReviewRunLaunching, domain.ReviewRunPatch{LaunchID: launchID, LaunchingAt: &now})
	}
	stamp("run-a", domain.ReviewRunQueued, "launch-0")
	move(t, s, "run-a", domain.ReviewRunLaunching, domain.ReviewRunRunning, domain.ReviewRunPatch{})
	stamp("run-b", domain.ReviewRunQueued, "launch-1")
	stamp("run-a", domain.ReviewRunRunning, "launch-1")
	// The task reaches the replacement, the new pass marked first.
	delivered := time.Now().UTC()
	for _, id := range []string{"run-b", "run-a"} {
		move(t, s, id, domain.ReviewRunLaunching, domain.ReviewRunRunning, domain.ReviewRunPatch{StartedAt: &delivered})
	}

	publish(t, dir, "rev-1", "1", domain.ReviewDenial{At: time.Now(), LaunchID: "launch-1", Label: "git push"}.Line())
	move(t, s, "run-a", domain.ReviewRunRunning, domain.ReviewRunCompleted, domain.ReviewRunPatch{Verdict: domain.VerdictApproved})
	publish(t, dir, "rev-1", "2", domain.ReviewDenial{At: time.Now(), LaunchID: "launch-1", Label: "curl"}.Line())
	move(t, s, "run-b", domain.ReviewRunRunning, domain.ReviewRunFailed, domain.ReviewRunPatch{})

	for id, want := range map[string]string{"run-a": "git push", "run-b": "curl"} {
		if run, _, err := s.GetReviewRun(ctx, id); err != nil || run.DeniedCommandCount != 1 || !slices.Equal(run.DeniedCommands, []string{want}) {
			t.Errorf("%s = %d %q, want %q (err=%v)", id, run.DeniedCommandCount, run.DeniedCommands, want, err)
		}
	}
}

// Every write that changes or clears the Chat controller generation stores the
// pending denials first: afterwards their turn can no longer be found.
func TestChangingTheChatGenerationStoresPendingDenials(t *testing.T) {
	ctx := context.Background()
	for name, change := range map[string]func(*sqlite.Store, domain.SessionRecord) error{
		"replaced without a turn end": func(s *sqlite.Store, _ domain.SessionRecord) error {
			return s.SettleReviewChatWork(ctx, "rev-1", time.Now().UTC())
		},
		"claimed by a new controller": func(s *sqlite.Store, _ domain.SessionRecord) error {
			_, err := s.ClaimReviewChatController(ctx, "rev-1", "provider", "generation-2", time.Now().UTC())
			return err
		},
		"switched to terminal and back": func(s *sqlite.Store, _ domain.SessionRecord) error {
			if _, err := s.SetReviewInterfaceMode(ctx, "rev-1", domain.ReviewerInterfaceTUI, time.Now().UTC()); err != nil {
				return err
			}
			_, err := s.SetReviewInterfaceMode(ctx, "rev-1", domain.ReviewerInterfaceChat, time.Now().UTC())
			return err
		},
		"launch state restored": func(s *sqlite.Store, _ domain.SessionRecord) error {
			review, _, err := s.GetReviewByID(ctx, "rev-1")
			if err != nil {
				return err
			}
			review.ControllerGeneration = "restored"
			_, err = s.RestoreReviewLaunchState(ctx, review, time.Now().UTC())
			return err
		},
		"archived": func(s *sqlite.Store, rec domain.SessionRecord) error {
			return s.ArchiveReviewsBySession(ctx, rec.ID, time.Now().UTC())
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newTestStore(t)
			rec := denialFixture(t, s)
			chatPass(t, s, rec, time.Now().UTC())
			s.QueueReviewDenial("rev-1", "", "git push")
			if err := change(s, rec); err != nil {
				t.Fatal(err)
			}
			if got := fail(t, s, "run-1"); got.DeniedCommandCount != 1 {
				t.Fatalf("denials = %d, want 1", got.DeniedCommandCount)
			}
		})
	}
}

// A replacement Chat gets restarted and new batches in one turn, which carries
// only the first batch's id.
func TestChatDenialFollowsTheBatchesSharingItsTurn(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	rec := denialFixture(t, s)
	now := time.Now().UTC()
	conversation := chatPass(t, s, rec, now)
	add := func(id string, age time.Duration) {
		t.Helper()
		if err := s.InsertReviewRun(ctx, domain.ReviewRun{ID: id, ReviewID: "rev-1", SessionID: rec.ID, Harness: domain.ReviewerCodex, BatchID: "batch-" + id, PRURL: "https://example/pr/" + id, TargetSHA: "sha1", Status: domain.ReviewRunRunning, CreatedAt: now.Add(age - time.Second)}); err != nil {
			t.Fatal(err)
		}
	}
	// Both are launched before the turn is requested, as a replacement does.
	add("run-b", time.Millisecond)   // delivered by run-1's turn
	add("run-c", 2*time.Millisecond) // queued on a turn of its own
	if ok, err := s.AppendReviewUserMessage(ctx, conversation.ID, rec.ID, "rev-1", "generation", domain.ConversationMessage{ID: "mc", ClientMessageID: "review-batch:batch-run-c", Text: "Review", Origin: domain.MessageOriginDaemon}, "turn-c", now.Add(time.Second)); err != nil || !ok {
		t.Fatalf("append: %v %v", ok, err)
	}
	move(t, s, "run-1", domain.ReviewRunRunning, domain.ReviewRunCompleted, domain.ReviewRunPatch{Verdict: domain.VerdictApproved})

	s.QueueReviewDenial("rev-1", "", "git push")
	move(t, s, "run-b", domain.ReviewRunRunning, domain.ReviewRunFailed, domain.ReviewRunPatch{})
	// Only run-c is left, and it is still waiting for its turn.
	s.QueueReviewDenial("rev-1", "", "curl")
	move(t, s, "run-c", domain.ReviewRunRunning, domain.ReviewRunFailed, domain.ReviewRunPatch{})

	for id, want := range map[string]int{"run-1": 0, "run-b": 1, "run-c": 0} {
		if run, _, err := s.GetReviewRun(ctx, id); err != nil || run.DeniedCommandCount != want {
			t.Errorf("%s = %d %q, want %d (err=%v)", id, run.DeniedCommandCount, run.DeniedCommands, want, err)
		}
	}
}

// A new head marks its batch launching before the Chat has a turn for it, so
// the executing turn cannot be delivering it.
func TestChatDenialSkipsABatchLaunchedAfterTheExecutingTurn(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	rec := denialFixture(t, s)
	now := time.Now().UTC()
	chatPass(t, s, rec, now)
	if err := s.InsertReviewRun(ctx, domain.ReviewRun{ID: "run-b", ReviewID: "rev-1", SessionID: rec.ID, Harness: domain.ReviewerCodex, BatchID: "batch-b", PRURL: "https://example/pr/run-b", TargetSHA: "sha1", Status: domain.ReviewRunQueued, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	launched := time.Now().UTC()
	move(t, s, "run-b", domain.ReviewRunQueued, domain.ReviewRunLaunching, domain.ReviewRunPatch{LaunchingAt: &launched})
	move(t, s, "run-1", domain.ReviewRunRunning, domain.ReviewRunSuperseded, domain.ReviewRunPatch{})

	s.QueueReviewDenial("rev-1", "", "git push")
	move(t, s, "run-b", domain.ReviewRunLaunching, domain.ReviewRunFailed, domain.ReviewRunPatch{})

	if run, _, err := s.GetReviewRun(ctx, "run-b"); err != nil || run.DeniedCommandCount != 0 {
		t.Fatalf("run-b = %d %q, want none (err=%v)", run.DeniedCommandCount, run.DeniedCommands, err)
	}
}

// A terminal reviewer can only be denied on a pass whose task it has received:
// not while the pass is launching, nor before its latest delivery.
func TestTerminalDenialCountsOnlyAfterTheTaskWasDelivered(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := sqlite.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	rec := denialFixture(t, s)
	start := time.Now().UTC().Add(-time.Minute)
	at := func(seconds int) time.Time { return start.Add(time.Duration(seconds) * time.Second) }
	stamp := func(seconds int) *time.Time { v := at(seconds); return &v }
	deny := func(seconds int, label string) {
		publish(t, dir, "rev-1", strconv.Itoa(seconds), domain.ReviewDenial{At: at(seconds), LaunchID: "launch-1", Label: label}.Line())
	}
	if err := s.InsertReviewRun(ctx, domain.ReviewRun{ID: "run-1", ReviewID: "rev-1", SessionID: rec.ID, Harness: domain.ReviewerCodex, PRURL: "https://example/pr/1", TargetSHA: "sha1", Status: domain.ReviewRunQueued, CreatedAt: start}); err != nil {
		t.Fatal(err)
	}
	move(t, s, "run-1", domain.ReviewRunQueued, domain.ReviewRunLaunching, domain.ReviewRunPatch{LaunchID: "launch-1", LaunchingAt: stamp(0)})
	deny(1, "curl") // still launching
	move(t, s, "run-1", domain.ReviewRunLaunching, domain.ReviewRunRunning, domain.ReviewRunPatch{StartedAt: stamp(10)})
	deny(2, "wget") // stored late, from before the delivery
	deny(10, "git push")
	// Restarted: it counts again only from its new delivery.
	move(t, s, "run-1", domain.ReviewRunRunning, domain.ReviewRunLaunching, domain.ReviewRunPatch{LaunchingAt: stamp(20)})
	deny(21, "rm")
	move(t, s, "run-1", domain.ReviewRunLaunching, domain.ReviewRunRunning, domain.ReviewRunPatch{StartedAt: stamp(30)})
	deny(25, "cp")
	deny(31, "git log")

	got := fail(t, s, "run-1")
	if got.DeniedCommandCount != 2 || !slices.Equal(got.DeniedCommands, []string{"git push", "git log"}) {
		t.Fatalf("run = %d %q, want git push and git log", got.DeniedCommandCount, got.DeniedCommands)
	}
}
