package sessionmanager

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/copyenv"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// givePortsToCopy registers the project in its own main folder, with a port in
// .env, one in the project's environment and a secret, so that every session
// folder of the fixtures is a copy of it.
func givePortsToCopy(t *testing.T, m *Manager, projects map[string]domain.ProjectRecord, id string) {
	t.Helper()
	base := t.TempDir()
	main := filepath.Join(base, "main")
	if err := os.MkdirAll(main, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(main, ".env"), []byte("PORT=3000\nSECRET=MARKER-secret\nAPI_URL=http://localhost:3000\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	record := projects[id]
	record.ID, record.Path = id, main
	record.Config.Env = map[string]string{"ADMIN_PORT": "7000"}
	projects[id] = record
	m.copyEnv = copyenv.NewProjects(projectsOf{record}, filepath.Join(base, "registry"))
}

// Every way of starting a worker must give it the ports of its copy and nothing
// else from .env. Each case returns the environment the agent ends up with.
func TestEveryLaunchPathGivesTheAgentItsCopyPorts(t *testing.T) {
	ctx := context.Background()

	spawnTerminal := func(t *testing.T) map[string]string {
		m, st, rt, _ := newManager()
		givePortsToCopy(t, m, st.projects, "mer")
		if _, _, _, err := m.Spawn(ctx, ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindWorker}); err != nil {
			t.Fatal(err)
		}
		return rt.lastCfg.Env
	}
	spawnChat := func(cfg ports.SpawnConfig) func(*testing.T) map[string]string {
		return func(t *testing.T) map[string]string {
			launcher := &recordingLauncher{}
			m, st, _ := newChatManager(launcher)
			deferred := deferredBackground(m)
			givePortsToCopy(t, m, st.projects, "mer")
			if _, _, _, err := m.Spawn(ctx, cfg); err != nil {
				t.Fatal(err)
			}
			for _, work := range *deferred {
				work()
			}
			if len(launcher.started) != 1 {
				t.Fatalf("chat launches = %d", len(launcher.started))
			}
			return launcher.started[0].Env
		}
	}
	chatConfig := asyncChatSpawnConfig("")
	chatConfig.Async = false
	forkConfig := chatConfig
	forkConfig.Fork = &ports.SpawnFork{SourceSessionID: "mer-0", StartPoint: "abc", PrepareChat: func(context.Context, ports.ForkTarget) (string, error) {
		return "forked", nil
	}}

	resumeTerminal := func(imported bool) func(*testing.T) map[string]string {
		return func(t *testing.T) map[string]string {
			rt := &fakeRuntime{}
			var agent ports.Agent = &terminalImportAgent{native: true}
			if imported {
				agent = &importEnvAgent{preparedImportAgent: preparedImportAgent{terminalImportAgent: terminalImportAgent{native: true}, ref: ports.NativeSessionRef{NativeSessionID: "agent-x", ConfigDir: t.TempDir()}}}
			}
			m, st, _ := newExitedResumeManager(t, rt, agent)
			givePortsToCopy(t, m, st.projects, "mer")
			if imported {
				record := st.sessions["mer-1"]
				record.Mode, record.Activity.State = domain.SessionModeTUI, domain.ActivityIdle
				record.Metadata.WorkspacePath = t.TempDir()
				record.Metadata.RuntimeHandleID, record.Metadata.RuntimeLaunchID = "", ""
				record.Metadata.ProviderConversationID = record.Metadata.AgentSessionID
				record.Metadata.ImportSource = &domain.SessionImportSource{NativeID: "agent-x", ConfigDir: t.TempDir(), CWD: t.TempDir(), Transferred: true, Prepared: true}
				st.sessions[record.ID] = record
			}
			if _, err := m.ResumeAgentWithMode(ctx, "mer-1"); err != nil {
				t.Fatal(err)
			}
			return rt.lastCfg.Env
		}
	}
	transition := func(from, to domain.SessionMode, account string) func(*testing.T) map[string]string {
		return func(t *testing.T) map[string]string {
			m, st, rt, chat, _, _ := newAccountTransitionManager(t, from)
			givePortsToCopy(t, m, st.projects, "proj")
			var started domain.SessionInterfaceTransition
			var err error
			if account != "" {
				started, err = m.StartAccountTransition(ctx, "session-1", account, domain.SessionInterfaceTransitionDrain)
			} else {
				started, err = m.StartInterfaceTransition(ctx, "session-1", to, domain.SessionInterfaceTransitionDrain, domain.SessionInterfaceTransitionHistoryStrict)
			}
			if err != nil {
				t.Fatal(err)
			}
			if settled := awaitTransition(t, st, started.ID); settled.Phase != domain.SessionInterfaceTransitionCompleted {
				t.Fatalf("phase = %s, error = %s %s", settled.Phase, settled.ErrorCode, settled.ErrorDetail)
			}
			if to == domain.SessionModeChat {
				return chat.start.Env
			}
			return rt.lastCfg.Env
		}
	}

	paths := []struct {
		name string
		env  func(*testing.T) map[string]string
	}{
		{"terminal spawn", spawnTerminal},
		// The launcher replaces the environment with PrepareControllerEnv's
		// before ControllerReady, as the chat service does.
		{"chat spawn, prepared before ControllerReady", spawnChat(chatConfig)},
		{"async chat spawn", spawnChat(asyncChatSpawnConfig(""))},
		{"fork", spawnChat(forkConfig)},
		{"terminal resume", resumeTerminal(false)},
		{"terminal resume of an import", resumeTerminal(true)},
		{"chat resume", func(t *testing.T) map[string]string {
			launcher := &recordingLauncher{}
			m, st, _ := newChatManager(launcher)
			givePortsToCopy(t, m, st.projects, "mer")
			seedChatResumeSession(st, domain.ActivityExited)
			if _, err := m.ResumeAgentWithMode(ctx, "mer-1"); err != nil {
				t.Fatal(err)
			}
			return launcher.started[0].Env
		}},
		{"resume after an agent update", func(t *testing.T) map[string]string {
			rt := &fakeRuntime{}
			m, st, _ := newExitedResumeManager(t, rt, &terminalImportAgent{native: true})
			givePortsToCopy(t, m, st.projects, "mer")
			if err := m.resumeAfterUpdate(ctx, "mer-1"); err != nil {
				t.Fatal(err)
			}
			return rt.lastCfg.Env
		}},
		{"switch to chat", transition(domain.SessionModeTUI, domain.SessionModeChat, "")},
		{"switch to terminal", transition(domain.SessionModeChat, domain.SessionModeTUI, "")},
		{"terminal account switch", transition(domain.SessionModeTUI, domain.SessionModeTUI, "acct-b")},
		{"chat account switch", transition(domain.SessionModeChat, domain.SessionModeChat, "acct-b")},
		{"cold agent switch", func(t *testing.T) map[string]string {
			m, st, _ := newChatManager(&recordingLauncher{})
			givePortsToCopy(t, m, st.projects, "mer")
			seedExitedChatSession(st, "mer-1")
			var env map[string]string
			err := m.LaunchColdChatSwitch(ctx, "mer-1", domain.HarnessClaudeCode, func(ctx context.Context, cfg ChatStart) error {
				prepared, err := prepareTestChatStart(ctx, cfg)
				env = prepared.Env
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			return env
		}},
	}
	for _, path := range paths {
		t.Run(path.name, func(t *testing.T) {
			env := path.env(t)
			if env["PORT"] != "3100" || env["ADMIN_PORT"] != "7100" {
				t.Fatalf("PORT = %q, ADMIN_PORT = %q, want 3100 and 7100", env["PORT"], env["ADMIN_PORT"])
			}
			for name, value := range env {
				if name == "SECRET" || name == "API_URL" || strings.Contains(value, "MARKER") {
					t.Fatalf("%s carries a .env value", name)
				}
			}
		})
	}

	// A background task runs tool-less in a scratch folder, not in the copy: it
	// gets neither ports nor values.
	t.Run("background task", func(t *testing.T) {
		launcher := &recordingLauncher{}
		m, st, _ := newChatManager(launcher)
		m.dataDir = t.TempDir()
		givePortsToCopy(t, m, st.projects, "mer")
		seedChatResumeSession(st, domain.ActivityIdle)
		if _, err := m.RunBackgroundTask(ctx, "mer-1", "title only", "Fix the renderer"); err != nil {
			t.Fatal(err)
		}
		if len(launcher.background) != 1 || launcher.background[0].Env == nil {
			t.Fatalf("background tasks = %d", len(launcher.background))
		}
		env := launcher.background[0].Env
		for name, value := range env {
			if name == "PORT" || name == "ADMIN_PORT" || name == "SECRET" || strings.Contains(value, "MARKER") {
				t.Fatalf("%s reached a background task", name)
			}
		}
	})
}
