package previewserver

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/copyenv"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

const marker = "MARKER-preview-secret"

type copyProjects struct{ record domain.ProjectRecord }

func (p copyProjects) GetProject(context.Context, string) (domain.ProjectRecord, bool, error) {
	return p.record, true, nil
}

func (p copyProjects) ListProjects(context.Context) ([]domain.ProjectRecord, error) {
	return []domain.ProjectRecord{p.record}, nil
}

type history struct{ commands []string }

func (h *history) ServerStarted(_ context.Context, run domain.ServerRun) (int64, error) {
	h.commands = append(h.commands, run.Command+" "+run.URL)
	return 1, nil
}
func (h *history) ServerStopped(context.Context, int64, time.Time, string) error { return nil }

type copyFixture struct {
	base, main, registry string
	record               domain.ProjectRecord
	manager              *Manager
	log                  bytes.Buffer
}

// freePorts returns two ports that are free together with the ones a first
// copy moves them to.
func freePorts(t *testing.T) (web, api int) {
	t.Helper()
	free := func(p int) bool { return copyenv.PortFree(t.Context(), p) && copyenv.PortFree(t.Context(), p+100) }
	for p := 41000; p < 48000; p += 211 {
		if free(p) && free(p+1) {
			return p, p + 1
		}
	}
	t.Fatal("no free ports")
	return 0, 0
}

func newCopyFixture(t *testing.T, env string, projectEnv map[string]string) *copyFixture {
	t.Helper()
	f := &copyFixture{base: t.TempDir()}
	f.main = filepath.Join(f.base, "main")
	f.registry = filepath.Join(f.base, "registry")
	writeFile(t, filepath.Join(f.main, ".env"), "SECRET="+marker+"\n"+env)
	f.record = domain.ProjectRecord{ID: "app", Path: f.main, Config: domain.ProjectConfig{Env: projectEnv}}
	f.manager = New(slog.New(slog.NewTextHandler(&f.log, nil)))
	f.manager.SetCopyEnv(copyenv.NewProjects(copyProjects{f.record}, f.registry))
	t.Cleanup(f.manager.Close)
	return f
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// copyDir makes a copy with one preview configuration, which writes the
// environment it receives to the returned file.
func (f *copyFixture) copyDir(t *testing.T, name string, cfg Configuration) (dir, envFile string) {
	t.Helper()
	dir = filepath.Join(f.base, name)
	envFile = filepath.Join(f.base, name+".env-out")
	env := map[string]string{"DELEGIENT_PREVIEW_TEST_HELPER": "1", "DELEGIENT_PREVIEW_ENV_FILE": envFile}
	for k, v := range cfg.Env {
		env[k] = v
	}
	cfg.Env = env
	cfg.Name, cfg.RuntimeExecutable, cfg.ReadyTimeoutMillis = "web", os.Args[0], 10000
	cfg.RuntimeArgs = append([]string{"-test.run=^TestPreviewServerHelper$", "--"}, cfg.RuntimeArgs...)
	body, err := json.Marshal(launchFile{Version: 1, Configurations: []Configuration{cfg}})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, ".delegient", "launch.json"), string(body))
	return dir, envFile
}

func (f *copyFixture) start(t *testing.T, session domain.SessionID, project domain.ProjectID, dir, envFile string) (Status, map[string]string) {
	t.Helper()
	status, err := f.manager.Start(t.Context(), session, project, dir, "", f.record.Config.Env)
	if err != nil {
		t.Fatalf("Start: %v %v", err, status.Logs)
	}
	data, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), marker) || strings.Contains(f.log.String(), marker) || strings.Contains(strings.Join(status.Logs, "\n"), marker) {
		t.Fatal("a .env value reached the preview or its logs")
	}
	env := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		name, value, _ := strings.Cut(line, "=")
		env[name] = value
	}
	return status, env
}

func wantEnv(t *testing.T, got, want map[string]string) {
	t.Helper()
	for name, value := range want {
		if got[name] != value {
			t.Errorf("%s = %q, want %q", name, got[name], value)
		}
	}
}

