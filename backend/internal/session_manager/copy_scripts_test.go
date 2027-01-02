//go:build !windows

package sessionmanager

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/workspace/scratch"
	"github.com/aoagents/agent-orchestrator/backend/internal/copyenv"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

const scriptMarker = "MARKER-script-secret"

type scriptFixture struct {
	m        *Manager
	st       *fakeStore
	rec      domain.SessionRecord
	record   domain.ProjectRecord
	main     string
	registry string
	// out is where each step writes the environment it received.
	out string
}

// newScriptFixture is a worker with a copy whose Cleanup and Setup dump their
// environment. The main folder's PORT is 3000 and the project's ADMIN_PORT 7000.
func newScriptFixture(t *testing.T) scriptFixture {
	t.Helper()
	f := scriptFixture{out: filepath.Join(t.TempDir(), "env"), registry: filepath.Join(t.TempDir(), "registry")}
	dump := "env > '" + f.out + "'"
	m, st, _, rec := newCleanupFixture(t, dump)
	rec.Kind = domain.KindWorker
	st.sessions[rec.ID] = rec
	f.main = st.projects["mer"].Path
	body := "SECRET=" + scriptMarker + "\nPORT=3000\nAPI_URL=http://localhost:3000\n"
	if err := os.WriteFile(filepath.Join(f.main, ".env"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	record := st.projects["mer"]
	record.ID = "mer"
	record.Config.Env = map[string]string{"ADMIN_PORT": "7000", "ADMIN_URL": "http://localhost:7000", "KEPT": "as is"}
	record.Config.PostCreate = []string{dump}
	st.projects["mer"] = record
	m.copyEnv = copyenv.NewProjects(projectsOf{record}, f.registry)
	m.logger = slog.Default()
	f.m, f.st, f.rec, f.record = m, st, rec, record
	return f
}

// received reads, and removes, what the last step got.
func (f scriptFixture) received(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile(f.out)
	if err != nil {
		t.Fatalf("the script did not run: %v", err)
	}
	if err := os.Remove(f.out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), scriptMarker) {
		t.Fatal("a .env value reached the script")
	}
	env := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		name, value, _ := strings.Cut(line, "=")
		env[name] = value
	}
	return env
}

func wantScriptPorts(t *testing.T, env map[string]string, port, admin string) {
	t.Helper()
	for name, want := range map[string]string{
		"PORT": port, "ADMIN_PORT": admin, "ADMIN_URL": "http://localhost:" + admin,
		"KEPT": "as is", "PATH": os.Getenv("PATH"),
	} {
		if env[name] != want {
			t.Errorf("%s = %q, want %q", name, env[name], want)
		}
	}
}

func TestSetupAndCleanupReceiveWhatTheAgentDoes(t *testing.T) {
	t.Setenv("PORT", "")
	f := newScriptFixture(t)
	ctx, dir := context.Background(), f.rec.Metadata.WorkspacePath

	agent := map[string]string{"ADMIN_PORT": "7000", "ADMIN_URL": "http://localhost:7000", "KEPT": "as is"}
	f.m.applyCopyPorts(ctx, agent, "mer", domain.KindWorker, dir)
	if agent["PORT"] != "3100" || agent["ADMIN_PORT"] != "7100" {
		t.Fatalf("agent env = %v", agent)
	}
	if err := f.m.provisionWorkspace(ctx, f.record, domain.KindWorker, dir); err != nil {
		t.Fatal(err)
	}
	wantScriptPorts(t, f.received(t), "3100", "7100")
	if err := f.m.runPreRemove("mer", domain.KindWorker, dir); err != nil {
		t.Fatal(err)
	}
	wantScriptPorts(t, f.received(t), "3100", "7100")
}

// Every way of retiring a copy runs Cleanup with the copy's ports.
func TestEveryCleanupPathGetsTheCopyPorts(t *testing.T) {
	for name, retire := range map[string]func(context.Context, scriptFixture) error{
		"kill": func(ctx context.Context, f scriptFixture) error {
			_, err := f.m.Kill(ctx, f.rec.ID)
			return err
		},
		"cleanup": func(ctx context.Context, f scriptFixture) error {
			rec := f.rec
			rec.IsTerminated = true
			f.st.sessions[rec.ID] = rec
			_, err := f.m.Cleanup(ctx, "mer")
			return err
		},
		"replacement": func(ctx context.Context, f scriptFixture) error {
			f.m.runReplacementPreRemove(f.rec.ID, "mer", domain.KindWorker, f.rec.Metadata.WorkspacePath)
			return nil
		},
		"forced deletion": func(ctx context.Context, f scriptFixture) error {
			return f.m.forceReleaseWorkspace(ctx, f.rec)
		},
		"spawn rollback": func(ctx context.Context, f scriptFixture) error {
			f.m.destroySpawnWorkspace(ctx, ports.WorkspaceInfo{ProjectID: "mer", SessionID: f.rec.ID, Path: f.rec.Metadata.WorkspacePath}, nil)
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PORT", "")
			f := newScriptFixture(t)
			if err := retire(context.Background(), f); err != nil {
				t.Fatal(err)
			}
			wantScriptPorts(t, f.received(t), "3100", "7100")
		})
	}
}

