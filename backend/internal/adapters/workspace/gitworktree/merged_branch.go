package gitworktree

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	aoprocess "github.com/aoagents/agent-orchestrator/backend/internal/process"
)

var _ ports.MergedBranchWorkspace = (*Workspace)(nil)

// FetchMergedHead makes sure repo has the last commit of merged pull request
// number, so branches can be compared with it.
func (w *Workspace) FetchMergedHead(ctx context.Context, repo string, number int, sha string) error {
	commit := sha + "^{commit}"
	if ok, err := w.refExists(ctx, repo, commit); err != nil || ok {
		return err
	}
	// GitHub keeps refs/pull/N/head after the head branch is deleted.
	// The cleanup runs on the daemon's lifetime, so a remote that stops
	// answering needs its own end, for git and for the transport it starts.
	fetchCtx, cancel := context.WithTimeout(ctx, defaultBranchResolutionBudget)
	defer cancel()
	args := []string{"-C", repo, "fetch", "--no-tags", "--no-write-fetch-head", "origin", "refs/pull/" + strconv.Itoa(number) + "/head"}
	cmd := gitCommand(fetchCtx, w.binary, args...)
	aoprocess.ConfigureTreeCancellation(cmd)
	cmd.WaitDelay = time.Second
	if _, err := runPrepared(cmd, w.binary, args); err != nil {
		return fmt.Errorf("gitworktree: fetch head of pull request %d: %w", number, err)
	}
	if ok, err := w.refExists(ctx, repo, commit); err != nil || !ok {
		return fmt.Errorf("gitworktree: commit %s of pull request %d is not available", sha, number)
	}
	return nil
}

// LocalBranches maps every local branch of repo to the name its upstream has on
// the remote ("" without one).
func (w *Workspace) LocalBranches(ctx context.Context, repo string) (map[string]string, error) {
	out, err := w.run(ctx, w.binary, "-C", repo, "for-each-ref", "--format=%(refname:lstrip=2)%09%(upstream:lstrip=3)", "refs/heads")
	if err != nil {
		return nil, fmt.Errorf("gitworktree: list branches: %w", err)
	}
	branches := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if name, upstream, ok := strings.Cut(strings.TrimRight(line, "\r"), "\t"); ok {
			branches[name] = upstream
		}
	}
	return branches, nil
}

// CheckMergedBranch says why the local branch must stay: "" when it is gone, or
// is not checked out and every commit of it is in mergedHead.
func (w *Workspace) CheckMergedBranch(ctx context.Context, repo, branch, mergedHead string) (string, error) {
	_, kept, err := w.mergedBranchTip(ctx, repo, branch, mergedHead)
	return kept, err
}

// DeleteMergedBranch deletes the local branch under the same conditions, and
// only while it still points at the commit that was checked.
func (w *Workspace) DeleteMergedBranch(ctx context.Context, repo, branch, mergedHead string) (string, error) {
	unlock, err := repoTeardownLock(repo)
	if err != nil {
		return "", err
	}
	defer unlock()
	tip, kept, err := w.mergedBranchTip(ctx, repo, branch, mergedHead)
	if err != nil || kept != "" || tip == "" {
		return kept, err
	}
	return "", w.deleteBranchAt(ctx, repo, branch, tip)
}

func (w *Workspace) mergedBranchTip(ctx context.Context, repo, branch, mergedHead string) (tip, kept string, err error) {
	if err := w.validateBranch(ctx, repo, branch); err != nil {
		return "", "", err
	}
	ref := "refs/heads/" + branch
	exists, err := w.refExists(ctx, repo, ref)
	if err != nil || !exists {
		return "", "", err
	}
	records, err := w.listRecords(ctx, repo)
	if err != nil {
		return "", "", err
	}
	if record, checkedOut := findWorktreeByBranch(records, branch); checkedOut {
		return "", "", fmt.Errorf("the local branch is checked out in %s: %w", record.Path, ports.ErrWorkspaceBranchCheckedOutElsewhere)
	}
	if tip, err = w.revParse(ctx, repo, ref); err != nil {
		return "", "", err
	}
	contained, err := w.isAncestor(ctx, repo, tip, mergedHead)
	if err != nil {
		return "", "", err
	}
	if !contained {
		return "", "the local branch has commits that are not in the merged pull request", nil
	}
	return tip, "", nil
}

// deleteBranchAt removes branch only if it still points at tip.
func (w *Workspace) deleteBranchAt(ctx context.Context, repo, branch, tip string) error {
	if _, err := w.run(ctx, w.binary, "-C", repo, "update-ref", "-d", "refs/heads/"+branch, tip); err != nil {
		return fmt.Errorf("gitworktree: delete merged branch %q: %w", branch, err)
	}
	return nil
}

func (w *Workspace) isAncestor(ctx context.Context, repo, commit, of string) (bool, error) {
	_, err := w.run(ctx, w.binary, "-C", repo, "merge-base", "--is-ancestor", commit, of)
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("gitworktree: compare %s with %s: %w", commit, of, err)
}

// UnsavedWork says what removing the worktree at path would lose: uncommitted
// files, or commits on no branch that are not in mergedHead. A missing folder
// has nothing to lose.
func (w *Workspace) UnsavedWork(ctx context.Context, path, mergedHead string) (string, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	dirty, err := w.isDirty(ctx, path)
	if err != nil {
		return "", err
	}
	if dirty {
		return "its folder has unsaved changes", nil
	}
	out, err := w.run(ctx, w.binary, "-C", path, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", fmt.Errorf("gitworktree: read HEAD of %q: %w", path, err)
	}
	if strings.TrimSpace(string(out)) != "HEAD" {
		return "", nil // on a branch, which keeps its commits
	}
	contained, err := w.isAncestor(ctx, path, "HEAD", mergedHead)
	if err != nil {
		return "", err
	}
	if !contained {
		return "its folder has commits that are on no branch", nil
	}
	return "", nil
}