func itoa(n int) string     { return strconv.Itoa(n) }
func local(port int) string { return "http://localhost:" + itoa(port) }
func loop(port int) string  { return "http://127.0.0.1:" + itoa(port) + "/" }

// fullSetup cites the web port in every place a preview receives: the .env
// files, the project env, launch.json env and url.
func fullSetup(t *testing.T, web, api int) *copyFixture {
	return newCopyFixture(t,
		"PORT="+itoa(web)+"\nWEB_PORT="+itoa(web)+"\nVITE_API_PORT="+itoa(api)+"\n",
		map[string]string{"WEB_URL": local(web), "CORS_ORIGIN": local(web), "API_URL": local(api), "OTHER": "kept"})
}

func fullConfig(web, api int) Configuration {
	return Configuration{
		Port: web, URL: local(web) + "/",
		Env: map[string]string{"PUBLIC_URL": local(web), "BACKEND": local(api), "SELF": "http://localhost:${PORT}"},
	}
}

func TestPreviewOfTwoCopiesEachGetsItsOwnPorts(t *testing.T) {
	web, api := freePorts(t)
	f := fullSetup(t, web, api)
	rec := &history{}
	f.manager.SetRecorder(rec)
	cfg := fullConfig(web, api)
	cfg.RuntimeArgs = []string{"--port", "${PORT}"}

	seen := map[int]bool{}
	for _, name := range []string{"one", "two"} {
		dir, out := f.copyDir(t, name, cfg)
		status, env := f.start(t, domain.SessionID(name), "app", dir, out)
		offset := status.Port - web
		if offset == 0 || offset%100 != 0 || seen[offset] {
			t.Fatalf("%s: port = %d", name, status.Port)
		}
		seen[offset] = true
		movedWeb, movedAPI := local(web+offset), local(api+offset)
		wantEnv(t, env, map[string]string{
			"PORT": itoa(web + offset), "WEB_PORT": itoa(web + offset), "VITE_API_PORT": itoa(api + offset),
			"WEB_URL": movedWeb, "CORS_ORIGIN": movedWeb, "API_URL": movedAPI, "OTHER": "kept",
			"PUBLIC_URL": movedWeb, "BACKEND": movedAPI, "SELF": movedWeb, "PATH": os.Getenv("PATH"),
		})
		if status.URL != movedWeb+"/" {
			t.Fatalf("url = %q", status.URL)
		}
	}
	if strings.Contains(strings.Join(rec.commands, " "), marker) {
		t.Fatal("a .env value reached the history")
	}
}

// A port typed in the command, and one nothing says the server takes from
// outside, stay in everything the preview receives. Other ports still move.
func TestPreviewPortThatCannotMoveStaysEverywhere(t *testing.T) {
	for name, adjust := range map[string]func(*Configuration, int){
		"written number": func(c *Configuration, web int) {
			c.RuntimeArgs = []string{"--port=" + itoa(web)}
			c.AutoPort = true
		},
		"no placeholder and no autoPort": func(c *Configuration, web int) {
			delete(c.Env, "SELF")
			c.Env["DELEGIENT_PREVIEW_LISTEN"] = itoa(web)
		},
	} {
		t.Run(name, func(t *testing.T) {
			web, api := freePorts(t)
			f := fullSetup(t, web, api)
			cfg := fullConfig(web, api)
			adjust(&cfg, web)
			dir, out := f.copyDir(t, "one", cfg)
			status, env := f.start(t, "one", "app", dir, out)
			if status.Port != web || status.URL != local(web)+"/" {
				t.Fatalf("port %d url %q, want %d", status.Port, status.URL, web)
			}
			same := local(web)
			wantEnv(t, env, map[string]string{
				"PORT": itoa(web), "WEB_URL": same, "CORS_ORIGIN": same, "PUBLIC_URL": same,
				"API_URL": local(api + 100), "BACKEND": local(api + 100), "VITE_API_PORT": itoa(api + 100),
			})
			// The .env variable that names the port is not passed at all.
			if value, set := env["WEB_PORT"]; set {
				t.Errorf("WEB_PORT = %q, want unset", value)
			}
		})
	}
}

