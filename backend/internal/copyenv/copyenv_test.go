package copyenv

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/datadirlock"
)

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	manager *Manager
	main    string
	root    string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	root := t.TempDir()
	main := filepath.Join(root, "main")
	if err := os.MkdirAll(main, 0o755); err != nil {
		t.Fatal(err)
	}
	return fixture{
		manager: &Manager{RegistryDir: filepath.Join(root, "registry"), Free: func(context.Context, int) bool { return true }},
		main:    main, root: root,
	}
}

func (f fixture) copyDir(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(f.root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func (f fixture) plan(t *testing.T, copyRoot string) Plan {
	t.Helper()
	return f.manager.Plan(context.Background(), Input{MainRoot: f.main, CopyRoot: copyRoot})
}

func wantValues(t *testing.T, got, want map[string]string) {
	t.Helper()
	for name, value := range want {
		if got[name] != value {
			t.Errorf("%s = %q, want %q", name, got[name], value)
		}
	}
}

func TestPortsMoveByNumberAndServicesStay(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", strings.Join([]string{
		"PORT=9000",
		"WEB_PORT=3000",
		"API_URL=http://localhost:4000/v1?x=1",
		"API_PORT=4000",
		"ADMIN_URL=http://user:pa55@127.0.0.1:3000/admin",
		"WS_URL=ws://[::1]:4000",
		"HOST=app.localhost:3000",
		"CORS=http://localhost:3000, https://example.com:3000,http://0.0.0.0:4000",
		"DATABASE_URL=postgres://u:p@localhost:5432/db",
		"REDIS_URL=redis://localhost:6390",
		"ELASTICSEARCH_URL=http://localhost:9250",
		"SEARCH_URL=http://localhost:9200",
		"STORAGE_URL=http://localhost:9001",
		"PUBLIC_URL=https://example.com:4000",
		"NO_PORT=http://localhost",
		"OTHER_URL=http://user:pw@localhost:7777",
		"LOW_PORT=80",
		"SHARED_PORT=6400",
		"CACHE_URL=redis://localhost:6400",
		"",
	}, "\n"))
	plan := f.plan(t, f.copyDir(t, "one"))
	if plan.RegistryErr != nil {
		t.Fatal(plan.RegistryErr)
	}
	wantValues(t, plan.Files, map[string]string{
		"PORT":              "9100",
		"WEB_PORT":          "3100",
		"API_URL":           "http://localhost:4100/v1?x=1",
		"API_PORT":          "4100",
		"ADMIN_URL":         "http://user:pa55@127.0.0.1:3100/admin",
		"WS_URL":            "ws://[::1]:4100",
		"HOST":              "app.localhost:3100",
		"CORS":              "http://localhost:3100, https://example.com:3000,http://0.0.0.0:4100",
		"DATABASE_URL":      "postgres://u:p@localhost:5432/db",
		"REDIS_URL":         "redis://localhost:6390",
		"ELASTICSEARCH_URL": "http://localhost:9250",
		"SEARCH_URL":        "http://localhost:9200",
		"STORAGE_URL":       "http://localhost:9001",
		"PUBLIC_URL":        "https://example.com:4000",
		"NO_PORT":           "http://localhost",
		"OTHER_URL":         "http://user:pw@localhost:7777",
		"LOW_PORT":          "80",
		"SHARED_PORT":       "6400",
		"CACHE_URL":         "redis://localhost:6400",
	})
	// An agent sees moved port numbers and nothing else.
	want := map[string]string{"PORT": "9100", "WEB_PORT": "3100", "API_PORT": "4100"}
	if len(plan.Ports) != len(want) {
		t.Fatalf("ports = %v, want %v", plan.Ports, want)
	}
	wantValues(t, plan.Ports, want)
}

func TestMainFolderIsLeftAlone(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\n")
	plan := f.manager.Plan(context.Background(), Input{MainRoot: f.main, CopyRoot: f.main, ProjectEnv: map[string]string{"PORT": "3000"}})
	if plan.Files != nil || plan.ProjectEnv != nil || plan.Ports != nil {
		t.Fatalf("the main folder got a plan: %+v", plan)
	}
}

