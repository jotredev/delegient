package sessionmanager

// Each orchestrator and its workers and reviewers compile into their own
// folder, <dataDir>/caches/<key>/, so deleting or archiving it frees that space.
// Beside those folders:
//
//	.keys/<orchestrator>  the key a successor took over from its predecessor
//	.pending/<key>        a removal waiting until nobody of it is working
//	.trash-*              a removed cache still being deleted

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

const (
	buildCachesDir  = "caches"
	cacheKeysDir    = ".keys"
	cachePendingDir = ".pending"
	cacheTrashName  = ".trash-"
)

// buildCacheTools are the tools given a cache per orchestrator, by the variable
// that moves it. Download caches (npm, Go modules) stay shared.
var buildCacheTools = []struct{ env, dir string }{
	{"GOCACHE", "go-build"},
	{"GOLANGCI_LINT_CACHE", "golangci-lint"},
}

// buildCacheStore is optional so focused store fakes need not implement it.
type buildCacheStore interface {
	ListReviewRunsBySession(ctx context.Context, id domain.SessionID) ([]domain.ReviewRun, error)
}

// BuildCacheEnv is the cache variables for session id: none without an
// orchestrator, and none the person or the project already defines.
func (m *Manager) BuildCacheEnv(ctx context.Context, id domain.SessionID, projectEnv map[string]string) map[string]string {
	root := m.buildCacheRoot()
	if root == "" || id == "" || m.store == nil {
		return nil
	}
	rec, ok, err := m.store.GetSession(ctx, id)
	if err != nil {
		m.logger.Warn("build cache: read session", "sessionID", id, "error", err)
	}
	if err != nil || !ok {
		return nil
	}
	key := m.buildCacheKey(orchestratorOf(rec))
	if key == "" {
		return nil
	}
	env := map[string]string{}
	for _, tool := range buildCacheTools {
		if !definesCache(tool.env, projectEnv, root) {
			env[tool.env] = filepath.Join(root, key, tool.dir)
		}
	}
	return env
}

// definesCache reports that the project, the environment or, for Go, the
// person's `go env -w` file already places the cache.
func definesCache(name string, projectEnv map[string]string, root string) bool {
	for configured := range projectEnv {
		if configured == name || envKeysCaseInsensitive && strings.EqualFold(configured, name) {
			return true
		}
	}
	// A value inside our own folder is one Delegient set, inherited by a daemon
	// started from a session.
	if value := os.Getenv(name); value != "" && !strings.HasPrefix(value, root+string(filepath.Separator)) {
		return true
	}
	if name != "GOCACHE" {
		return false
	}
	file := os.Getenv("GOENV")
	if file == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			return false
		}
		file = filepath.Join(config, "go", "env")
	}
	if file == "off" {
		return false
	}
	data, err := os.ReadFile(file) //nolint:gosec // the person's own Go env file
	if err != nil {
		return false
	}
	return slices.ContainsFunc(strings.Split(string(data), "\n"), func(line string) bool {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), name+"=")
		return ok && value != ""
	})
}

// ReclaimBuildCache removes the orchestrator's cache now, or in a later sweep
// if someone of it is still working. It never fails: what cannot be removed is
// tried again. The orchestrator's record must still exist.
func (m *Manager) ReclaimBuildCache(ctx context.Context, orchestrator domain.SessionID) {
	key := m.buildCacheKey(orchestrator)
	if key == "" || !realDir(filepath.Join(m.buildCacheRoot(), key)) && !isSymlink(filepath.Join(m.buildCacheRoot(), key)) {
		return
	}
	if err := writeCacheMarker(filepath.Join(m.buildCacheRoot(), cachePendingDir), key, ""); err != nil {
		m.logger.Warn("build cache: mark for removal", "key", key, "error", err)
	}
	m.SweepBuildCaches(ctx)
}

// SweepBuildCaches removes the caches waiting to be removed, those whose
// orchestrator no longer exists, and what an earlier removal left.
func (m *Manager) SweepBuildCaches(ctx context.Context) {
	root := m.buildCacheRoot()
	if root == "" || !realDir(root) {
		return
	}
	m.buildCacheMu.Lock()
	defer m.buildCacheMu.Unlock()
	entries, err := os.ReadDir(root)
	if err != nil {
		m.logger.Warn("build cache: list", "error", err)
		return
	}
	sessions, err := m.store.ListAllSessions(ctx)
	if err != nil {
		m.logger.Warn("build cache: list sessions", "error", err)
		return
	}
	members := map[string][]domain.SessionRecord{}
	exists := map[string]bool{}
	orchestrators := map[string]bool{}
	for _, rec := range sessions {
		key := m.buildCacheKey(orchestratorOf(rec))
		if key == "" {
			continue
		}
		members[key] = append(members[key], rec)
		if rec.Kind == domain.KindOrchestrator {
			exists[key] = true
			orchestrators[string(rec.ID)] = true
		}
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, cacheTrashName) {
			m.deleteTrash(filepath.Join(root, name))
			continue
		}
		if strings.HasPrefix(name, ".") {
			continue
		}
		pending := filepath.Join(root, cachePendingDir, name)
		if _, err := os.Lstat(pending); err != nil && exists[name] {
			continue
		}
		if m.anyBusy(ctx, members[name]) {
			continue
		}
		if err := m.removeBuildCache(root, name); err != nil {
			m.logger.Warn("build cache: will retry removal", "key", name, "error", err)
			continue
		}
		if err := os.Remove(pending); err != nil && !errors.Is(err, fs.ErrNotExist) {
			m.logger.Warn("build cache: clear removal mark", "key", name, "error", err)
		}
	}
	keys := filepath.Join(root, cacheKeysDir)
	if !realDir(keys) {
		return
	}
	inherited, err := os.ReadDir(keys)
	if err != nil {
		m.logger.Warn("build cache: list inherited keys", "error", err)
		return
	}
	for _, entry := range inherited {
		if !orchestrators[entry.Name()] {
			_ = os.Remove(filepath.Join(keys, entry.Name()))
		}
	}
}

