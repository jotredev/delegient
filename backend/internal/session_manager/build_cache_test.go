package sessionmanager

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// isolateBuildCacheEnv hides whatever the machine running the tests defines.
func isolateBuildCacheEnv(t *testing.T) {
	t.Helper()
	t.Setenv("GOCACHE", "")
	t.Setenv("GOLANGCI_LINT_CACHE", "")
	t.Setenv("GOENV", "off")
}

func cacheFamily(st *fakeStore, orchestrator domain.SessionID, workers ...domain.SessionID) {
	idle := domain.Activity{State: domain.ActivityIdle}
	st.sessions[orchestrator] = domain.SessionRecord{ID: orchestrator, ProjectID: "mer", Kind: domain.KindOrchestrator, Activity: idle}
	for _, id := range workers {
		st.sessions[id] = domain.SessionRecord{ID: id, ProjectID: "mer", Kind: domain.KindWorker, OrchestratorSessionID: orchestrator, Activity: idle}
	}
}

func cacheManager(t *testing.T) (*Manager, *fakeStore, string) {
	t.Helper()
	isolateBuildCacheEnv(t)
	m, st, _, _ := newManager()
	m.dataDir = t.TempDir()
	return m, st, m.dataDir
}

func writeCacheFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// fillCache puts a file in orchestrator's cache and returns its folder.
func fillCache(t *testing.T, dataDir string, orchestrator domain.SessionID) string {
	t.Helper()
	dir := filepath.Join(dataDir, "caches", string(orchestrator))
	writeCacheFile(t, filepath.Join(dir, "go-build", "object"))
	return dir
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestBuildCacheEnvIsSharedByOneOrchestratorOnly(t *testing.T) {
	m, st, dataDir := cacheManager(t)
	cacheFamily(st, "mer-o1", "mer-w1")
	cacheFamily(st, "mer-o2", "mer-w2")
	st.sessions["mer-solo"] = domain.SessionRecord{ID: "mer-solo", ProjectID: "mer", Kind: domain.KindWorker}

	for id, orchestrator := range map[domain.SessionID]string{"mer-o1": "mer-o1", "mer-w1": "mer-o1", "mer-o2": "mer-o2", "mer-w2": "mer-o2"} {
		env := m.runtimeEnv(context.Background(), id, "mer", "", nil)
		base := filepath.Join(dataDir, "caches", orchestrator)
		if env["GOCACHE"] != filepath.Join(base, "go-build") || env["GOLANGCI_LINT_CACHE"] != filepath.Join(base, "golangci-lint") {
			t.Errorf("%s: GOCACHE=%q GOLANGCI_LINT_CACHE=%q", id, env["GOCACHE"], env["GOLANGCI_LINT_CACHE"])
		}
	}
	env := m.runtimeEnv(context.Background(), "mer-solo", "mer", "", nil)
	if _, set := env["GOCACHE"]; set {
		t.Errorf("a session without an orchestrator got GOCACHE=%q", env["GOCACHE"])
	}
}

func TestSpawnGivesTheCacheInTerminalAndChat(t *testing.T) {
	isolateBuildCacheEnv(t)
	for _, mode := range []domain.SessionMode{domain.SessionModeTUI, domain.SessionModeChat} {
		t.Run(string(mode), func(t *testing.T) {
			chat := &recordingLauncher{}
			m, st, rt := newChatManager(chat)
			m.dataDir = t.TempDir()
			cacheFamily(st, "mer-o1")
			rec, _, _, err := m.Spawn(t.Context(), ports.SpawnConfig{
				ProjectID: chatTestProject, Kind: domain.KindWorker, Harness: domain.HarnessCodex,
				RequestedMode: mode, ParentSessionID: "mer-o1", Prompt: "do it",
			})
			if err != nil {
				t.Fatal(err)
			}
			var env map[string]string
			if mode == domain.SessionModeChat {
				env = chat.started[len(chat.started)-1].Env
			} else {
				env = rt.lastCfg.Env
			}
			want := filepath.Join(m.dataDir, "caches", "mer-o1", "go-build")
			if env["GOCACHE"] != want {
				t.Errorf("%s: GOCACHE=%q, want %q", rec.ID, env["GOCACHE"], want)
			}
		})
	}
}

func TestBuildCacheEnvKeepsWhatThePersonOrProjectDefines(t *testing.T) {
	cases := map[string]struct {
		setup   func(t *testing.T)
		project map[string]string
		wantGo  string
	}{
		"project":     {project: map[string]string{"GOCACHE": "/project/go"}, wantGo: "/project/go"},
		"environment": {setup: func(t *testing.T) { t.Setenv("GOCACHE", "/person/go") }},
		"go env file": {setup: func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "env")
			if err := os.WriteFile(file, []byte("GOCACHE=/person/go\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GOENV", file)
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			m, st, dataDir := cacheManager(t)
			cacheFamily(st, "mer-o1")
			if tc.setup != nil {
				tc.setup(t)
			}
			env := m.runtimeEnv(context.Background(), "mer-o1", "mer", "", tc.project)
			if env["GOCACHE"] != tc.wantGo {
				t.Errorf("GOCACHE=%q, want %q", env["GOCACHE"], tc.wantGo)
			}
			if want := filepath.Join(dataDir, "caches", "mer-o1", "golangci-lint"); env["GOLANGCI_LINT_CACHE"] != want {
				t.Errorf("GOLANGCI_LINT_CACHE=%q, want %q", env["GOLANGCI_LINT_CACHE"], want)
			}
		})
	}
}