func TestDotenvSyntaxAndPrecedence(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "A=base\nB=base\nC=base\nD=base\n"+
		"export E = spaced # comment\nS='lit ${A} # kept'\nQ=\"two\nlines\\nthree\"\n"+
		"REF=${A}-$B-${MISSING}-pa$$word\nEMPTY=\nnot a line\n")
	write(t, f.main, ".env.development", "B=dev\nC=dev\nD=dev\n")
	write(t, f.main, ".env.local", "C=local\nD=local\n")
	write(t, f.main, ".env.development.local", "D=devlocal\n")
	for _, name := range []string{".env.example", ".env.test", ".env.production", ".envrc"} {
		write(t, f.main, name, "IGNORED=1\n")
	}
	plan := f.plan(t, f.copyDir(t, "one"))
	wantValues(t, plan.Files, map[string]string{
		"A": "base", "B": "dev", "C": "local", "D": "devlocal", "E": "spaced",
		"S": "lit ${A} # kept", "Q": "two\nlines\nthree", "REF": "base-dev-${MISSING}-pa$$word",
	})
	if _, ok := plan.Files["IGNORED"]; ok {
		t.Fatal("a non-development .env file was read")
	}
}

func TestDangerousNamesAreNeverPassed(t *testing.T) {
	f := newFixture(t)
	names := []string{
		"PATH", "HOME", "SHELL", "BASH_ENV", "ENV", "ZDOTDIR", "PROMPT_COMMAND", "PS1", "PS4", "SHELLOPTS",
		"NODE_OPTIONS", "PYTHONSTARTUP", "PYTHONPATH", "PERL5OPT", "RUBYOPT", "GIT_SSH_COMMAND", "SSH_AUTH_SOCK",
		"EDITOR", "VISUAL", "PAGER", "TERM", "TMPDIR", "USER", "DELEGIENT_DATA_DIR", "AO_X", "LD_PRELOAD",
		"DYLD_INSERT_LIBRARIES", "npm_config_script_shell", "BASH_FUNC_x", "Path",
	}
	write(t, f.main, ".env", strings.Join(names, "=evil\n")+"=evil\nSAFE=1\n")
	plan := f.plan(t, f.copyDir(t, "one"))
	if len(plan.Files) != 1 || plan.Files["SAFE"] != "1" {
		t.Fatalf("files = %v", plan.Files)
	}
}

func TestSubfoldersAndTheCopysOwnFiles(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, "web/.env", "PORT=3000\nWEB_ONLY=1\nSAME=x\n")
	write(t, f.main, "api/.env", "PORT=4000\nSAME=x\n")
	write(t, f.main, "node_modules/dep/.env", "DEP=1\n")
	write(t, f.main, ".hidden/.env", "HIDDEN=1\n")
	write(t, f.main, ".env", "MODE=main\n")
	one := f.copyDir(t, "one")
	write(t, one, ".env", "MODE=copy\n")
	plan := f.plan(t, one)
	wantValues(t, plan.Files, map[string]string{"WEB_ONLY": "1", "SAME": "x", "MODE": "copy"})
	for _, name := range []string{"PORT", "DEP", "HIDDEN"} {
		if v, ok := plan.Files[name]; ok {
			t.Errorf("%s = %q, want it left out", name, v)
		}
	}
	variables, _ := f.manager.Variables(context.Background(), Input{MainRoot: f.main})
	if len(variables) != 1 || variables[0].Name != "PORT" || variables[0].Conflict != ConflictValues || !variables[0].Moved {
		t.Fatalf("variables = %+v", variables)
	}
}

func TestProjectEnvWinsAndMoves(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\nURL=http://localhost:5000\nAPI_URL=http://localhost:${PORT}\n")
	// A folder of its own resolves the root's name too.
	write(t, f.main, "web/.env", "WEB_API=http://localhost:$PORT/api\n")
	plan := f.manager.Plan(context.Background(), Input{
		MainRoot: f.main, CopyRoot: f.copyDir(t, "one"),
		ProjectEnv: map[string]string{"PORT": "5000", "TOKEN": "t"},
	})
	wantValues(t, plan.ProjectEnv, map[string]string{"PORT": "5100", "TOKEN": "t"})
	// A reference to a name the project sets follows the project's value.
	wantValues(t, plan.Files, map[string]string{
		"URL": "http://localhost:5100", "API_URL": "http://localhost:5100", "WEB_API": "http://localhost:5100/api",
	})
	if _, ok := plan.Files["PORT"]; ok {
		t.Fatal("the .env PORT must not override the project's")
	}
}

