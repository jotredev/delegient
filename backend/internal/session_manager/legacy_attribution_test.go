package sessionmanager

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func legacyGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Dev", "GIT_AUTHOR_EMAIL=dev@example.com",
		"GIT_COMMITTER_NAME=Dev", "GIT_COMMITTER_EMAIL=dev@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func legacyWorktreeValue(t *testing.T, wt, key string) string {
	t.Helper()
	out, _ := exec.Command("git", "-C", wt, "config", "--worktree", "--get", key).Output()
	return strings.TrimSpace(string(out))
}

type legacyFixture struct {
	m        *Manager
	st       *fakeStore
	dataDir  string
	hooksDir string
	worktree string
}

// newLegacyFixture builds a repository with one linked session worktree whose
// worktree config is set the way the retired attribution setup left it, and a
// manager that knows the session.
func newLegacyFixture(t *testing.T, worktreeConfig map[string]string) legacyFixture {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("worktree config fixtures are exercised on Unix")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	main := filepath.Join(root, "main")
	if err := os.MkdirAll(main, 0o755); err != nil {
		t.Fatal(err)
	}
	legacyGit(t, main, "init", "-q", "-b", "main")
	legacyGit(t, main, "commit", "-q", "--allow-empty", "-m", "init")
	legacyGit(t, main, "config", "extensions.worktreeConfig", "true")
	wt := filepath.Join(root, "wt")
	legacyGit(t, main, "worktree", "add", "-q", "-b", "s-1", wt)

	dataDir := filepath.Join(root, "data")
	hooksDir := filepath.Join(dataDir, "git-hooks")
	if err := os.MkdirAll(filepath.Join(hooksDir, "abc"), 0o755); err != nil {
		t.Fatal(err)
	}
	for k, v := range worktreeConfig {
		v = strings.ReplaceAll(v, "$HOOKS", filepath.Join(hooksDir, "abc"))
		legacyGit(t, wt, "config", "--worktree", k, v)
	}

	st := newFakeStore()
	st.projects["mer"] = domain.ProjectRecord{ID: "mer", Path: main, Config: testRoleAgents()}
	st.sessions["mer-1"] = domain.SessionRecord{ID: "mer-1", ProjectID: "mer", Metadata: domain.SessionMetadata{WorkspacePath: wt}}
	m := New(Deps{Runtime: &fakeRuntime{}, Agents: singleAgent{agent: &recordingAgent{}}, Workspace: &fakeWorkspace{}, Store: st, Messenger: &fakeMessenger{}, Lifecycle: &fakeLCM{store: st}, DataDir: dataDir, LookPath: func(string) (string, error) { return "/bin/true", nil }})
	return legacyFixture{m: m, st: st, dataDir: dataDir, hooksDir: hooksDir, worktree: wt}
}

func TestCleanupLegacyAttributionRestoresWorktree(t *testing.T) {
	f := newLegacyFixture(t, map[string]string{"core.hooksPath": "$HOOKS", "orchestrator.coauthor": "x"})
	if err := f.m.CleanupLegacyAttribution(ctx); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"core.hooksPath", "orchestrator.coauthor"} {
		if v := legacyWorktreeValue(t, f.worktree, key); v != "" {
			t.Fatalf("%s still set to %q", key, v)
		}
	}
	if _, err := os.Stat(f.hooksDir); !os.IsNotExist(err) {
		t.Fatalf("git-hooks dir still exists: %v", err)
	}
}

func TestCleanupLegacyAttributionRestoresSavedHooksPath(t *testing.T) {
	f := newLegacyFixture(t, map[string]string{
		"core.hooksPath":                 "$HOOKS",
		"orchestrator.coauthor":          "x",
		"orchestrator.originalHooksPath": "/custom/hooks",
	})
	if err := f.m.CleanupLegacyAttribution(ctx); err != nil {
		t.Fatal(err)
	}
	if got := legacyWorktreeValue(t, f.worktree, "core.hooksPath"); got != "/custom/hooks" {
		t.Fatalf("core.hooksPath = %q, want /custom/hooks", got)
	}
}

func TestCleanupLegacyAttributionLeavesUnconfiguredWorktree(t *testing.T) {
	f := newLegacyFixture(t, map[string]string{"core.hooksPath": "/other"})
	if err := f.m.CleanupLegacyAttribution(ctx); err != nil {
		t.Fatal(err)
	}
	if got := legacyWorktreeValue(t, f.worktree, "core.hooksPath"); got != "/other" {
		t.Fatalf("core.hooksPath = %q, want /other", got)
	}
}

func TestCleanupLegacyAttributionKeepsHooksDirOnFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	f := newLegacyFixture(t, map[string]string{"core.hooksPath": "$HOOKS", "orchestrator.coauthor": "x"})
	// git writes config through a lock file and a rename, so the worktree's
	// admin directory (where config.worktree lives) is what must be read-only.
	admin := legacyGit(t, f.worktree, "rev-parse", "--path-format=absolute", "--git-dir")
	if err := os.Chmod(admin, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(admin, 0o755) })
	if err := f.m.CleanupLegacyAttribution(ctx); err == nil {
		t.Fatal("expected an error when the worktree config cannot be written")
	}
	if _, err := os.Stat(f.hooksDir); err != nil {
		t.Fatalf("git-hooks dir must survive a failed cleanup: %v", err)
	}
}

func TestCleanupLegacyAttributionNoHooksDirRunsNoGit(t *testing.T) {
	st := newFakeStore()
	st.listAllErr = errors.New("ListAllSessions must not be called without a git-hooks dir")
	m := New(Deps{Runtime: &fakeRuntime{}, Agents: singleAgent{agent: &recordingAgent{}}, Workspace: &fakeWorkspace{}, Store: st, Messenger: &fakeMessenger{}, Lifecycle: &fakeLCM{store: st}, DataDir: t.TempDir(), LookPath: func(string) (string, error) { return "/bin/true", nil }})
	if err := m.CleanupLegacyAttribution(ctx); err != nil {
		t.Fatalf("no git-hooks dir must return nil without listing sessions: %v", err)
	}
}

func TestCleanupLegacyAttributionKeepsHooksDirWhenProjectCannotLoad(t *testing.T) {
	f := newLegacyFixture(t, map[string]string{"core.hooksPath": "$HOOKS", "orchestrator.coauthor": "x"})
	f.st.getProjectErr = errors.New("project lookup failed")
	if err := f.m.CleanupLegacyAttribution(ctx); err == nil {
		t.Fatal("expected an error when a session's project cannot be loaded")
	}
	if v := legacyWorktreeValue(t, f.worktree, "core.hooksPath"); v != "" {
		t.Fatalf("root worktree must still be reset, core.hooksPath = %q", v)
	}
	if _, err := os.Stat(f.hooksDir); err != nil {
		t.Fatalf("git-hooks dir must survive: %v", err)
	}
}

func TestCleanupLegacyAttributionKeepsHooksDirWhenReposCannotBeListed(t *testing.T) {
	f := newLegacyFixture(t, map[string]string{"core.hooksPath": "$HOOKS"})
	proj := f.st.projects["mer"]
	proj.Kind = domain.ProjectKindWorkspace
	f.st.projects["mer"] = proj
	f.st.workspaceRepoErr = errors.New("list repos failed")
	if err := f.m.CleanupLegacyAttribution(ctx); err == nil {
		t.Fatal("expected an error when workspace repos cannot be listed")
	}
	if _, err := os.Stat(f.hooksDir); err != nil {
		t.Fatalf("git-hooks dir must survive: %v", err)
	}
}
