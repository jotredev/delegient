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
