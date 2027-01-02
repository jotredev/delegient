package sessionmanager_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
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
	launch func(requestID string) planning.LaunchResult
	status func() string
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
	launcher := planning.NewLauncher(plans, planning.LaunchDeps{Store: h.Store, Sessions: sessions, Queue: queue})
	sessions.SetPlanningChats(plans)

	idea, err := plans.CreateIdea(ctx, h.Project, planning.IdeaInput{Title: "Alpha", Body: "alpha", Locale: "es"}, planning.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	issue := domain.PlanningIssue{Provider: "github", Repo: "o/r", Number: 7, URL: "https://github.com/o/r/issues/7"}
	if err := h.Store.SetPlanningIdeaIssue(ctx, idea.ID, issue, idea.CreatedAt); err != nil {
		t.Fatal(err)
	}
	launch := func(requestID string) planning.LaunchResult {
		t.Helper()
		out, err := launcher.Launch(ctx, h.Project, planning.LaunchInput{
			IdeaIDs: []string{idea.ID}, RequestID: requestID, Target: domain.PlanningTargetWorker,
		})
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

	return planHarness{StartHarness: h, sessions: sessions, launch: launch, status: status}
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
