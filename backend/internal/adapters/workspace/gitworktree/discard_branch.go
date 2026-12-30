package gitworktree

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

var _ ports.DiscardBranchWorkspace = (*Workspace)(nil)

const originPrefix = "refs/remotes/origin/"

// BranchTips implements ports.DiscardBranchWorkspace.
func (w *Workspace) BranchTips(ctx context.Context, repo string) (local, origin map[string]string, err error) {
	out, err := w.run(ctx, w.binary, "-C", repo, "for-each-ref", "--format=%(refname) %(objectname) %(symref)", "refs/heads", "refs/remotes/origin")
	if err != nil {
		return nil, nil, fmt.Errorf("gitworktree: list branch commits: %w", err)
	}
	local, origin = map[string]string{}, map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		// A symbolic ref, such as origin/HEAD, is not a branch.
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		if name, ok := strings.CutPrefix(fields[0], "refs/heads/"); ok {
			local[name] = fields[1]
		} else if name, ok := strings.CutPrefix(fields[0], originPrefix); ok {
			origin[name] = fields[1]
		}
	}
	return local, origin, nil
}

// ContainsCommit implements ports.DiscardBranchWorkspace.
func (w *Workspace) ContainsCommit(ctx context.Context, repo, commit, of string) (bool, error) {
	for _, sha := range []string{commit, of} {
		if ok, err := w.refExists(ctx, repo, sha+"^{commit}"); err != nil || !ok {
			return false, err
		}
	}
	return w.isAncestor(ctx, repo, commit, of)
}

// CommitIntegrated implements ports.DiscardBranchWorkspace.
func (w *Workspace) CommitIntegrated(ctx context.Context, repo, commit, defaultBranch string, merged []string) (bool, error) {
	if slices.Contains(merged, commit) {
		return true, nil
	}
	if ok, err := w.refExists(ctx, repo, commit+"^{commit}"); err != nil || !ok {
		return false, err
	}
	count, err := w.unintegrated(ctx, repo, commit, defaultBranch, merged)
	return err == nil && count == 0, err
}

// CheckedOutAt implements ports.DiscardBranchWorkspace.
func (w *Workspace) CheckedOutAt(ctx context.Context, repo, branch string) (string, error) {
	records, err := w.listRecords(ctx, repo)
	if err != nil {
		return "", err
	}
	record, _ := findWorktreeByBranch(records, branch)
	return record.Path, nil
}

// DeleteBranchAt implements ports.DiscardBranchWorkspace.
func (w *Workspace) DeleteBranchAt(ctx context.Context, repo, branch, tip string) error {
	if err := w.validateBranch(ctx, repo, branch); err != nil {
		return err
	}
	unlock, err := repoTeardownLock(repo)
	if err != nil {
		return err
	}
	defer unlock()
	return w.deleteBranchAt(ctx, repo, branch, tip)
}

// ForgetOriginBranch implements ports.DiscardBranchWorkspace.
func (w *Workspace) ForgetOriginBranch(ctx context.Context, repo, branch string) error {
	if err := w.validateBranch(ctx, repo, branch); err != nil {
		return err
	}
	if _, err := w.run(ctx, w.binary, "-C", repo, "update-ref", "-d", originPrefix+branch); err != nil {
		return fmt.Errorf("gitworktree: forget origin branch %q: %w", branch, err)
	}
	return nil
}
