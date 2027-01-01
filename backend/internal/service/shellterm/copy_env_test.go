package shellterm_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/copyenv"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/shellterm"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

const marker = "MARKER-7f3a9-do-not-leak"

type copyRuntime struct {
	shellterm.ShellRuntime
	created []ports.RuntimeConfig
	// dropsPrivate behaves like the tmux runtime.
	dropsPrivate bool
}

func (r *copyRuntime) Create(_ context.Context, cfg ports.RuntimeConfig) (ports.RuntimeHandle, error) {
	r.created = append(r.created, cfg)
	return ports.RuntimeHandle{ID: string(cfg.SessionID), PrivateEnvDropped: r.dropsPrivate && len(cfg.PrivateEnv) > 0}, nil
}
func (r *copyRuntime) IsChildAlive(context.Context, ports.RuntimeHandle) (bool, error) {
	return true, nil
}
func (r *copyRuntime) IsAlive(context.Context, ports.RuntimeHandle) (bool, error) { return true, nil }
func (r *copyRuntime) Destroy(context.Context, ports.RuntimeHandle) error         { return nil }
func (r *copyRuntime) GetOutput(context.Context, ports.RuntimeHandle, int) (string, error) {
	return "$ ", nil
}
func (r *copyRuntime) SendMessage(context.Context, ports.RuntimeHandle, string) error { return nil }
func (r *copyRuntime) SendInput(context.Context, ports.RuntimeHandle, string) error   { return nil }

type locator struct{ root, copy string }

func (l locator) ProjectRoot(context.Context, domain.ProjectID) (string, error) { return l.root, nil }
func (l locator) ProjectEnv(context.Context, domain.ProjectID) (map[string]string, error) {
	return map[string]string{"ADMIN_PORT": "7000"}, nil
}
func (l locator) SessionWorkspace(context.Context, domain.SessionID) (string, domain.ProjectID, error) {
	return l.copy, "app", nil
}
func (l locator) CueCommandSessionTarget(context.Context, domain.SessionID) (shellterm.CueCommandSessionTarget, error) {
	return shellterm.CueCommandSessionTarget{ProjectID: "app", WorkspacePath: l.copy, Activity: domain.ActivityIdle}, nil
}

type env struct {
	svc                           *shellterm.Service
	rt                            *copyRuntime
	session                       domain.SessionID
	projects                      *copyenv.Projects
	store                         *sqlite.Store
	logs                          *bytes.Buffer
	dataDir, main, copy, registry string
}

