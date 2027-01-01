package sessionmanager

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/copyenv"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

type projectsOf struct{ record domain.ProjectRecord }

func (p projectsOf) GetProject(context.Context, string) (domain.ProjectRecord, bool, error) {
	return p.record, true, nil
}
func (p projectsOf) ListProjects(context.Context) ([]domain.ProjectRecord, error) {
	return []domain.ProjectRecord{p.record}, nil
}

func TestAgentGetsOnlyThePortsOfItsCopy(t *testing.T) {
	base := t.TempDir()
	main, dir := filepath.Join(base, "main"), filepath.Join(base, "copy")
	for _, d := range []string{main, dir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	body := "SECRET=MARKER-agent\nPORT=3000\nAPI_URL=http://localhost:3000\n"
	if err := os.WriteFile(filepath.Join(main, ".env"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	record := domain.ProjectRecord{ID: "app", Path: main, Config: domain.ProjectConfig{Env: map[string]string{"ADMIN_PORT": "7000"}}}
	m := &Manager{copyEnv: copyenv.NewProjects(projectsOf{record}, filepath.Join(base, "registry")), logger: slog.Default()}

	env := map[string]string{"ADMIN_PORT": "7000"}
	m.applyCopyPorts(context.Background(), env, "app", domain.KindWorker, dir)
	m.applyCopyPorts(context.Background(), env, "app", domain.KindWorker, dir)
	if env["PORT"] != "3100" || env["ADMIN_PORT"] != "7100" || len(env) != 2 {
		t.Fatalf("env = %v", env)
	}
	// A port the launch already resolved under the same name is not replaced.
	resolved := map[string]string{"ADMIN_PORT": "7000", "PORT": "9999"}
	m.applyCopyPorts(context.Background(), resolved, "app", domain.KindWorker, dir)
	if resolved["PORT"] != "9999" || resolved["ADMIN_PORT"] != "7100" {
		t.Fatalf("env = %v", resolved)
	}
	for name, value := range env {
		if strings.Contains(value, "MARKER") || strings.Contains(value, "localhost") {
			t.Fatalf("%s carries a .env value", name)
		}
	}
	for _, untouched := range []struct {
		kind domain.SessionKind
		dir  string
	}{{domain.KindOrchestrator, dir}, {domain.KindWorker, main}, {domain.KindWorker, ""}} {
		env := map[string]string{"ADMIN_PORT": "7000"}
		m.applyCopyPorts(context.Background(), env, "app", untouched.kind, untouched.dir)
		if len(env) != 1 || env["ADMIN_PORT"] != "7000" {
			t.Fatalf("%v: env = %v", untouched, env)
		}
	}
}

func TestSpawnKeepsThePinnedPathWhileMovingPorts(t *testing.T) {
	base := t.TempDir()
	main := filepath.Join(base, "main")
	if err := os.MkdirAll(main, 0o755); err != nil {
		t.Fatal(err)
	}
	daemonExe := filepath.Join(base, "bin", "delegient")
	t.Setenv("PATH", "/usr/bin")
	m, st, rt, _ := pathPinManager(func() (string, error) { return daemonExe, nil })
	m.dataDir = t.TempDir()
	record := st.projects["mer"]
	record.Path = main
	record.Config.Env = map[string]string{"PATH": "/project/bin", "ADMIN_PORT": "7000"}
	st.projects["mer"] = record
	m.copyEnv = copyenv.NewProjects(projectsOf{record}, filepath.Join(base, "registry"))

	if _, _, _, err := m.Spawn(context.Background(), ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindWorker}); err != nil {
		t.Fatal(err)
	}
	got := rt.lastCfg.Env
	if got["ADMIN_PORT"] != "7100" {
		t.Fatalf("ADMIN_PORT = %q, want it moved", got["ADMIN_PORT"])
	}
	if !strings.HasPrefix(got["PATH"], filepath.Dir(daemonExe)+string(os.PathListSeparator)) {
		t.Fatalf("PATH = %q, want the daemon's folder first", got["PATH"])
	}
}

// A new chat worker has no saved workspace until its controller is ready, and
// the environment prepared for the launch replaces the one built before it.
func TestPreparedChatLaunchKeepsTheCopyPorts(t *testing.T) {
	base := t.TempDir()
	main, dir := filepath.Join(base, "main"), filepath.Join(base, "copy")
	for _, d := range []string{main, dir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(main, ".env"), []byte("PORT=3000\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	launcher := &recordingLauncher{}
	m, st, _ := newChatManager(launcher)
	ws, ok := m.workspace.(*fakeWorkspace)
	if !ok {
		t.Fatalf("workspace = %T", m.workspace)
	}
	ws.path = dir
	record := st.projects["mer"]
	record.Path = main
	record.Config.Env = map[string]string{"ADMIN_PORT": "7000"}
	st.projects["mer"] = record
	m.copyEnv = copyenv.NewProjects(projectsOf{record}, filepath.Join(base, "registry"))

	if _, _, _, err := m.Spawn(context.Background(), ports.SpawnConfig{
		ProjectID: "mer", Kind: domain.KindWorker, Harness: domain.HarnessCodex, RequestedMode: domain.SessionModeChat,
	}); err != nil {
		t.Fatal(err)
	}
	got := launcher.started[0].Env
	if got["PORT"] != "3100" || got["ADMIN_PORT"] != "7100" {
		t.Fatalf("PORT = %q, ADMIN_PORT = %q, want 3100 and 7100", got["PORT"], got["ADMIN_PORT"])
	}
}