func TestPreviewAutoPortEverythingFollowsTheChosenPort(t *testing.T) {
	web, api := freePorts(t)
	f := fullSetup(t, web, api)
	cfg := fullConfig(web, api)
	cfg.AutoPort = true
	dir, out := f.copyDir(t, "one", cfg)

	// Free: the copy's own port.
	status, _ := f.start(t, "one", "app", dir, out)
	if status.Port != web+100 {
		t.Fatalf("port = %d, want %d", status.Port, web+100)
	}
	if _, err := f.manager.Stop(t.Context(), "one"); err != nil {
		t.Fatal(err)
	}

	// Busy, as when a terminal of the copy holds it: another one.
	holder, err := net.Listen("tcp", net.JoinHostPort("::1", itoa(web+100)))
	if err != nil {
		t.Skip("no IPv6 loopback")
	}
	defer func() { _ = holder.Close() }()
	status, env := f.start(t, "one", "app", dir, out)
	chosen := status.Port
	if chosen == web+100 || chosen == web {
		t.Fatalf("port = %d, want another one", chosen)
	}
	want := local(chosen)
	wantEnv(t, env, map[string]string{
		"PORT": itoa(chosen), "WEB_PORT": itoa(chosen), "WEB_URL": want, "CORS_ORIGIN": want,
		"PUBLIC_URL": want, "SELF": want, "API_URL": local(api + 100),
	})
	if status.URL != want+"/" {
		t.Fatalf("url = %q, want %q", status.URL, want)
	}
}

func TestPreviewFixedMovedPortInUse(t *testing.T) {
	web, _ := freePorts(t)
	f := newCopyFixture(t, "", nil)
	dir, _ := f.copyDir(t, "one", Configuration{Port: web, RuntimeArgs: []string{"${PORT}"}})
	holder, err := net.Listen("tcp", net.JoinHostPort("::1", itoa(web+100)))
	if err != nil {
		t.Skip("no IPv6 loopback")
	}
	// A first plan would skip a busy offset, so it is reserved before the port is taken.
	_ = holder.Close()
	if _, err := f.manager.copyEnv.ForCopy(t.Context(), "app", dir); err != nil {
		t.Fatal(err)
	}
	holder, err = net.Listen("tcp", net.JoinHostPort("::1", itoa(web+100)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Close() }()
	_, err = f.manager.Start(t.Context(), "one", "app", dir, "", nil)
	assertPreviewErrorCode(t, err, "PREVIEW_PORT_IN_USE")
	if !strings.Contains(err.Error(), itoa(web+100)) {
		t.Fatalf("error = %v, want the copy's port", err)
	}
}

func TestPreviewWithoutPortAndURLNumbers(t *testing.T) {
	web, api := freePorts(t)
	f := newCopyFixture(t, "", map[string]string{"API_URL": local(api), "HEALTH": local(web)})
	dir, out := f.copyDir(t, "one", Configuration{AutoPort: true})
	status, env := f.start(t, "one", "app", dir, out)
	if status.URL != loop(status.Port) {
		t.Fatalf("url = %q", status.URL)
	}
	wantEnv(t, env, map[string]string{"API_URL": local(api + 100), "HEALTH": local(web + 100)})

	// A url with its own number and no port: the server keeps that number.
	dir, out = f.copyDir(t, "two", Configuration{AutoPort: true, URL: local(web), Env: map[string]string{"DELEGIENT_PREVIEW_LISTEN": itoa(web)}})
	status, env = f.start(t, "two", "app", dir, out)
	if status.URL != local(web) || env["HEALTH"] != local(web) {
		t.Fatalf("url = %q HEALTH = %q", status.URL, env["HEALTH"])
	}
}

func TestPreviewInASubfolderReadsTheCopyRoot(t *testing.T) {
	web, _ := freePorts(t)
	f := newCopyFixture(t, "", nil)
	dir, out := f.copyDir(t, "one", Configuration{Port: web, Cwd: "apps/web", RuntimeArgs: []string{"${PORT}"}})
	if err := os.MkdirAll(filepath.Join(dir, "apps", "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	if status, _ := f.start(t, "one", "app", dir, out); status.Port != web+100 {
		t.Fatalf("port = %d", status.Port)
	}
}

// The main folder, a session that is no worker's and a damaged registry start
// the preview as configured.
func TestPreviewUnmoved(t *testing.T) {
	web, api := freePorts(t)
	configure := func(t *testing.T) (*copyFixture, Configuration) {
		return fullSetup(t, web, api), Configuration{Port: web, RuntimeArgs: []string{"${PORT}"}}
	}
	for name, setup := range map[string]func(*testing.T, *copyFixture, Configuration) (domain.ProjectID, string, string){
		"main folder": func(t *testing.T, f *copyFixture, cfg Configuration) (domain.ProjectID, string, string) {
			tmp, out := f.copyDir(t, "one", cfg)
			data, err := os.ReadFile(filepath.Join(tmp, ".delegient", "launch.json"))
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(f.main, ".delegient", "launch.json"), string(data))
			return "app", f.main, out
		},
		"orchestrator": func(t *testing.T, f *copyFixture, cfg Configuration) (domain.ProjectID, string, string) {
			dir, out := f.copyDir(t, "one", cfg)
			return "", dir, out
		},
		"damaged registry": func(t *testing.T, f *copyFixture, cfg Configuration) (domain.ProjectID, string, string) {
			dir, out := f.copyDir(t, "one", cfg)
			writeFile(t, filepath.Join(f.registry, "registry.json"), "{broken")
			return "app", dir, out
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, cfg := configure(t)
			project, dir, out := setup(t, f, cfg)
			status, env := f.start(t, "one", project, dir, out)
			wantEnv(t, env, map[string]string{"PORT": itoa(web), "WEB_URL": local(web), "API_URL": local(api)})
			if _, set := env["VITE_API_PORT"]; set || status.Port != web {
				t.Fatalf("port = %d, env moved", status.Port)
			}
			if (name == "damaged registry") != strings.Contains(f.log.String(), "preview ports not moved") {
				t.Fatalf("log = %s", f.log.String())
			}
		})
	}
}

