package sessionmanager_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/workerqueue"
	sessionmanager "github.com/aoagents/agent-orchestrator/backend/internal/session_manager"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

type queueProjects struct{ store *sqlite.Store }

func (p queueProjects) ProjectConfig(ctx context.Context, id domain.ProjectID) (domain.ProjectConfig, bool, error) {
	rec, ok, err := p.store.GetProject(ctx, string(id))
	return rec.Config, ok, err
}

type planHarness struct {
	sessionmanager.StartHarness
	sessions *sessionsvc.Service
	// launch launches the one plan as a worker; status is what the plan shows.
	launch    func(requestID string) planning.LaunchResult
	tryLaunch func(requestID string) (planning.LaunchResult, error)
	status    func() string
	// beforeClose is what happens just before a launch closes a dead session.
	beforeClose *func()
}

// betweenLookAndClose runs then after planning has seen no agent and before the
// session is closed.
type betweenLookAndClose struct {
	*sessionsvc.Service
	then *func()
}

func (b betweenLookAndClose) KillIfIdle(ctx context.Context, id domain.SessionID) (bool, error) {
	if then := *b.then; then != nil {
		then()
	}
	return b.Service.KillIfIdle(ctx, id)
}

func newPlanHarness(t *testing.T) planHarness {
	t.Helper()
	ctx := context.Background()
	h := sessionmanager.NewStartHarness(t)
	sessions := sessionsvc.NewWithDeps(sessionsvc.Deps{Manager: h.Manager, Store: h.Store, DataDir: h.DataDir})
	plans := planning.New(planning.Deps{Store: h.Store, Sessions: sessions, DataDir: h.DataDir, Logger: slog.New(slog.DiscardHandler)})
	queue := workerqueue.New(workerqueue.Deps{
		Store: h.Store, Sessions: sessions, Projects: queueProjects{h.Store}, ClientRequests: h.Store,
		Log: slog.New(slog.DiscardHandler),
	})
	beforeClose := new(func())
	launcher := planning.NewLauncher(plans, planning.LaunchDeps{
		Store: h.Store, Sessions: betweenLookAndClose{sessions, beforeClose}, Queue: queue,
	})
	sessions.SetPlanningChats(plans)

	idea, err := plans.CreateIdea(ctx, h.Project, planning.IdeaInput{Title: "Alpha", Body: "alpha", Locale: "es"}, planning.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	issue := domain.PlanningIssue{Provider: "github", Repo: "o/r", Number: 7, URL: "https://github.com/o/r/issues/7"}
	if err := h.Store.SetPlanningIdeaIssue(ctx, idea.ID, issue, idea.CreatedAt); err != nil {
		t.Fatal(err)
	}
	tryLaunch := func(requestID string) (planning.LaunchResult, error) {
		return launcher.Launch(ctx, h.Project, planning.LaunchInput{
			IdeaIDs: []string{idea.ID}, RequestID: requestID, Target: domain.PlanningTargetWorker,
		})
	}
	launch := func(requestID string) planning.LaunchResult {
		t.Helper()
		out, err := tryLaunch(requestID)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	status := func() string {
		t.Helper()
		view, err := plans.Idea(ctx, idea.ID)
		if err != nil {
			t.Fatal(err)
		}
		return view.Status
	}

	return planHarness{StartHarness: h, beforeClose: beforeClose, sessions: sessions, launch: launch, tryLaunch: tryLaunch, status: status}
}

// A worker launched from a plan fails to start, is closed and is restored: its
// plan is running again and launching it leaves that session alone.
func TestRestoringAFailedPlanWorkerKeepsItsSession(t *testing.T) {
	ctx := context.Background()
	h := newPlanHarness(t)
	sessions, launch, status := h.sessions, h.launch, h.status

	h.RejectTurns.Store(true)
	session := launch("r1").SessionID
	rec, _, err := h.Store.GetSession(ctx, session)
	if err != nil || rec.ProvisionState != domain.SessionProvisionFailed {
		t.Fatalf("start = %q, %v; want failed", rec.ProvisionState, err)
	}
	if _, err := sessions.Kill(ctx, session); err != nil {
		t.Fatal(err)
	}
	h.RejectTurns.Store(false)
	if _, err := sessions.Restore(ctx, session); err != nil {
		t.Fatal(err)
	}

	if got := status(); got != "running" {
		t.Fatalf("status after restoring = %q, want running", got)
	}
	if got := launch("r2").SessionID; got != session {
		t.Fatalf("launching again gave %q, want the restored %q", got, session)
	}
	rec, _, err = h.Store.GetSession(ctx, session)
	if err != nil || rec.IsTerminated || rec.ProvisionState != domain.SessionProvisionReady {
		t.Fatalf("restored = terminated %v, %q, %v", rec.IsTerminated, rec.ProvisionState, err)
	}
}

// A start that really failed leaves no controller behind, so launching again
// replaces it.
func TestAFailedPlanStartIsReplaced(t *testing.T) {
	h := newPlanHarness(t)
	h.RejectTurns.Store(true)
	failed := h.launch("r1").SessionID
	if h.Chat.HasLiveChatController(failed) {
		t.Fatal("a failed start kept its controller")
	}
	h.RejectTurns.Store(false)
	if got := h.launch("r2").SessionID; got == failed {
		t.Fatalf("launching again gave the failed %q", got)
	}
}

// The first turn fails, the agent cannot be resumed and the worker is moved to
// another one: launching again must return that same live session.
func TestSwitchingTheAgentOfAFailedPlanWorkerKeepsItsSession(t *testing.T) {
	ctx := context.Background()
	h := newPlanHarness(t)
	h.RejectTurns.Store(true)
	session := h.launch("r1").SessionID
	h.RejectTurns.Store(false)
	h.RefuseResume.Store(true)

	if err := h.Chat.SwitchProvider(ctx, session, domain.ProviderSwitchRequest{TargetHarness: domain.HarnessClaudeCode}); err != nil {
		t.Fatalf("switch agent: %v", err)
	}

	if got := h.status(); got != "running" {
		t.Fatalf("status after switching = %q, want running", got)
	}
	if got := h.launch("r2").SessionID; got != session {
		t.Fatalf("launching again gave %q, want %q", got, session)
	}
	rec, _, err := h.Store.GetSession(ctx, session)
	if err != nil || rec.IsTerminated || rec.Harness != domain.HarnessClaudeCode || rec.ProvisionState != domain.SessionProvisionReady {
		t.Fatalf("switched = %+v, %v", rec, err)
	}
	if !h.Chat.HasLiveChatController(session) {
		t.Fatal("the switched agent was stopped")
	}
}

// failedStart is a plan's worker whose start failed in one of the two shapes a
// retry meets: with no controller, or with one still attached.
func failedStart(t *testing.T, h planHarness, attached bool) domain.SessionID {
	t.Helper()
	h.FailDrain.Store(!attached)
	session := h.launch("r1").SessionID
	if attached {
		h.FinishTurn()
		waitFor(t, func() bool {
			busy, err := h.Chat.HasLiveWork(context.Background(), session)
			return err == nil && !busy
		})
		if _, err := h.Store.SetSessionProvisionState(context.Background(), session, domain.SessionProvisionFailed, "start failed", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if got := h.Chat.HasLiveChatController(session); got != attached {
		t.Fatalf("controller attached = %v, want %v", got, attached)
	}
	return session
}

func provisionState(t *testing.T, h planHarness, id domain.SessionID) domain.SessionProvisionState {
	t.Helper()
	rec, _, err := h.Store.GetSession(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return rec.ProvisionState
}

func queuedTurns(t *testing.T, h planHarness, id domain.SessionID) int {
	t.Helper()
	conversation, err := h.Store.ConversationForSession(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := h.Store.LoadConversationSnapshot(context.Background(), conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, turn := range snapshot.Turns {
		if turn.State == domain.TurnStateQueued {
			n++
		}
	}
	return n
}

func TestARetryThatCannotDeliverClosesItsController(t *testing.T) {
	ctx := context.Background()
	for name, attached := range map[string]bool{"resumed for the retry": false, "already attached": true} {
		t.Run(name, func(t *testing.T) {
			failedRetry := func(t *testing.T) (planHarness, domain.SessionID) {
				h := newPlanHarness(t)
				session := failedStart(t, h, attached)
				queued := queuedTurns(t, h, session)
				h.FailDrain.Store(true)
				if _, err := h.sessions.ResumeAgent(ctx, session); err == nil {
					t.Fatal("retry succeeded with a delivery that fails")
				}
				if h.Chat.HasLiveChatController(session) || provisionState(t, h, session) != domain.SessionProvisionFailed {
					t.Fatalf("after the retry: attached = %v, %q", h.Chat.HasLiveChatController(session), provisionState(t, h, session))
				}
				if got := queuedTurns(t, h, session); got != queued {
					t.Fatalf("queued = %d, want the %d still there", got, queued)
				}
				h.FailDrain.Store(false)
				return h, session
			}
			t.Run("launching again replaces it", func(t *testing.T) {
				h, session := failedRetry(t)
				if got := h.launch("r2").SessionID; got == session {
					t.Fatalf("launching again gave the failed %q", got)
				}
			})
			t.Run("retrying works", func(t *testing.T) {
				h, session := failedRetry(t)
				if _, err := h.sessions.ResumeAgent(ctx, session); err != nil {
					t.Fatal(err)
				}
				if provisionState(t, h, session) != domain.SessionProvisionReady || queuedTurns(t, h, session) != 0 {
					t.Fatalf("retried = %q, queued %d", provisionState(t, h, session), queuedTurns(t, h, session))
				}
			})
		})
	}
}

// The brief was delivered, so the agent is working even if that was not saved.
func TestARetryThatCannotSaveReadyKeepsItsController(t *testing.T) {
	ctx := context.Background()
	for name, attached := range map[string]bool{"resumed for the retry": false, "already attached": true} {
		t.Run(name, func(t *testing.T) {
			h := newPlanHarness(t)
			session := failedStart(t, h, attached)
			h.FailDrain.Store(false)
			h.FailReady.Store(true)
			if _, err := h.sessions.ResumeAgent(ctx, session); err == nil {
				t.Fatal("retry succeeded with a write that fails")
			}
			if !h.Chat.HasLiveChatController(session) || provisionState(t, h, session) != domain.SessionProvisionFailed {
				t.Fatalf("after the retry: attached = %v, %q", h.Chat.HasLiveChatController(session), provisionState(t, h, session))
			}
			if got := h.launch("r2").SessionID; got != session {
				t.Fatalf("launching again gave %q, want %q", got, session)
			}
		})
	}
}

func waitFor(t *testing.T, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
	}
}

// The switch lands after the last look and finishes before the close.
func TestAnAgentSwitchedInJustBeforeTheCloseIsKept(t *testing.T) {
	ctx := context.Background()
	h := newPlanHarness(t)
	session := failedStart(t, h, false)
	h.FailDrain.Store(false)
	h.RefuseResume.Store(true)
	*h.beforeClose = func() {
		*h.beforeClose = nil
		if err := h.Chat.SwitchProvider(ctx, session, domain.ProviderSwitchRequest{TargetHarness: domain.HarnessClaudeCode}); err != nil {
			t.Fatalf("switch agent: %v", err)
		}
	}

	if got := h.launch("r2").SessionID; got != session {
		t.Fatalf("launching again gave %q, want %q", got, session)
	}
	all, err := h.Store.ListSessions(ctx, h.Project)
	if err != nil || len(all) != 1 || all[0].IsTerminated {
		t.Fatalf("sessions = %+v, %v; want only the switched one", all, err)
	}
	if !h.Chat.HasLiveChatController(session) {
		t.Fatal("the switched agent was stopped")
	}
}

// Closing a dead session and handing it to another agent exclude each other, in
// either order.
func TestClosingAFailedPlanWorkerAndSwitchingItsAgentExcludeEachOther(t *testing.T) {
	ctx := context.Background()
	t.Run("the switch is under way", func(t *testing.T) {
		h := newPlanHarness(t)
		session := failedStart(t, h, false)
		entered, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		go func() {
			done <- h.Manager.LaunchColdChatSwitch(ctx, session, domain.HarnessClaudeCode,
				func(context.Context, sessionmanager.ChatStart) error {
					close(entered)
					<-release
					return errors.New("target did not start")
				})
		}()
		<-entered
		_, err := h.tryLaunch("r2")
		close(release)
		<-done
		var apiErr *apierr.Error
		if !errors.As(err, &apiErr) || apiErr.Code != "PLANNING_FAILED_SESSION_OPEN" {
			t.Fatalf("launch during the switch = %v", err)
		}
		all, err := h.Store.ListSessions(ctx, h.Project)
		if err != nil || len(all) != 1 || all[0].IsTerminated {
			t.Fatalf("sessions = %+v, %v; want only the first, still open", all, err)
		}
		// Nothing recorded or admitted for the refused request.
		launches, err := h.Store.ListPlanningProjectLaunches(ctx, h.Project)
		if err != nil || len(launches) != 1 || launches[0].RequestID != "r1" {
			t.Fatalf("launches = %+v, %v; want only the first", launches, err)
		}
		queued, err := h.Store.ListQueuedSpawns(ctx, h.Project)
		if err != nil || len(queued) != 0 {
			t.Fatalf("queue = %+v, %v; want empty", queued, err)
		}
	})
	t.Run("the session was closed first", func(t *testing.T) {
		h := newPlanHarness(t)
		session := failedStart(t, h, false)
		h.FailDrain.Store(false)
		h.launch("r2")
		err := h.Manager.LaunchColdChatSwitch(ctx, session, domain.HarnessClaudeCode,
			func(context.Context, sessionmanager.ChatStart) error {
				t.Fatal("started an agent on a closed session")
				return nil
			})
		if !errors.Is(err, sessionmanager.ErrTerminated) {
			t.Fatalf("switch after the close = %v", err)
		}
	})
}