func TestBuildCacheEnvReplacesAValueDelegientSetItself(t *testing.T) {
	m, st, dataDir := cacheManager(t)
	cacheFamily(st, "mer-o1")
	t.Setenv("GOCACHE", filepath.Join(dataDir, "caches", "mer-other", "go-build"))
	env := m.runtimeEnv(context.Background(), "mer-o1", "mer", "", nil)
	if want := filepath.Join(dataDir, "caches", "mer-o1", "go-build"); env["GOCACHE"] != want {
		t.Errorf("GOCACHE=%q, want %q", env["GOCACHE"], want)
	}
}

func TestReclaimBuildCacheRemovesOnlyThatOrchestrators(t *testing.T) {
	m, st, dataDir := cacheManager(t)
	cacheFamily(st, "mer-o1", "mer-w1")
	cacheFamily(st, "mer-o2", "mer-w2")
	one, two := fillCache(t, dataDir, "mer-o1"), fillCache(t, dataDir, "mer-o2")

	m.ReclaimBuildCache(context.Background(), "mer-o1")
	m.waitBuildCacheRemovals()

	if exists(one) || !exists(two) {
		t.Fatalf("after reclaiming mer-o1: mer-o1 exists=%v, mer-o2 exists=%v", exists(one), exists(two))
	}
	entries, err := os.ReadDir(filepath.Join(dataDir, "caches"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "mer-o2" && entry.Name()[0] != '.' {
			t.Errorf("left behind %s", entry.Name())
		}
	}
}

func TestReclaimBuildCacheNeverFollowsASymlink(t *testing.T) {
	outside := t.TempDir()
	precious := filepath.Join(outside, "mer-o1", "precious")
	writeCacheFile(t, precious)
	cases := map[string]func(t *testing.T, dataDir string){
		"inside the cache": func(t *testing.T, dataDir string) {
			dir := fillCache(t, dataDir, "mer-o1")
			if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
				t.Fatal(err)
			}
		},
		"in place of the cache": func(t *testing.T, dataDir string) {
			if err := os.MkdirAll(filepath.Join(dataDir, "caches"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(outside, "mer-o1"), filepath.Join(dataDir, "caches", "mer-o1")); err != nil {
				t.Fatal(err)
			}
		},
		"in place of caches": func(t *testing.T, dataDir string) {
			if err := os.Symlink(outside, filepath.Join(dataDir, "caches")); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			m, st, dataDir := cacheManager(t)
			cacheFamily(st, "mer-o1")
			setup(t, dataDir)
			m.ReclaimBuildCache(context.Background(), "mer-o1")
			m.SweepBuildCaches(context.Background())
			m.waitBuildCacheRemovals()
			if !exists(precious) {
				t.Fatal("a file outside the data dir was removed")
			}
		})
	}
}