// A port another copy reserved is taken even while nothing listens on it: that
// copy's server may just not have started.
func TestPreviewPortReservedByAnotherCopy(t *testing.T) {
	for _, auto := range []bool{false, true} {
		t.Run("autoPort="+strconv.FormatBool(auto), func(t *testing.T) {
			api, _ := freePorts(t)
			f := newCopyFixture(t, "API_PORT="+itoa(api)+"\n", nil)
			cfg := Configuration{Port: api + 100, AutoPort: auto, RuntimeArgs: []string{"${PORT}"}}
			one := filepath.Join(f.base, "one")
			two := filepath.Join(f.base, "two")
			for _, dir := range []string{one, two} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if _, err := f.manager.copyEnv.ForCopy(t.Context(), "app", dir); err != nil {
					t.Fatal(err)
				}
			}
			var logs bytes.Buffer
			f.manager.log = slog.New(slog.NewTextHandler(&logs, nil))
			defer func() {
				if !strings.Contains(logs.String(), "another copy reserved") {
					t.Errorf("logs = %q, want the reservation named", logs.String())
				}
			}()
			// The first copy's preview now moves onto the second's API port.
			dir, out := f.copyDir(t, "one", cfg)
			if !auto {
				_, err := f.manager.Start(t.Context(), "one", "app", dir, "", nil)
				assertPreviewErrorCode(t, err, "PREVIEW_PORT_IN_USE")
				return
			}
			status, env := f.start(t, "one", "app", dir, out)
			if status.Port == api+200 || env["PORT"] != itoa(status.Port) {
				t.Fatalf("port = %d, PORT = %q, want one no copy holds", status.Port, env["PORT"])
			}
		})
	}
}