// anyBusy reports that someone of these sessions is working, so may be
// compiling. What cannot be read counts as busy.
func (m *Manager) anyBusy(ctx context.Context, sessions []domain.SessionRecord) bool {
	reviews, _ := m.store.(buildCacheStore)
	now := m.clock()
	return slices.ContainsFunc(sessions, func(rec domain.SessionRecord) bool {
		if !rec.IsTerminated {
			quiet := rec.Activity.State == "" || rec.Activity.State == domain.ActivityIdle || rec.Activity.State == domain.ActivityExited
			if !quiet || rec.ProvisionState == domain.SessionProvisionProvisioning || rec.WaitingOnBackgroundTask(now) {
				return true
			}
		}
		if reviews == nil {
			return false
		}
		runs, err := reviews.ListReviewRunsBySession(ctx, rec.ID)
		if err != nil {
			m.logger.Warn("build cache: list reviews", "sessionID", rec.ID, "error", err)
			return true
		}
		return slices.ContainsFunc(runs, func(run domain.ReviewRun) bool {
			switch run.Status {
			case domain.ReviewRunQueued, domain.ReviewRunLaunching, domain.ReviewRunRunning, domain.ReviewRunCancelling:
				return true
			}
			return false
		})
	})
}

// removeBuildCache takes root/name out of the way, so a build starting now
// begins empty, then deletes it. A symlink is removed, never followed.
func (m *Manager) removeBuildCache(root, name string) error {
	path := filepath.Join(root, name)
	if !realDir(path) {
		err := os.Remove(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	trash := filepath.Join(root, fmt.Sprintf("%s%s-%d", cacheTrashName, name, time.Now().UnixNano()))
	if err := os.Rename(path, trash); err != nil {
		return err
	}
	m.deleteTrash(trash)
	return nil
}

// deleteTrash deletes in the background: a large cache takes a while, and a
// request must not wait for it. A failure is retried by the next sweep.
func (m *Manager) deleteTrash(path string) {
	m.buildCacheRemovals.Add(1)
	go func() {
		defer m.buildCacheRemovals.Done()
		if err := os.RemoveAll(path); err != nil {
			m.logger.Warn("build cache: will retry deleting", "path", path, "error", err)
		}
	}()
}

func (m *Manager) waitBuildCacheRemovals() { m.buildCacheRemovals.Wait() }

// inheritBuildCache keeps an orchestrator's cache with its successor, whose
// workers may still be compiling into it.
func (m *Manager) inheritBuildCache(successor, predecessor domain.SessionID) error {
	key := m.buildCacheKey(predecessor)
	if key == "" || m.buildCacheRoot() == "" || !safeCacheName(string(successor)) {
		return nil
	}
	return writeCacheMarker(filepath.Join(m.buildCacheRoot(), cacheKeysDir), string(successor), key)
}

// buildCacheKey names the cache folder of an orchestrator: its own id, or the
// one it took over. Empty means no cache.
func (m *Manager) buildCacheKey(orchestrator domain.SessionID) string {
	root := m.buildCacheRoot()
	if root == "" || !safeCacheName(string(orchestrator)) {
		return ""
	}
	if realDir(filepath.Join(root, cacheKeysDir)) {
		data, err := os.ReadFile(filepath.Join(root, cacheKeysDir, string(orchestrator))) //nolint:gosec // validated name under our data dir
		if key := strings.TrimSpace(string(data)); err == nil && safeCacheName(key) {
			return key
		}
	}
	return string(orchestrator)
}

// buildCacheRoot is empty when there is no absolute data dir, and also when
// "caches" is a symlink or a file, so nothing outside it is ever removed.
func (m *Manager) buildCacheRoot() string {
	if !filepath.IsAbs(m.dataDir) {
		return ""
	}
	root := filepath.Join(m.dataDir, buildCachesDir)
	if info, err := os.Lstat(root); err == nil && !info.IsDir() {
		return ""
	}
	return root
}

func orchestratorOf(rec domain.SessionRecord) domain.SessionID {
	switch rec.Kind {
	case domain.KindOrchestrator:
		return rec.ID
	case domain.KindWorker:
		return rec.OrchestratorSessionID
	}
	return ""
}

// safeCacheName reports a name that stays inside its folder and is not one of
// the hidden ones.
func safeCacheName(name string) bool {
	return name != "" && filepath.Base(name) == name && !strings.HasPrefix(name, ".")
}

func writeCacheMarker(dir, name, content string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if !realDir(dir) {
		return fmt.Errorf("%s is not a folder", dir)
	}
	return os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600)
}

func realDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

func isSymlink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&fs.ModeSymlink != 0
}