func TestOverridesAndContradictions(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\nDB_URL=http://localhost:3000\nAPI_PORT=4000\nMINIO_URL=http://localhost:9300\n")
	in := Input{MainRoot: f.main}
	variables, _ := f.manager.Variables(context.Background(), in)
	got := map[string]Variable{}
	for _, v := range variables {
		got[v.Name] = v
	}
	if got["PORT"].Moved || got["PORT"].Conflict != ConflictPorts || got["DB_URL"].Conflict != ConflictPorts || !got["API_PORT"].Moved || got["MINIO_URL"].Moved {
		t.Fatalf("variables = %+v", variables)
	}
	in.CopyRoot = f.copyDir(t, "one")
	in.Overrides = map[string]string{"PORT": OverrideMove, "API_PORT": OverrideKeep, "MINIO_URL": OverrideMove}
	plan := f.manager.Plan(context.Background(), in)
	wantValues(t, plan.Files, map[string]string{
		"PORT": "3100", "DB_URL": "http://localhost:3100", "API_PORT": "4000", "MINIO_URL": "http://localhost:9400",
	})
}

func TestUnreadableFilesAreSkipped(t *testing.T) {
	f := newFixture(t)
	outside := filepath.Join(f.root, "outside")
	write(t, f.root, "outside", "LEAK=1\n")
	if err := os.Symlink(outside, filepath.Join(f.main, ".env")); err != nil {
		t.Skip("no symlinks")
	}
	write(t, f.main, ".env.local", "BIG="+strings.Repeat("a", maxFileSize)+"\n")
	write(t, f.main, ".env.development", "BIN=\x00\n")
	write(t, f.main, ".env.development.local", "OK=1\n")
	_, problems := f.manager.Variables(context.Background(), Input{MainRoot: f.main})
	got := map[string]string{}
	for _, p := range problems {
		got[p.Path] = p.Reason
	}
	want := map[string]string{".env": ReasonOutside, ".env.local": ReasonTooBig, ".env.development": ReasonUnread}
	for path, reason := range want {
		if got[path] != reason {
			t.Errorf("%s: %q, want %q", path, got[path], reason)
		}
	}
	plan := f.plan(t, f.copyDir(t, "one"))
	if len(plan.Files) != 1 || plan.Files["OK"] != "1" {
		t.Fatalf("files = %v", plan.Files)
	}
}

func TestOffsetsAreStableUniqueAndFreed(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\nOTHER_PORT=3100\n")
	// Another data dir (the dev app) shares only the registry.
	dev := &Manager{RegistryDir: f.manager.RegistryDir, Free: f.manager.Free}
	copies := []string{f.copyDir(t, "a"), f.copyDir(t, "b"), f.copyDir(t, "c"), f.copyDir(t, "d")}
	ports := make([]string, len(copies))
	var wg sync.WaitGroup
	for i, dir := range copies {
		wg.Add(1)
		go func() {
			defer wg.Done()
			manager := f.manager
			if i%2 == 1 {
				manager = dev
			}
			ports[i] = manager.Plan(context.Background(), Input{MainRoot: f.main, CopyRoot: dir}).Files["PORT"]
		}()
	}
	wg.Wait()
	seen := map[string]bool{"3000": true, "3100": true, "": true}
	for i, dir := range copies {
		if seen[ports[i]] {
			t.Fatalf("ports = %v", ports)
		}
		seen[ports[i]] = true
		if again := f.plan(t, dir).Files["PORT"]; again != ports[i] {
			t.Fatalf("copy %d moved from %s to %s", i, ports[i], again)
		}
	}
	if err := os.RemoveAll(copies[0]); err != nil {
		t.Fatal(err)
	}
	if got := f.plan(t, f.copyDir(t, "e")).Files["PORT"]; got != ports[0] {
		t.Fatalf("freed port %s was not reused, got %s", ports[0], got)
	}
	data, err := os.ReadFile(filepath.Join(f.manager.RegistryDir, registryFile))
	if err != nil {
		t.Fatal(err)
	}
	var entries []map[string]any
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if len(e) != 3 {
			t.Fatalf("registry entry has more than path, offset and ports: %v", e)
		}
	}
}