// autoPort never settles on a port another copy or main folder holds, even one
// picked at random.
func TestReserveCopyPortSkipsTakenPicks(t *testing.T) {
	var refused []int
	port, listener, err := reserveCopyPort(t.Context(), 0, 0, true, false, func(p int) bool {
		if len(refused) == 3 {
			return false
		}
		refused = append(refused, p)
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	if len(refused) != 3 || slices.Contains(refused, port) {
		t.Fatalf("port = %d, refused %v", port, refused)
	}
}

// "Keep" leaves a number where it is in everything a preview receives.
func TestPreviewKeepsAPortMarkedNotToMove(t *testing.T) {
	web, api := freePorts(t)
	f := fullSetup(t, web, api)
	f.record.Config.PortOverrides = map[string]string{"PORT": copyenv.OverrideKeep}
	f.manager.SetCopyEnv(copyenv.NewProjects(copyProjects{f.record}, f.registry))
	cfg := fullConfig(web, api)
	cfg.RuntimeArgs = []string{"--port", "${PORT}"}
	dir, out := f.copyDir(t, "one", cfg)
	status, env := f.start(t, "one", "app", dir, out)
	same := local(web)
	if status.Port != web || status.URL != same+"/" {
		t.Fatalf("port %d url %q, want %d", status.Port, status.URL, web)
	}
	wantEnv(t, env, map[string]string{
		"PORT": itoa(web), "WEB_URL": same, "PUBLIC_URL": same, "SELF": same, "API_URL": local(api + 100),
	})
}

// Neither the configured value of a project variable nor the moved one reaches
// logs, errors or the server history.
func TestPreviewHidesProjectValuesAsConfiguredAndAsMoved(t *testing.T) {
	web, _ := freePorts(t)
	secret := "http://localhost:" + itoa(web) + "/" + marker
	f := newCopyFixture(t, "", map[string]string{"HOOK": secret})
	rec := &history{}
	f.manager.SetRecorder(rec)
	dir, _ := f.copyDir(t, "one", Configuration{Port: web, RuntimeArgs: []string{"${PORT}"}, Env: map[string]string{"DELEGIENT_PREVIEW_LEAK": "HOOK"}})
	status, err := f.manager.Start(t.Context(), "one", "app", dir, "", f.record.Config.Env)
	if err == nil {
		t.Fatal("Start succeeded, want the server to exit")
	}
	logs := strings.Join(status.Logs, "\n")
	all := strings.Join([]string{err.Error(), status.Error, logs, f.log.String(), strings.Join(rec.commands, " ")}, "\n")
	for _, value := range []string{secret, "http://localhost:" + itoa(web+100) + "/" + marker} {
		if strings.Contains(all, value) {
			t.Errorf("%q leaked: %s", value, all)
		}
	}
	if strings.Count(logs, "[REDACTED]") != 2 {
		t.Fatalf("logs = %q, want both values hidden", logs)
	}
}

// A copy that later comes to a number another one holds does not take it from
// the holder: the holder's preview still starts there.
func TestLateClaimDoesNotBlockTheHolder(t *testing.T) {
	for name, claim := range map[string]func(dir string, port int) (file, body string){
		"movable preview": func(_ string, port int) (string, string) {
			return ".delegient/launch.json", `{"configurations":[{"port":` + itoa(port+100) + `,"autoPort":true}]}`
		},
		"fixed preview": func(_ string, port int) (string, string) {
			return ".delegient/launch.json", `{"configurations":[{"port":` + itoa(port+200) + `}]}`
		},
		".env port": func(_ string, port int) (string, string) {
			return ".env", "OTHER_PORT=" + itoa(port+100) + "\n"
		},
	} {
		t.Run(name, func(t *testing.T) {
			api, _ := freePorts(t)
			f := newCopyFixture(t, "API_PORT="+itoa(api)+"\n", nil)
			one, two := filepath.Join(f.base, "one"), filepath.Join(f.base, "two")
			for _, dir := range []string{one, two} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if _, err := f.manager.copyEnv.ForCopy(t.Context(), "app", dir); err != nil {
					t.Fatal(err)
				}
			}
			file, body := claim(one, api)
			writeFile(t, filepath.Join(one, file), body)
			late, err := f.manager.copyEnv.ForCopy(t.Context(), "app", one)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(late.Reserved, api+200) {
				t.Fatalf("reserved = %v, want the late copy to see %d", late.Reserved, api+200)
			}
			dir, out := f.copyDir(t, "two", Configuration{Port: api, RuntimeArgs: []string{"${PORT}"}})
			if status, _ := f.start(t, "two", "app", dir, out); status.Port != api+200 {
				t.Fatalf("port = %d, want %d", status.Port, api+200)
			}
		})
	}
}

// Past the limit of picks nothing is handed out or left open.
func TestReserveCopyPortGivesUp(t *testing.T) {
	var refused []int
	_, listener, err := reserveCopyPort(t.Context(), 0, 0, true, false, func(p int) bool {
		refused = append(refused, p)
		return true
	})
	assertPreviewErrorCode(t, err, "PREVIEW_PORT_UNAVAILABLE")
	if listener != nil {
		t.Fatal("a listener was returned")
	}
	// The first call asks about the preferred port, which is none.
	for _, port := range refused[1:] {
		if !copyenv.PortFree(t.Context(), port) {
			t.Fatalf("port %d is still held", port)
		}
	}
	if len(refused) != maxPortPicks+1 {
		t.Fatalf("asked %d times", len(refused))
	}
}

// autoPort checks the configured number too, unless the command writes it.
func TestReserveCopyPortConfiguredNumberTaken(t *testing.T) {
	configured, _ := freePorts(t)
	for _, written := range []bool{false, true} {
		port, listener, err := reserveCopyPort(t.Context(), configured, configured, true, written,
			func(p int) bool { return p == configured })
		if err != nil {
			t.Fatal(err)
		}
		_ = listener.Close()
		if (port == configured) != written {
			t.Fatalf("written %v: port = %d", written, port)
		}
	}
}

// One copy already holds 65500 by moving 65400; another's 65500 cannot move, and
// autoPort must not settle there while the first server has yet to start.
func TestPreviewAutoPortConfiguredNumberHeldByAnotherCopy(t *testing.T) {
	f := newCopyFixture(t, "", nil)
	one := filepath.Join(f.base, "one")
	writeFile(t, filepath.Join(one, ".delegient", "launch.json"), `{"configurations":[{"port":65400,"autoPort":true}]}`)
	plan, err := f.manager.copyEnv.ForCopy(t.Context(), "app", one)
	if err != nil || plan.Moved[65400] != 65500 {
		t.Fatalf("plan: %v %v", plan.Moved, err)
	}
	dir, out := f.copyDir(t, "two", Configuration{Port: 65500, AutoPort: true})
	status, env := f.start(t, "two", "app", dir, out)
	if status.Port == 65500 || env["PORT"] != itoa(status.Port) {
		t.Fatalf("port = %d, PORT = %q", status.Port, env["PORT"])
	}
}

// Two copies come to one number. Whoever had it keeps it however often they are
// planned, and the other is told every time.
func TestTwoCopiesTakingTurnsOverOnePort(t *testing.T) {
	for _, lateFirst := range []bool{false, true} {
		t.Run("late copy plans first="+strconv.FormatBool(lateFirst), func(t *testing.T) {
			api, _ := freePorts(t)
			f := newCopyFixture(t, "API_PORT="+itoa(api)+"\n", nil)
			late, owner := filepath.Join(f.base, "one"), filepath.Join(f.base, "two")
			plan := func(dir string) copyenv.Plan {
				p, err := f.manager.copyEnv.ForCopy(t.Context(), "app", dir)
				if err != nil {
					t.Fatal(err)
				}
				return p
			}
			for _, dir := range []string{late, owner} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				plan(dir)
			}
			writeFile(t, filepath.Join(late, ".env"), "OTHER_PORT="+itoa(api+100)+"\n")
			order := []string{owner, late}
			if lateFirst {
				order = []string{late, owner}
			}
			for turn := range 3 {
				for _, dir := range order {
					busy := plan(dir).Busy
					if clashes := slices.Contains(busy, api+200); clashes != (dir == late) {
						t.Fatalf("turn %d, %s: busy = %v", turn, filepath.Base(dir), busy)
					}
				}
			}
			cfg := Configuration{Port: api + 100, RuntimeArgs: []string{"${PORT}"}}
			dir, _ := f.copyDir(t, "one", cfg)
			_, err := f.manager.Start(t.Context(), "one", "app", dir, "", nil)
			assertPreviewErrorCode(t, err, "PREVIEW_PORT_IN_USE")
			cfg.Port = api
			dir, out := f.copyDir(t, "two", cfg)
			if status, _ := f.start(t, "two", "app", dir, out); status.Port != api+200 {
				t.Fatalf("port = %d, want %d", status.Port, api+200)
			}
		})
	}
}

