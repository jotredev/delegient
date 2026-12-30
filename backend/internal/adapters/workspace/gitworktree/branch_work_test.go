package gitworktree

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestBranchWorkCountsCommitsMissingFromTheDefaultBranch(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	commit := func(message string) {
		runGit(t, git, repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", message)
	}
	runGit(t, git, repo, "init", "-q", "-b", "main")
	commit("start")
	runGit(t, git, repo, "branch", "merged")
	runGit(t, git, repo, "switch", "-q", "-c", "feature")
	commit("one")
	commit("two")
	runGit(t, git, repo, "switch", "-q", "main")
	w := &Workspace{binary: git, run: runCommand}

	for name, tc := range map[string]struct {
		branch, base string
		want         int
		missing      bool
	}{
		"unmerged":                 {branch: "feature", base: "main", want: 2},
		"nothing of its own":       {branch: "merged", base: "main"},
		"remote style base name":   {branch: "feature", base: "origin/main", want: 2},
		"unnamed default":          {branch: "feature", want: 2},
		"branch already gone":      {branch: "nope", base: "main", missing: true},
		"session without a branch": {base: "main", missing: true},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := w.BranchWork(context.Background(), ports.WorkspaceInfo{ProjectID: "p", RepoPath: repo, Branch: tc.branch}, tc.base, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.Unintegrated != tc.want || (got.HeadSHA == "") != tc.missing {
				t.Fatalf("BranchWork = %+v, want %d unintegrated, missing %v", got, tc.want, tc.missing)
			}
		})
	}

	// What cannot be checked is an error, never "nothing pending".
	info := ports.WorkspaceInfo{ProjectID: "p", RepoPath: repo, Branch: "feature"}
	if _, err := w.BranchWork(context.Background(), info, "no-such-default", nil); err == nil {
		t.Fatal("BranchWork with an unknown default branch succeeded")
	}
	info.RepoPath = filepath.Join(t.TempDir(), "gone")
	if err := os.RemoveAll(info.RepoPath); err != nil {
		t.Fatal(err)
	}
	if _, err := w.BranchWork(context.Background(), info, "main", nil); err == nil {
		t.Fatal("BranchWork in a missing repository succeeded")
	}
}

// A squash merge leaves none of a branch's commits in the default branch: what
// the merged pull request's last commit holds is integrated all the same.
func TestBranchWorkCountsSquashMergedCommitsAsIntegrated(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	identity := []string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}
	run := func(args ...string) { runGit(t, git, repo, append(identity, args...)...) }
	commit := func(message string) { run("commit", "-q", "--allow-empty", "-m", message) }
	run("init", "-q", "-b", "main")
	commit("start")
	run("switch", "-q", "-c", "issue")
	commit("issue work")
	run("switch", "-q", "-c", "worker")
	commit("worker work")
	run("switch", "-q", "issue")
	run("merge", "-q", "--no-ff", "-m", "integrate worker", "worker")
	out, err := exec.Command(git, "-C", repo, "rev-parse", "issue").Output()
	if err != nil {
		t.Fatal(err)
	}
	prHead := strings.TrimSpace(string(out))
	run("switch", "-q", "main")
	commit("issue work (squashed)")
	w := &Workspace{binary: git, run: runCommand}
	check := func(branch string, merged []string, want int) {
		t.Helper()
		got, err := w.BranchWork(context.Background(), ports.WorkspaceInfo{ProjectID: "p", RepoPath: repo, Branch: branch}, "main", merged)
		if err != nil {
			t.Fatal(err)
		}
		if got.Unintegrated != want {
			t.Fatalf("%s with merged %v = %d unintegrated, want %d", branch, merged, got.Unintegrated, want)
		}
	}
	check("issue", nil, 3)
	check("issue", []string{prHead}, 0)
	check("worker", []string{prHead}, 0)
	// A pull request commit this clone never fetched proves nothing.
	check("worker", []string{strings.Repeat("1", 40)}, 2)

	run("switch", "-q", "issue")
	commit("pushed after the merge")
	check("issue", []string{prHead}, 1)
}
