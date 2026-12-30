package gitworktree

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// mergedRepo returns a clone whose branch "work" has one commit, with that
// commit as the merged head.
func mergedRepo(t *testing.T) (ws *Workspace, git, repo, head string) {
	t.Helper()
	git = requireGit(t)
	tmp := t.TempDir()
	repo = setupOriginClone(t, git, tmp)
	ws, err := New(Options{Binary: git, ManagedRoot: filepath.Join(tmp, "managed"), RepoResolver: StaticRepoResolver{"proj": repo}})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	runGit(t, git, repo, "switch", "-c", "work")
	runGit(t, git, repo, "commit", "--allow-empty", "-m", "work")
	head = gitOutput(t, git, repo, "rev-parse", "HEAD")
	runGit(t, git, repo, "switch", "main")
	return ws, git, repo, head
}

func branchThere(t *testing.T, git, repo, branch string) bool {
	t.Helper()
	return gitOutput(t, git, repo, "branch", "--list", branch) != ""
}

func TestDeleteMergedBranchDeletesAContainedBranch(t *testing.T) {
	ws, git, repo, head := mergedRepo(t)
	kept, err := ws.DeleteMergedBranch(context.Background(), repo, "work", head)
	if err != nil || kept != "" {
		t.Fatalf("kept = %q, err = %v", kept, err)
	}
	if branchThere(t, git, repo, "work") {
		t.Fatal("branch still there")
	}
	// Already gone counts as deleted.
	if kept, err := ws.DeleteMergedBranch(context.Background(), repo, "work", head); err != nil || kept != "" {
		t.Fatalf("again: kept = %q, err = %v", kept, err)
	}
}

func TestDeleteMergedBranchKeepsABranchWithACommitOutsideTheMergedHead(t *testing.T) {
	ws, git, repo, head := mergedRepo(t)
	runGit(t, git, repo, "switch", "work")
	runGit(t, git, repo, "commit", "--allow-empty", "-m", "never merged")
	runGit(t, git, repo, "switch", "main")

	kept, err := ws.DeleteMergedBranch(context.Background(), repo, "work", head)
	if err != nil || !strings.Contains(kept, "commits") {
		t.Fatalf("kept = %q, err = %v", kept, err)
	}
	if !branchThere(t, git, repo, "work") {
		t.Fatal("branch deleted")
	}
}

func TestDeleteMergedBranchKeepsACheckedOutBranch(t *testing.T) {
	ws, git, repo, head := mergedRepo(t)
	runGit(t, git, repo, "switch", "work")

	// An error, not a reason to keep it for good: the folder may let it go.
	kept, err := ws.DeleteMergedBranch(context.Background(), repo, "work", head)
	if !errors.Is(err, ports.ErrWorkspaceBranchCheckedOutElsewhere) {
		t.Fatalf("kept = %q, err = %v", kept, err)
	}
	if !branchThere(t, git, repo, "work") {
		t.Fatal("branch deleted")
	}
}

// The delete names the commit that was checked, so a branch that moved in
// between survives.
func TestDeleteBranchAtRefusesABranchThatMovedAfterTheCheck(t *testing.T) {
	ws, git, repo, head := mergedRepo(t)
	runGit(t, git, repo, "switch", "work")
	runGit(t, git, repo, "commit", "--allow-empty", "-m", "late")
	runGit(t, git, repo, "switch", "main")

	if err := ws.deleteBranchAt(context.Background(), repo, "work", head); err == nil {
		t.Fatal("deleted a branch that had moved")
	}
	if !branchThere(t, git, repo, "work") {
		t.Fatal("branch deleted")
	}
}

func TestFetchMergedHeadFetchesTheCommitFromThePullRef(t *testing.T) {
	ws, git, repo, _ := mergedRepo(t)
	origin := gitOutput(t, git, repo, "remote", "get-url", "origin")
	other := filepath.Join(t.TempDir(), "other")
	run(t, git, "clone", origin, other)
	runGit(t, git, other, "-c", "user.email=a@b.c", "-c", "user.name=a", "commit", "--allow-empty", "-m", "pushed elsewhere")
	sha := gitOutput(t, git, other, "rev-parse", "HEAD")
	runGit(t, git, other, "push", "origin", "HEAD:refs/pull/7/head")

	if err := ws.FetchMergedHead(context.Background(), repo, 7, sha); err != nil {
		t.Fatal(err)
	}
	runGit(t, git, repo, "cat-file", "-e", sha+"^{commit}")
}