// "Do not move" with autoPort tries the number as it would without copies, even
// though the project's main folder declares it, but not over another copy.
func TestPreviewAutoPortOnANumberMarkedNotToMove(t *testing.T) {
	for _, name := range []string{"free", "listening", "reserved by another copy"} {
		t.Run(name, func(t *testing.T) {
			web, _ := freePorts(t)
			f := newCopyFixture(t, "PORT="+itoa(web)+"\n", nil)
			f.record.Config.PortOverrides = map[string]string{"PORT": copyenv.OverrideKeep}
			f.manager.SetCopyEnv(copyenv.NewProjects(copyProjects{f.record}, f.registry))
			switch name {
			case "listening":
				holder, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", itoa(web)))
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = holder.Close() }()
			case "reserved by another copy":
				other := filepath.Join(f.base, "other")
				writeFile(t, filepath.Join(other, ".delegient", "launch.json"), `{"configurations":[{"port":`+itoa(web)+`}]}`)
				if _, err := f.manager.copyEnv.ForCopy(t.Context(), "app", other); err != nil {
					t.Fatal(err)
				}
			}
			dir, out := f.copyDir(t, "one", Configuration{Port: web, AutoPort: true})
			status, env := f.start(t, "one", "app", dir, out)
			if (status.Port == web) != (name == "free") || env["PORT"] != itoa(status.Port) {
				t.Fatalf("port = %d, PORT = %q, configured %d", status.Port, env["PORT"], web)
			}
		})
	}
}

