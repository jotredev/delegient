package sessionmanager

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/lifecycle"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	browsersvc "github.com/aoagents/agent-orchestrator/backend/internal/service/browser"
	chatsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/chat"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/sqlitetest"
)

// StartHarness is a Session Manager over a real database and Chat service, for
// tests that cross into packages this one cannot import. Only the provider, the
// runtime and the workspace are fakes. Starts run before Spawn returns.
type StartHarness struct {
	Manager *Manager
	Store   *sqlite.Store
	Project domain.ProjectID
	DataDir string
	// RejectTurns makes the provider refuse the opening prompt, which fails the
	// start.
	RejectTurns *atomic.Bool
	// RefuseResume makes the Codex provider unable to start again.
	RefuseResume *atomic.Bool
	// FailDrain fails delivery and leaves the queue as it is; FailReady fails
	// the write that saves a start as ready.
	FailDrain, FailReady *atomic.Bool
	// FinishTurn makes the newest provider process finish its first turn.
	FinishTurn func()
	Chat       *chatsvc.Service
}

func NewStartHarness(t *testing.T) StartHarness {
	t.Helper()
	dataDir := t.TempDir()
	st := sqlitetest.MustOpenAt(t, dataDir)
	if err := st.UpsertProject(context.Background(), domain.ProjectRecord{
		ID: string(chatTestProject), Path: dataDir, RegisteredAt: time.Now(),
		Config: domain.ProjectConfig{Worker: domain.RoleOverride{Harness: domain.HarnessCodex}},
	}); err != nil {
		t.Fatal(err)
	}
	reject, refuseResume := &atomic.Bool{}, &atomic.Bool{}
	failDrain, failReady := &atomic.Bool{}, &atomic.Bool{}
	var threads, ids atomic.Int64
	var latest atomic.Pointer[integrationChatConversation]
	conversation := func() ports.ChatConversation {
		c := newIntegrationChatConversation(fmt.Sprintf("thread-%d", threads.Add(1)))
		latest.Store(c)
		if reject.Load() {
			return &rejectingQueuedConversation{c}
		}
		return c
	}
	chat := chatsvc.New(chatsvc.Options{
		Store: st, Sessions: st,
		Drivers: integrationChatRegistry{domain.HarnessCodex: sameThreadDriver{
			integrationChatDriver: integrationChatDriver{harness: domain.HarnessCodex, start: conversation},
			reject:                reject,
			refuse:                refuseResume,
		}, domain.HarnessClaudeCode: integrationChatDriver{harness: domain.HarnessClaudeCode, start: conversation}},
		Log:   slog.New(slog.DiscardHandler),
		NewID: func() string { return fmt.Sprintf("harness-%d", ids.Add(1)) },
	})
	t.Cleanup(func() { chat.StopAll(context.Background()) })
	m := New(Deps{
		Runtime: &fakeRuntime{}, Agents: fakeAgents{}, Workspace: &fakeWorkspace{path: t.TempDir()},
		Store: failingReadyStore{st, failReady}, Messenger: &fakeMessenger{},
		Chat:      failingDrainLauncher{realQueueDrainLauncher{integrationChatLauncher{service: chat}}, failDrain},
		Lifecycle: lifecycle.New(st, nil), DataDir: dataDir,
		LookPath: func(string) (string, error) { return "/bin/true", nil },
		Logger:   slog.New(slog.DiscardHandler),
	})
	m.browserCapabilities = browsersvc.NewAuthority()
	m.defaults = chatByDefault{}
	m.runBackground = func(work func()) { work() }
	chat.SetResumeAgentCallback(func(ctx context.Context, id domain.SessionID) error {
		_, err := m.ResumeAgentWithMode(ctx, id)
		return err
	})
	chat.SetColdSwitchLauncher(m.LaunchColdChatSwitch)
	finishTurn := func() {
		latest.Load().events <- ports.ChatEvent{Kind: ports.ChatEventTurnCompleted, ProviderTurnID: "provider-turn-1", TurnState: domain.TurnStateCompleted}
	}
	return StartHarness{FinishTurn: finishTurn, FailDrain: failDrain, FailReady: failReady, RefuseResume: refuseResume, Chat: chat, Manager: m, Store: st, Project: chatTestProject, DataDir: dataDir, RejectTurns: reject}
}

type chatByDefault struct{}

func (chatByDefault) DefaultSessionMode(context.Context) domain.SessionMode {
	return domain.SessionModeChat
}

// sameThreadDriver resumes the thread it is asked for, as a provider does.
type sameThreadDriver struct {
	integrationChatDriver
	reject, refuse *atomic.Bool
}

func (d sameThreadDriver) Resume(_ context.Context, cfg ports.ChatResumeConfig) (ports.ChatConversation, error) {
	if d.refuse.Load() {
		return nil, errors.New("provider cannot resume this thread")
	}
	c := newIntegrationChatConversation(cfg.ProviderConversationID)
	if d.reject.Load() {
		return &rejectingQueuedConversation{c}, nil
	}
	return c, nil
}

type failingDrainLauncher struct {
	realQueueDrainLauncher
	fail *atomic.Bool
}

func (l failingDrainLauncher) DrainChatQueue(ctx context.Context, id domain.SessionID) error {
	if l.fail.Load() {
		return errors.New("delivery failed")
	}
	return l.realQueueDrainLauncher.DrainChatQueue(ctx, id)
}

type failingReadyStore struct {
	*sqlite.Store
	fail *atomic.Bool
}

func (s failingReadyStore) SetSessionProvisionState(ctx context.Context, id domain.SessionID, state domain.SessionProvisionState, message string, now time.Time) (bool, error) {
	if s.fail.Load() && state == domain.SessionProvisionReady {
		return false, errors.New("database is busy")
	}
	return s.Store.SetSessionProvisionState(ctx, id, state, message, now)
}