func TestReclaimBuildCacheWaitsForWhoeverIsWorking(t *testing.T) {
	busy := map[string]func(st *reviewingStore){
		"orchestrator working": func(st *reviewingStore) { setActivity(st.fakeStore, "mer-o1", domain.ActivityActive) },
		"worker working":       func(st *reviewingStore) { setActivity(st.fakeStore, "mer-w1", domain.ActivityActive) },
		"worker background task": func(st *reviewingStore) {
			rec := st.sessions["mer-w1"]
			since := time.Now()
			rec.BackgroundTaskSince = &since
			st.sessions["mer-w1"] = rec
		},
		"reviewer running": func(st *reviewingStore) {
			st.runs = []domain.ReviewRun{{SessionID: "mer-w1", Status: domain.ReviewRunRunning}}
		},
	}
	for name, start := range busy {
		t.Run(name, func(t *testing.T) {
			m, base, dataDir := cacheManager(t)
			st := &reviewingStore{fakeStore: base}
			m.store = st
			cacheFamily(base, "mer-o1", "mer-w1")
			dir := fillCache(t, dataDir, "mer-o1")
			start(st)

			m.ReclaimBuildCache(context.Background(), "mer-o1")
			m.waitBuildCacheRemovals()
			if !exists(dir) {
				t.Fatal("removed while someone was working")
			}

			cacheFamily(base, "mer-o1", "mer-w1")
			st.runs = nil
			m.SweepBuildCaches(context.Background())
			m.waitBuildCacheRemovals()
			if exists(dir) {
				t.Fatal("kept after everyone finished")
			}
		})
	}
}

type reviewingStore struct {
	*fakeStore
	runs []domain.ReviewRun
}

func (s *reviewingStore) ListReviewRunsBySession(_ context.Context, id domain.SessionID) ([]domain.ReviewRun, error) {
	var runs []domain.ReviewRun
	for _, run := range s.runs {
		if run.SessionID == id {
			runs = append(runs, run)
		}
	}
	return runs, nil
}

func setActivity(st *fakeStore, id domain.SessionID, state domain.ActivityState) {
	rec := st.sessions[id]
	rec.Activity.State = state
	st.sessions[id] = rec
}

func TestSweepBuildCachesRemovesOrphansOnly(t *testing.T) {
	m, st, dataDir := cacheManager(t)
	cacheFamily(st, "mer-o1")
	live, orphan := fillCache(t, dataDir, "mer-o1"), fillCache(t, dataDir, "mer-gone")

	m.SweepBuildCaches(context.Background())
	m.waitBuildCacheRemovals()

	if !exists(live) || exists(orphan) {
		t.Fatalf("live exists=%v, orphan exists=%v", exists(live), exists(orphan))
	}
}

func TestSuccessorKeepsThePredecessorsBuildCache(t *testing.T) {
	m, st, dataDir := cacheManager(t)
	cacheFamily(st, "mer-o1", "mer-w1")
	dir := fillCache(t, dataDir, "mer-o1")
	cacheFamily(st, "mer-o2")
	if err := m.inheritBuildCache("mer-o2", "mer-o1"); err != nil {
		t.Fatal(err)
	}
	worker := st.sessions["mer-w1"]
	worker.OrchestratorSessionID = "mer-o2"
	st.sessions["mer-w1"] = worker

	want := filepath.Join(dir, "go-build")
	for _, id := range []domain.SessionID{"mer-o2", "mer-w1"} {
		if got := m.runtimeEnv(context.Background(), id, "mer", "", nil)["GOCACHE"]; got != want {
			t.Errorf("%s: GOCACHE=%q, want %q", id, got, want)
		}
	}
	m.SweepBuildCaches(context.Background())
	m.waitBuildCacheRemovals()
	if !exists(dir) {
		t.Fatal("the successor's cache was taken for an orphan")
	}
	m.ReclaimBuildCache(context.Background(), "mer-o2")
	m.waitBuildCacheRemovals()
	if exists(dir) {
		t.Fatal("deleting the successor kept the cache")
	}
}

func TestBuildsNormallyAfterTheCacheIsRemoved(t *testing.T) {
	goBinary, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go toolchain")
	}
	m, st, dataDir := cacheManager(t)
	cacheFamily(st, "mer-o1")
	gocache := m.runtimeEnv(context.Background(), "mer-o1", "mer", "", nil)["GOCACHE"]
	module := t.TempDir()
	for name, content := range map[string]string{"go.mod": "module demo\n\ngo 1.22\n", "demo.go": "package demo\n"} {
		if err := os.WriteFile(filepath.Join(module, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	build := func() {
		t.Helper()
		cmd := exec.Command(goBinary, "build", "./...")
		cmd.Dir = module
		cmd.Env = append(os.Environ(), "GOCACHE="+gocache, "GOFLAGS=")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
	}
	build()
	m.ReclaimBuildCache(context.Background(), "mer-o1")
	m.waitBuildCacheRemovals()
	if exists(filepath.Join(dataDir, "caches", "mer-o1")) {
		t.Fatal("cache kept")
	}
	build()
	if !exists(gocache) {
		t.Fatal("cache not created again")
	}
}