func TestScriptsOutsideAWorkerCopyKeepTheirPorts(t *testing.T) {
	t.Setenv("PORT", "")
	f := newScriptFixture(t)
	if err := f.m.provisionWorkspace(context.Background(), f.record, domain.KindOrchestrator, f.rec.Metadata.WorkspacePath); err != nil {
		t.Fatal(err)
	}
	wantScriptPorts(t, f.received(t), "", "7000")
	if err := f.m.provisionWorkspace(context.Background(), f.record, domain.KindWorker, f.main); err != nil {
		t.Fatal(err)
	}
	wantScriptPorts(t, f.received(t), "", "7000")
}

// A fork's copy gets its own ports, not its original's.
func TestForkSetupGetsItsOwnPorts(t *testing.T) {
	f := newScriptFixture(t)
	ctx := context.Background()
	if err := f.m.provisionWorkspace(ctx, f.record, domain.KindWorker, f.rec.Metadata.WorkspacePath); err != nil {
		t.Fatal(err)
	}
	original := f.received(t)
	fork := t.TempDir()
	f.m.markForkWorkspace(fork)
	if err := f.m.provisionWorkspace(ctx, f.record, domain.KindWorker, fork); err != nil {
		t.Fatal(err)
	}
	env := f.received(t)
	if env["DELEGIENT_FORK"] != "1" || env["PORT"] == original["PORT"] || env["PORT"] != "3200" || env["ADMIN_PORT"] != "7200" {
		t.Fatalf("fork got PORT %q ADMIN_PORT %q, original %q", env["PORT"], env["ADMIN_PORT"], original["PORT"])
	}
}

// The copy holds its ports while Cleanup runs, and after it fails.
func TestCleanupKeepsTheReservationUntilTheCopyIsGone(t *testing.T) {
	f := newScriptFixture(t)
	record := f.st.projects["mer"]
	record.Config.PreRemove = []string{record.Config.PreRemove[0] + "; exit 3"}
	f.st.projects["mer"] = record
	other := t.TempDir()
	run := runCleanupStep
	t.Cleanup(func() { runCleanupStep = run })
	var during string
	runCleanupStep = func(ctx context.Context, dir, command string, env map[string]string, out io.Writer) error {
		plan, err := f.m.copyEnv.ForCopy(ctx, "mer", other)
		if err != nil {
			return err
		}
		during = plan.Ports["PORT"]
		return run(ctx, dir, command, env, out)
	}
	for attempt := range 2 {
		if err := f.m.runPreRemove("mer", domain.KindWorker, f.rec.Metadata.WorkspacePath); err == nil {
			t.Fatal("the failing step did not fail")
		}
		if got := f.received(t)["PORT"]; got != "3100" || during != "3200" {
			t.Fatalf("attempt %d: PORT %q, another copy got %q", attempt, got, during)
		}
	}
}

