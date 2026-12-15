package attribution

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitIn(t *testing.T, dir string, args ...string) string {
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

// worktreeOf makes a repository with a linked worktree that has
// extensions.worktreeConfig on.
func worktreeOf(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	main := filepath.Join(root, "main")
	if err := os.MkdirAll(main, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, main, "init", "-q", "-b", "main")
	gitIn(t, main, "commit", "-q", "--allow-empty", "-m", "init")
	gitIn(t, main, "config", "extensions.worktreeConfig", "true")
	wt := filepath.Join(root, "wt")
	gitIn(t, main, "worktree", "add", "-q", "-b", "s-1", wt)
	return wt
}

func worktreeValue(t *testing.T, wt, key string) string {
	t.Helper()
	cmd := exec.Command("git", "-C", wt, "config", "--worktree", "--get", key)
	out, _ := cmd.Output()
	return strings.TrimSpace(string(out))
}

func TestHooksDir(t *testing.T) {
	if got, want := HooksDir("/d"), filepath.Join("/d", "git-hooks"); got != want {
		t.Fatalf("HooksDir = %q, want %q", got, want)
	}
}

func TestConfiguredFor(t *testing.T) {
	ctx := context.Background()
	base := filepath.Join(t.TempDir(), "git-hooks")
	wt := worktreeOf(t)
	if ok, err := ConfiguredFor(ctx, wt, base); err != nil || ok {
		t.Fatalf("fresh worktree: configured=%v err=%v, want false, nil", ok, err)
	}
	gitIn(t, wt, "config", "--worktree", "core.hooksPath", "/other")
	if ok, err := ConfiguredFor(ctx, wt, base); err != nil || ok {
		t.Fatalf("unrelated hooksPath: configured=%v err=%v, want false, nil", ok, err)
	}
	gitIn(t, wt, "config", "--worktree", "core.hooksPath", filepath.Join(base, "abc"))
	if ok, err := ConfiguredFor(ctx, wt, base); err != nil || !ok {
		t.Fatalf("hooks dir hooksPath: configured=%v err=%v, want true, nil", ok, err)
	}
}

func TestConfiguredForReportsGitFailure(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	notARepo := filepath.Join(t.TempDir(), "missing")
	ok, err := ConfiguredFor(context.Background(), notARepo, filepath.Join(t.TempDir(), "git-hooks"))
	if err == nil || ok {
		t.Fatalf("configured=%v err=%v, want false and an error", ok, err)
	}
}

func TestRemoveFromWorktreeUnsetsKeys(t *testing.T) {
	ctx := context.Background()
	base := filepath.Join(t.TempDir(), "git-hooks")
	wt := worktreeOf(t)
	gitIn(t, wt, "config", "--worktree", "core.hooksPath", filepath.Join(base, "abc"))
	gitIn(t, wt, "config", "--worktree", configCoAuthor, "x")
	if err := RemoveFromWorktree(ctx, wt); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"core.hooksPath", configCoAuthor, configOriginalHooksPath} {
		if v := worktreeValue(t, wt, key); v != "" {
			t.Fatalf("%s still set to %q", key, v)
		}
	}
}

func TestRemoveFromWorktreeRestoresSavedHooksPath(t *testing.T) {
	ctx := context.Background()
	base := filepath.Join(t.TempDir(), "git-hooks")
	wt := worktreeOf(t)
	gitIn(t, wt, "config", "--worktree", "core.hooksPath", filepath.Join(base, "abc"))
	gitIn(t, wt, "config", "--worktree", configOriginalHooksPath, "/custom/hooks")
	if err := RemoveFromWorktree(ctx, wt); err != nil {
		t.Fatal(err)
	}
	if got := worktreeValue(t, wt, "core.hooksPath"); got != "/custom/hooks" {
		t.Fatalf("core.hooksPath = %q, want /custom/hooks", got)
	}
	if v := worktreeValue(t, wt, configOriginalHooksPath); v != "" {
		t.Fatalf("saved hooksPath record still set to %q", v)
	}
}

func TestRemoveFromWorktreeWithNothingSetSucceeds(t *testing.T) {
	if err := RemoveFromWorktree(context.Background(), worktreeOf(t)); err != nil {
		t.Fatal(err)
	}
}
