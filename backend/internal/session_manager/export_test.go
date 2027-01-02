package sessionmanager

import (
	"context"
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
	reject := &atomic.Bool{}
	var threads, ids atomic.Int64
	conversation := func() ports.ChatConversation {
		c := newIntegrationChatConversation(fmt.Sprintf("thread-%d", threads.Add(1)))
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
		}},
		Log:   slog.New(slog.DiscardHandler),
		NewID: func() string { return fmt.Sprintf("harness-%d", ids.Add(1)) },
	})
	t.Cleanup(func() { chat.StopAll(context.Background()) })
	m := New(Deps{
		Runtime: &fakeRuntime{}, Agents: fakeAgents{}, Workspace: &fakeWorkspace{path: t.TempDir()},
		Store: st, Messenger: &fakeMessenger{}, Chat: realQueueDrainLauncher{integrationChatLauncher{service: chat}},
		Lifecycle: lifecycle.New(st, nil), DataDir: dataDir,
		LookPath: func(string) (string, error) { return "/bin/true", nil },
		Logger:   slog.New(slog.DiscardHandler),
	})
	m.browserCapabilities = browsersvc.NewAuthority()
	m.defaults = chatByDefault{}
	m.runBackground = func(work func()) { work() }
	return StartHarness{Manager: m, Store: st, Project: chatTestProject, DataDir: dataDir, RejectTurns: reject}
}

type chatByDefault struct{}

func (chatByDefault) DefaultSessionMode(context.Context) domain.SessionMode {
	return domain.SessionModeChat
}

// sameThreadDriver resumes the thread it is asked for, as a provider does.
type sameThreadDriver struct {
	integrationChatDriver
	reject *atomic.Bool
}

func (d sameThreadDriver) Resume(_ context.Context, cfg ports.ChatResumeConfig) (ports.ChatConversation, error) {
	c := newIntegrationChatConversation(cfg.ProviderConversationID)
	if d.reject.Load() {
		return &rejectingQueuedConversation{c}, nil
	}
	return c, nil
}
