package workflow

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func commit(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", name)
	git(t, dir, "commit", "-m", "add "+name)
}

func pushableRepo(t *testing.T) (repo, remote string) {
	t.Helper()
	remote = t.TempDir()
	git(t, remote, "init", "--bare", "-b", "main")
	repo = t.TempDir()
	git(t, repo, "init", "-b", "main")
	git(t, repo, "config", "core.logAllRefUpdates", "true")
	commit(t, repo, "base.txt")
	git(t, repo, "remote", "add", "origin", remote)
	git(t, repo, "push", "-u", "origin", "main")
	return repo, remote
}

func TestLastPushCountsPushesNotFetches(t *testing.T) {
	repo, remote := pushableRepo(t)
	g := &ExecGit{}
	ctx := context.Background()

	if _, ok := g.LastPush(ctx, repo, "feat/x", ""); ok {
		t.Fatal("a branch that was never pushed has no push time")
	}

	git(t, repo, "checkout", "-b", "feat/x")
	commit(t, repo, "a.txt")
	before := time.Now().Add(-2 * time.Second)
	git(t, repo, "push", "-u", "origin", "feat/x")
	at, ok := g.LastPush(ctx, repo, "feat/x", "tip1")
	if !ok || at.Before(before) || at.After(time.Now().Add(2*time.Second)) {
		t.Fatalf("push time = %v ok=%v, want about now", at, ok)
	}

	// Someone else pushes a second branch; a fetch only stores it.
	other := t.TempDir()
	git(t, other, "clone", remote, ".")
	git(t, other, "checkout", "-b", "feat/y")
	commit(t, other, "y.txt")
	git(t, other, "push", "origin", "feat/y")
	git(t, repo, "fetch", "origin")
	if _, ok := g.LastPush(ctx, repo, "feat/y", ""); ok {
		t.Fatal("a fetched branch was never pushed from this repository")
	}
}

func TestLastPushIsCachedByRemoteTip(t *testing.T) {
	calls := 0
	g := &ExecGit{Run: func(context.Context, string, ...string) (string, error) {
		calls++
		return "refs/remotes/origin/feat/x@{2026-12-09T10:00:00+00:00}\tupdate by push\n", nil
	}}
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		at, ok := g.LastPush(ctx, "/repo", "feat/x", "tipA")
		if !ok || !at.Equal(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)) {
			t.Fatalf("at = %v ok=%v", at, ok)
		}
	}
	if calls != 1 {
		t.Fatalf("git ran %d times for one remote tip, want 1", calls)
	}
	g.LastPush(ctx, "/repo", "feat/x", "tipB")
	if calls != 2 {
		t.Fatalf("a new remote tip must re-read the reflog (%d calls)", calls)
	}
}

func TestIssueSyncBehindAndLastSynced(t *testing.T) {
	repo, _ := pushableRepo(t)
	g := &ExecGit{}
	ctx := context.Background()

	if _, ok := g.IssueSync(ctx, repo, "feat/19", "main"); ok {
		t.Fatal("an unknown issue branch has no sync facts")
	}

	git(t, repo, "checkout", "-b", "feat/19")
	commit(t, repo, "issue.txt")
	git(t, repo, "push", "-u", "origin", "feat/19")

	got, ok := g.IssueSync(ctx, repo, "feat/19", "main")
	if !ok || got.BehindDefault != 0 || got.LastSyncedAt != nil {
		t.Fatalf("fresh branch = %+v ok=%v", got, ok)
	}

	// main moves on by two commits.
	git(t, repo, "checkout", "main")
	commit(t, repo, "m1.txt")
	commit(t, repo, "m2.txt")
	git(t, repo, "push", "origin", "main")
	got, ok = g.IssueSync(ctx, repo, "feat/19", "main")
	if !ok || got.BehindDefault != 2 || got.LastSyncedAt != nil {
		t.Fatalf("behind = %+v ok=%v", got, ok)
	}

	// A worker's sub-PR merged into the issue branch is not a sync.
	git(t, repo, "checkout", "-b", "feat/41", "feat/19")
	commit(t, repo, "w.txt")
	git(t, repo, "checkout", "feat/19")
	git(t, repo, "merge", "--no-ff", "-m", "merge sub-pr", "feat/41")
	git(t, repo, "push", "origin", "feat/19")
	got, _ = g.IssueSync(ctx, repo, "feat/19", "main")
	if got.LastSyncedAt != nil {
		t.Fatalf("a sub-PR merge read as a sync: %+v", got)
	}

	// Merging main in is.
	before := time.Now().Add(-2 * time.Second)
	git(t, repo, "merge", "--no-ff", "-m", "sync main", "main")
	git(t, repo, "push", "origin", "feat/19")
	got, ok = g.IssueSync(ctx, repo, "feat/19", "main")
	if !ok || got.BehindDefault != 0 || got.LastSyncedAt == nil || got.LastSyncedAt.Before(before) {
		t.Fatalf("synced = %+v ok=%v", got, ok)
	}
}