func TestOtherProjectsKeepTheirPorts(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\n")
	other := f.copyDir(t, "other-project")
	write(t, other, ".env", "PORT=3100\n")
	f.manager.Mains = func(context.Context) ([]Input, error) {
		return []Input{{MainRoot: f.main}, {MainRoot: other}}, nil
	}
	if got := f.plan(t, f.copyDir(t, "one")).Files["PORT"]; got != "3200" {
		t.Fatalf("PORT = %s, want 3200", got)
	}
	// The same number in a copy of the other project does not repeat it.
	got := f.manager.Plan(context.Background(), Input{MainRoot: other, CopyRoot: f.copyDir(t, "two")}).Files["PORT"]
	if got == "3200" || got == "3000" || got == "3100" {
		t.Fatalf("PORT = %s", got)
	}
}

func TestLaterCollisionWarnsAndKeepsTheOffset(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\n")
	one := f.copyDir(t, "one")
	f.plan(t, one)
	other := f.copyDir(t, "other-project")
	write(t, other, ".env", "PORT=4100\n")
	f.manager.Mains = func(context.Context) ([]Input, error) { return []Input{{MainRoot: other}}, nil }
	write(t, f.main, ".env", "PORT=3000\nAPI_PORT=4000\n")
	plan := f.plan(t, one)
	if plan.Files["API_PORT"] != "4100" || len(plan.Busy) != 1 || plan.Busy[0] != 4100 {
		t.Fatalf("files = %v, busy = %v", plan.Files, plan.Busy)
	}
	// It is said again for as long as the other reservation stands.
	if again := f.plan(t, one); len(again.Busy) != 1 || again.Busy[0] != 4100 || again.Files["API_PORT"] != "4100" {
		t.Fatalf("second time: files = %v, busy = %v", again.Files, again.Busy)
	}
}

func TestBusyPortsWarnUnlessTheCopyHoldsThem(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\n")
	one := f.copyDir(t, "one")
	f.plan(t, one)
	f.manager.Free = func(context.Context, int) bool { return false }
	f.manager.Own = func(context.Context, int, string) bool { return false }
	if plan := f.plan(t, one); len(plan.Busy) != 1 || plan.Files["PORT"] != "3100" {
		t.Fatalf("busy = %v, files = %v", plan.Busy, plan.Files)
	}
	f.manager.Own = func(context.Context, int, string) bool { return true }
	if plan := f.plan(t, one); len(plan.Busy) != 0 {
		t.Fatalf("busy = %v", plan.Busy)
	}
}

func TestRealListenerIsBusy(t *testing.T) {
	for _, address := range []string{"127.0.0.1:0", "[::1]:0", "0.0.0.0:0"} {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			continue
		}
		_, port, _ := net.SplitHostPort(listener.Addr().String())
		n, _ := strconv.Atoi(port)
		if portFree(context.Background(), n) {
			t.Errorf("%s: port %d reported free", address, n)
		}
		_ = listener.Close()
	}
}

func TestDamagedOrLockedRegistryMovesNothing(t *testing.T) {
	f := newFixture(t)
	write(t, f.main, ".env", "PORT=3000\nK=v\n")
	write(t, f.manager.RegistryDir, registryFile, "{broken")
	plan := f.plan(t, f.copyDir(t, "one"))
	if plan.RegistryErr == nil || plan.Files["PORT"] != "3000" || len(plan.Ports) != 0 {
		t.Fatalf("plan = %+v", plan)
	}
	data, _ := os.ReadFile(filepath.Join(f.manager.RegistryDir, registryFile))
	if string(data) != "{broken" {
		t.Fatal("a damaged registry was overwritten")
	}
	if err := os.Remove(filepath.Join(f.manager.RegistryDir, registryFile)); err != nil {
		t.Fatal(err)
	}
	lock, err := datadirlock.AcquireNamed(context.Background(), f.manager.RegistryDir, registryLock, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Release() }()
	if plan := f.plan(t, f.copyDir(t, "one")); plan.RegistryErr == nil || plan.Files["PORT"] != "3000" {
		t.Fatalf("plan = %+v", plan)
	}
}