func newEnv(t *testing.T) env {
	t.Helper()
	ctx := context.Background()
	base := t.TempDir()
	main, copyDir, dataDir, registry := filepath.Join(base, "main"), filepath.Join(base, "copy"), filepath.Join(base, "data"), filepath.Join(base, "registry")
	for _, dir := range []string{main, copyDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	body := "SECRET=" + marker + "\nPORT=3000\nAPI_URL=http://localhost:3000\n"
	if err := os.WriteFile(filepath.Join(main, ".env"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	project := domain.ProjectRecord{ID: "app", Path: main, RegisteredAt: time.Now(), Config: domain.ProjectConfig{Env: map[string]string{"ADMIN_PORT": "7000"}}}
	if err := store.UpsertProject(ctx, project); err != nil {
		t.Fatal(err)
	}
	session, err := store.CreateSession(ctx, domain.SessionRecord{ProjectID: "app", Kind: domain.KindWorker, CreatedAt: time.Now(), UpdatedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	rt := &copyRuntime{}
	loc := locator{root: main, copy: copyDir}
	svc := shellterm.NewService(rt, store, loc, loc, dataDir, "run", slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	projects := copyenv.NewProjects(store, registry)
	svc.SetCopyEnv(projects)
	return env{svc: svc, rt: rt, session: session.ID, projects: projects, store: store, logs: logs, dataDir: dataDir, main: main, copy: copyDir, registry: registry}
}

func (e env) open(t *testing.T, withEnvFiles bool) (shellterm.ShellTerminal, ports.RuntimeConfig) {
	t.Helper()
	terminal, err := e.svc.OpenShellTerminal(context.Background(), shellterm.OpenShellTerminalInput{SessionID: e.session, WithEnvFiles: withEnvFiles})
	if err != nil {
		t.Fatal(err)
	}
	return terminal, e.rt.created[len(e.rt.created)-1]
}

func TestPersonTerminalGetsEnvFilesAndAgentsCannotTouchIt(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	terminal, cfg := e.open(t, true)
	if cfg.PrivateEnv["SECRET"] != marker || cfg.PrivateEnv["PORT"] != "3100" || cfg.PrivateEnv["API_URL"] != "http://localhost:3100" {
		t.Fatalf("private env = %v", cfg.PrivateEnv)
	}
	if cfg.Env["ADMIN_PORT"] != "7100" {
		t.Fatalf("project env port = %q, want it moved", cfg.Env["ADMIN_PORT"])
	}
	if _, err := e.svc.SessionTerminalOutput(ctx, e.session, terminal.HandleID, 10); err == nil || !strings.Contains(err.Error(), "delegient pane split terminal") {
		t.Fatalf("read = %v", err)
	}
	if err := e.svc.TypeIntoSessionTerminal(ctx, e.session, terminal.HandleID, "env", true); err == nil {
		t.Fatal("an agent typed into a terminal with .env values")
	}
	if err := e.svc.InterruptSessionTerminal(ctx, e.session, terminal.HandleID); err == nil {
		t.Fatal("an agent interrupted a terminal with .env values")
	}

	// The marked value is nowhere but the terminal's private environment.
	listed, err := e.svc.ListShellTerminalsForCurrentAppRun(ctx)
	if err != nil {
		t.Fatal(err)
	}
	variables, problems, _, err := e.projects.Variables(ctx, "app")
	if err != nil {
		t.Fatal(err)
	}
	cfg.PrivateEnv = nil
	seen, err := json.Marshal([]any{terminal, listed, variables, problems, cfg})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(seen), marker) || strings.Contains(e.logs.String(), marker) {
		t.Fatal("the value leaked to a response, the runtime arguments or the logs")
	}
	for _, dir := range []string{e.dataDir, e.copy, e.registry} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			data, err := os.ReadFile(path)
			if err == nil && bytes.Contains(data, []byte(marker)) {
				t.Errorf("the value was written to %s", path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := e.svc.CloseSessionTerminal(ctx, e.session, terminal.HandleID); err != nil {
		t.Fatalf("closing stays allowed: %v", err)
	}
}

func TestTerminalWithoutEnvFilesGetsOnlyPortsAndStaysUsable(t *testing.T) {
	e := newEnv(t)
	terminal, cfg := e.open(t, false)
	if len(cfg.PrivateEnv) != 0 || cfg.Env["PORT"] != "3100" || cfg.Env["ADMIN_PORT"] != "7100" {
		t.Fatalf("env = %v, private = %v", cfg.Env, cfg.PrivateEnv)
	}
	if cfg.Env["SECRET"] != "" || cfg.Env["API_URL"] != "" {
		t.Fatal("a .env value that is not a port reached an agent's terminal")
	}
	if _, err := e.svc.SessionTerminalOutput(context.Background(), e.session, terminal.HandleID, 10); err != nil {
		t.Fatal(err)
	}
}

func TestCueRunsWithoutEnvValues(t *testing.T) {
	e := newEnv(t)
	if _, err := e.svc.RunCueCommand(context.Background(), shellterm.RunCueCommandInput{ProjectID: "app", SessionID: e.session, Command: "true"}); err == nil {
		cfg := e.rt.created[len(e.rt.created)-1]
		if len(cfg.PrivateEnv) != 0 || cfg.Env["PORT"] != "3100" || cfg.Env["SECRET"] != "" {
			t.Fatalf("env = %v, private = %v", cfg.Env, cfg.PrivateEnv)
		}
	}
	if len(e.rt.created) == 0 {
		t.Fatal("the cue opened no terminal")
	}
}

func TestRuntimeThatCannotKeepValuesSaysSo(t *testing.T) {
	e := newEnv(t)
	e.rt.dropsPrivate = true
	terminal, _ := e.open(t, true)
	cfg := e.rt.created[len(e.rt.created)-1]
	if cfg.Env["PORT"] != "3100" || cfg.Env["SECRET"] != "" || cfg.Env["API_URL"] != "" {
		t.Fatalf("a runtime that drops the files must keep the port and no other value: %v", cfg.Env)
	}
	if terminal.Notice == nil || !terminal.Notice.EnvFilesSkipped {
		t.Fatalf("notice = %+v", terminal.Notice)
	}
	if _, err := e.svc.SessionTerminalOutput(context.Background(), e.session, terminal.HandleID, 10); err != nil {
		t.Fatalf("no value was passed, so nothing is blocked: %v", err)
	}
}

func TestValuesTooLargeForAProcessOpenTheTerminalAndSaySo(t *testing.T) {
	e := newEnv(t)
	var body strings.Builder
	body.WriteString("PORT=3000\n")
	for i := range 10 {
		fmt.Fprintf(&body, "V%d=%s\n", i, strings.Repeat("y", 60<<10))
	}
	if err := os.WriteFile(filepath.Join(e.main, ".env"), []byte(body.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	terminal, cfg := e.open(t, true)
	if len(cfg.PrivateEnv) != 0 || cfg.Env["PORT"] != "3100" {
		t.Fatalf("values = %d, PORT = %q", len(cfg.PrivateEnv), cfg.Env["PORT"])
	}
	if terminal.Notice == nil || !terminal.Notice.EnvFilesTooLarge || terminal.Notice.EnvFilesSkipped {
		t.Fatalf("notice = %+v", terminal.Notice)
	}
	// A terminal that never asked for the values is not told about them.
	if without, _ := e.open(t, false); without.Notice != nil && without.Notice.EnvFilesTooLarge {
		t.Fatalf("notice = %+v", without.Notice)
	}
}

func TestReopenReadsAgainAndResumingAnAgentNeverPassesValues(t *testing.T) {
	for _, resume := range []bool{false, true} {
		e := newEnv(t)
		ctx := context.Background()
		terminal, _ := e.open(t, true)
		ended := shellterm.ShellTerminalEnd{EndedAt: time.Now(), WorkingDir: e.copy, AgentHarness: domain.HarnessClaudeCode}
		if ok, err := e.store.MarkShellTerminalEnded(ctx, terminal.HandleID, ended); err != nil || !ok {
			t.Fatal(ok, err)
		}
		if err := os.WriteFile(filepath.Join(filepath.Dir(e.copy), "main", ".env"), []byte("SECRET=changed\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := e.svc.ReopenShellTerminal(ctx, shellterm.ReopenShellTerminalInput{HandleID: terminal.HandleID, WithEnvFiles: true, ResumeAgent: resume}); err != nil {
			t.Fatal(err)
		}
		got := e.rt.created[len(e.rt.created)-1].PrivateEnv
		if resume && len(got) != 0 {
			t.Fatal("a resumed agent received .env values")
		}
		if !resume && got["SECRET"] != "changed" {
			t.Fatalf("private env = %v", got)
		}
	}
}

func TestReopenFromASubdirectoryKeepsTheCopysPorts(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	terminal, _ := e.open(t, true)
	sub := filepath.Join(e.copy, "web")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	ended := shellterm.ShellTerminalEnd{EndedAt: time.Now(), WorkingDir: sub}
	if ok, err := e.store.MarkShellTerminalEnded(ctx, terminal.HandleID, ended); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, err := e.svc.ReopenShellTerminal(ctx, shellterm.ReopenShellTerminalInput{HandleID: terminal.HandleID, WithEnvFiles: true}); err != nil {
		t.Fatal(err)
	}
	cfg := e.rt.created[len(e.rt.created)-1]
	if cfg.WorkspacePath != sub || cfg.Env["PORT"] != "3100" || cfg.PrivateEnv["API_URL"] != "http://localhost:3100" {
		t.Fatalf("cwd = %s, port = %s, api = %s", cfg.WorkspacePath, cfg.Env["PORT"], cfg.PrivateEnv["API_URL"])
	}
}

func TestDamagedRegistryOpensAndSaysSo(t *testing.T) {
	e := newEnv(t)
	if err := os.MkdirAll(e.registry, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.registry, "registry.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	terminal, cfg := e.open(t, true)
	if terminal.Notice == nil || !terminal.Notice.PortsNotMoved || cfg.PrivateEnv["API_URL"] != "http://localhost:3000" {
		t.Fatalf("notice = %+v, api = %s", terminal.Notice, cfg.PrivateEnv["API_URL"])
	}
}

func TestMainFolderTerminalIsUnchanged(t *testing.T) {
	e := newEnv(t)
	terminal, err := e.svc.OpenShellTerminal(context.Background(), shellterm.OpenShellTerminalInput{ProjectID: "app", WithEnvFiles: true})
	if err != nil {
		t.Fatal(err)
	}
	cfg := e.rt.created[len(e.rt.created)-1]
	if len(cfg.PrivateEnv) != 0 || cfg.Env["ADMIN_PORT"] != "7000" || cfg.Env["PORT"] != "" || terminal.Notice != nil {
		t.Fatalf("env = %v, private = %v", cfg.Env, cfg.PrivateEnv)
	}
}