func TestScriptsRunUnmovedWhenTheRegistryIsDamaged(t *testing.T) {
	t.Setenv("PORT", "")
	f := newScriptFixture(t)
	if err := os.MkdirAll(f.registry, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.registry, "registry.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := f.rec.Metadata.WorkspacePath
	if err := f.m.provisionWorkspace(context.Background(), f.record, domain.KindWorker, dir); err != nil {
		t.Fatal(err)
	}
	wantScriptPorts(t, f.received(t), "", "7000")
	if err := f.m.runPreRemove("mer", domain.KindWorker, dir); err != nil {
		t.Fatal(err)
	}
	wantScriptPorts(t, f.received(t), "", "7000")
}

// A copy made before ports existed has no reservation: Cleanup just runs.
func TestCleanupOfACopyThatNeverHadPorts(t *testing.T) {
	f := newScriptFixture(t)
	started := time.Now()
	if err := f.m.runPreRemove("mer", domain.KindWorker, f.rec.Metadata.WorkspacePath); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(started); took > copyPlanTimeout {
		t.Fatalf("cleanup took %s", took)
	}
	wantScriptPorts(t, f.received(t), "3100", "7100")
}

type stuckCopyEnv struct{}

func (stuckCopyEnv) ForCopy(ctx context.Context, _ domain.ProjectID, _ string) (copyenv.Plan, error) {
	<-ctx.Done()
	return copyenv.Plan{}, ctx.Err()
}

// Waiting for the ports comes out of neither a step's limit nor the bound of a
// replacement's cleanup.
func TestSlowPortPlanDoesNotShortenScripts(t *testing.T) {
	t.Setenv("PORT", "")
	f := newScriptFixture(t)
	f.m.copyEnv = stuckCopyEnv{}
	wait, unit, budget := copyPlanTimeout, scriptStepTimeoutUnit, replacementCleanupBudget
	copyPlanTimeout, scriptStepTimeoutUnit, replacementCleanupBudget = time.Second, 800*time.Millisecond, 800*time.Millisecond
	t.Cleanup(func() {
		copyPlanTimeout, scriptStepTimeoutUnit, replacementCleanupBudget = wait, unit, budget
	})
	record := f.st.projects["mer"]
	step := "# ao-timeout: 1m\nsleep 0.3; " + record.Config.PostCreate[0]
	record.Config.PostCreate, record.Config.PreRemove = []string{step}, []string{step}
	f.st.projects["mer"] = record

	dir := f.rec.Metadata.WorkspacePath
	if err := f.m.provisionWorkspace(context.Background(), record, domain.KindWorker, dir); err != nil {
		t.Fatal(err)
	}
	wantScriptPorts(t, f.received(t), "", "7000")
	if err := f.m.runPreRemove("mer", domain.KindWorker, dir); err != nil {
		t.Fatal(err)
	}
	wantScriptPorts(t, f.received(t), "", "7000")
	f.m.runReplacementPreRemove(f.rec.ID, "mer", domain.KindWorker, dir)
	wantScriptPorts(t, f.received(t), "", "7000")
}

// Every way of creating or recreating a copy runs Setup with the copy's ports.
func TestEverySetupPathGetsTheCopyPorts(t *testing.T) {
	setUp := func(t *testing.T, m *Manager, st *fakeStore, id string) (domain.ProjectRecord, scriptFixture) {
		t.Helper()
		f := scriptFixture{out: filepath.Join(t.TempDir(), "env"), main: t.TempDir()}
		body := "SECRET=" + scriptMarker + "\nPORT=3000\n"
		if err := os.WriteFile(filepath.Join(f.main, ".env"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		record := st.projects[id]
		record.ID, record.Path = id, f.main
		record.Config.PostCreate = []string{"env > '" + f.out + "'"}
		st.projects[id] = record
		m.copyEnv = copyenv.NewProjects(projectsOf{record}, filepath.Join(t.TempDir(), "registry"))
		return record, f
	}
	t.Run("spawn", func(t *testing.T) {
		m, st, _, _ := pathPinManager(func() (string, error) { return filepath.Join(t.TempDir(), "delegient"), nil })
		m.dataDir = t.TempDir()
		m.workspace.(*fakeWorkspace).path = t.TempDir()
		_, f := setUp(t, m, st, "mer")
		if _, _, _, err := m.Spawn(context.Background(), ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindWorker}); err != nil {
			t.Fatal(err)
		}
		if got := f.received(t)["PORT"]; got != "3100" {
			t.Fatalf("PORT = %q", got)
		}
	})
	t.Run("async chat spawn", func(t *testing.T) {
		m, st, _ := newChatManager(&recordingLauncher{})
		deferred := deferredBackground(m)
		m.workspace.(*fakeWorkspace).path = t.TempDir()
		_, f := setUp(t, m, st, string(chatTestProject))
		if _, _, _, err := m.Spawn(context.Background(), asyncChatSpawnConfig("go")); err != nil {
			t.Fatal(err)
		}
		(*deferred)[0]()
		if got := f.received(t)["PORT"]; got != "3100" {
			t.Fatalf("PORT = %q", got)
		}
	})
	t.Run("imported session", func(t *testing.T) {
		m, st, _ := newChatManager(&recordingLauncher{})
		_, f := setUp(t, m, st, "mer")
		rec := domain.SessionRecord{ID: "mer-1", ProjectID: "mer", Kind: domain.KindWorker, Harness: domain.HarnessClaudeCode, Mode: domain.SessionModeChat, Activity: domain.Activity{State: domain.ActivityIdle}}
		rec.Metadata = domain.SessionMetadata{WorkspacePath: t.TempDir(), Branch: "ao/import", ProviderConversationID: "thread-1", ImportSource: &domain.SessionImportSource{NativeID: "thread-1", ConfigDir: "/provider-home", Transferred: true}}
		st.sessions[rec.ID] = rec
		if _, err := m.ResumeAgentWithMode(context.Background(), rec.ID); err != nil {
			t.Fatal(err)
		}
		if got := f.received(t)["PORT"]; got != "3100" {
			t.Fatalf("PORT = %q", got)
		}
	})
	t.Run("restore of a removed copy", func(t *testing.T) {
		m, st, _, _ := newManager()
		managed := filepath.Join(t.TempDir(), "workspaces")
		adapter, err := scratch.New(scratch.Options{ManagedRoot: managed})
		if err != nil {
			t.Fatal(err)
		}
		m.workspace = adapter
		project, f := setUp(t, m, st, "mer")
		project.Kind = domain.ProjectKindScratch
		rec := domain.SessionRecord{ID: "mer-1", ProjectID: "mer", Kind: domain.KindWorker,
			Metadata: domain.SessionMetadata{WorkspacePath: filepath.Join(managed, "mer", "workers", "mer-1")}}
		if _, err := m.restoreSessionWorkspace(context.Background(), project, rec); err != nil {
			t.Fatal(err)
		}
		if got := f.received(t)["PORT"]; got != "3100" {
			t.Fatalf("PORT = %q", got)
		}
	})
}