func TestLocalBranchesReportsUpstreams(t *testing.T) {
	ws, git, repo, _ := mergedRepo(t)
	runGit(t, git, repo, "branch", "--track", "copy", "origin/main")

	got, err := ws.LocalBranches(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if got["copy"] != "main" || got["work"] != "" {
		t.Fatalf("branches = %v", got)
	}
}

func TestUnsavedWork(t *testing.T) {
	ws, git, repo, head := mergedRepo(t)
	ctx := context.Background()
	check := func(name string, want bool) {
		t.Helper()
		reason, err := ws.UnsavedWork(ctx, repo, head)
		if err != nil || (reason != "") != want {
			t.Fatalf("%s: reason = %q, err = %v", name, reason, err)
		}
	}
	check("clean", false)
	if err := os.WriteFile(filepath.Join(repo, "new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	check("untracked file", true)
	if err := os.Remove(filepath.Join(repo, "new.txt")); err != nil {
		t.Fatal(err)
	}
	runGit(t, git, repo, "switch", "--detach")
	runGit(t, git, repo, "commit", "--allow-empty", "-m", "on no branch")
	check("detached commit", true)
	if reason, err := ws.UnsavedWork(ctx, filepath.Join(repo, "missing"), head); err != nil || reason != "" {
		t.Fatalf("missing folder: reason = %q, err = %v", reason, err)
	}
}

// Spawn tells a branch it made from one that was already there.
func TestCreateReportsWhetherItCreatedTheBranch(t *testing.T) {
	ws, git, repo, _ := mergedRepo(t)
	for branch, want := range map[string]bool{"made-here": true, "work": false} {
		info, err := ws.Create(context.Background(), ports.WorkspaceConfig{ProjectID: "p", SessionID: domain.SessionID("p-" + branch), Branch: branch, RepoPath: repo, BaseBranch: "main"})
		if err != nil || info.CreatedBranch != want {
			t.Errorf("%s: created = %v, err = %v (git %s)", branch, info.CreatedBranch, err, git)
		}
	}
}

// Another process can make the requested branch while the folder is prepared.
func TestCreateDoesNotClaimABranchMadeByAnotherProcess(t *testing.T) {
	ws, git, repo, _ := mergedRepo(t)
	run, lists := ws.run, 0
	ws.run = func(ctx context.Context, binary string, args ...string) ([]byte, error) {
		// The second listing is the last look before the branch is read.
		if slices.Contains(args, "list") && slices.Contains(args, "--porcelain") {
			if lists++; lists == 2 {
				runGit(t, git, repo, "branch", "raced", "work")
			}
		}
		return run(ctx, binary, args...)
	}
	info, err := ws.Create(context.Background(), ports.WorkspaceConfig{ProjectID: "p", SessionID: "p-raced", Branch: "raced", RepoPath: repo, BaseBranch: "main"})
	if err != nil || info.CreatedBranch || lists < 2 {
		t.Fatalf("created = %v, lists = %d, err = %v", info.CreatedBranch, lists, err)
	}
}

// The person may be between their own fetch and a merge of FETCH_HEAD.
func TestFetchMergedHeadLeavesFetchHeadAlone(t *testing.T) {
	ws, git, origin, head := mergedRepo(t)
	runGit(t, git, origin, "update-ref", "refs/pull/1/head", head)
	runGit(t, git, origin, "branch", "-D", "work")
	clone := filepath.Join(t.TempDir(), "clone")
	runGit(t, git, origin, "clone", "--no-local", "--single-branch", "--branch", "main", origin, clone)
	runGit(t, git, clone, "fetch", "origin", "main")
	before := gitOutput(t, git, clone, "rev-parse", "FETCH_HEAD")

	if err := ws.FetchMergedHead(context.Background(), clone, 1, head); err != nil {
		t.Fatal(err)
	}
	if after := gitOutput(t, git, clone, "rev-parse", "FETCH_HEAD"); after != before {
		t.Errorf("FETCH_HEAD = %s, want %s", after, before)
	}
}
