//go:build !windows

package gitworktree

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A remote that stops answering must not hold up the daemon's cleanup pass, and
// nothing git started for the download may outlive it.
func TestFetchMergedHeadGivesUpOnASilentRemote(t *testing.T) {
	ws, git, repo, _ := mergedRepo(t)
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "child")
	silent := filepath.Join(dir, "git")
	script := "#!/bin/sh\nfor a in \"$@\"; do [ \"$a\" = fetch ] && { sleep 30 & echo $! > '" + pidFile + "'; wait; }; done\nexec '" + git + "' \"$@\"\n"
	if err := os.WriteFile(silent, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	ws.binary = silent

	start := time.Now()
	err := ws.FetchMergedHead(context.Background(), repo, 1, strings.Repeat("a", 40))
	if took := time.Since(start); err == nil || took > 20*time.Second {
		t.Fatalf("err = %v after %s", err, took)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(2 * time.Second); syscall.Kill(pid, 0) == nil; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("child %d still running", pid)
		}
	}
}
