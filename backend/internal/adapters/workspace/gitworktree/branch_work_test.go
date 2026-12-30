package gitworktree

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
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
			got, err := w.BranchWork(context.Background(), ports.WorkspaceInfo{ProjectID: "p", RepoPath: repo, Branch: tc.branch}, tc.base)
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
	if _, err := w.BranchWork(context.Background(), info, "no-such-default"); err == nil {
		t.Fatal("BranchWork with an unknown default branch succeeded")
	}
	info.RepoPath = filepath.Join(t.TempDir(), "gone")
	if err := os.RemoveAll(info.RepoPath); err != nil {
		t.Fatal(err)
	}
	if _, err := w.BranchWork(context.Background(), info, "main"); err == nil {
		t.Fatal("BranchWork in a missing repository succeeded")
	}
}