// Without autoPort a preview whose number cannot shift still gives way to
// another copy's reservation. A command that cannot move, and a number only the
// project's own main folder declares, open as they always have.
func TestPreviewUnshiftedPortWithoutAutoPort(t *testing.T) {
	for name, tc := range map[string]struct {
		heldByCopy, fixedCommand, refused bool
	}{
		"held by another copy":                  {heldByCopy: true, refused: true},
		"held by another copy, fixed command":   {heldByCopy: true, fixedCommand: true},
		"declared by its own main folder alone": {},
	} {
		t.Run(name, func(t *testing.T) {
			if !copyenv.PortFree(t.Context(), 65500) {
				t.Skip("65500 is busy")
			}
			f := newCopyFixture(t, "", nil)
			if tc.heldByCopy {
				one := filepath.Join(f.base, "one")
				writeFile(t, filepath.Join(one, ".delegient", "launch.json"), `{"configurations":[{"port":65400,"autoPort":true}]}`)
				plan, err := f.manager.copyEnv.ForCopy(t.Context(), "app", one)
				if err != nil || plan.Moved[65400] != 65500 {
					t.Fatalf("plan: %v %v", plan.Moved, err)
				}
			}
			writeFile(t, filepath.Join(f.main, ".delegient", "launch.json"), `{"configurations":[{"port":65500,"autoPort":true}]}`)
			cfg := Configuration{Port: 65500, RuntimeArgs: []string{"--port", "${PORT}"}}
			if tc.fixedCommand {
				cfg = Configuration{Port: 65500, Env: map[string]string{"DELEGIENT_PREVIEW_LISTEN": "65500"}}
			}
			dir, out := f.copyDir(t, "two", cfg)
			if tc.refused {
				_, err := f.manager.Start(t.Context(), "two", "app", dir, "", nil)
				assertPreviewErrorCode(t, err, "PREVIEW_PORT_IN_USE")
				return
			}
			if status, _ := f.start(t, "two", "app", dir, out); status.Port != 65500 {
				t.Fatalf("port = %d", status.Port)
			}
		})
	}
}
