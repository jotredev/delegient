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

// BranchOrigins implements ports.DiscardBranchWorkspace.
func (w *Workspace) BranchOrigins(ctx context.Context, repo string) (ports.BranchOrigins, error) {
	origins := ports.BranchOrigins{RenamedFrom: map[string][]string{}, Created: map[string]bool{}, Pushed: map[string]bool{}}
	out, err := w.run(ctx, w.binary, "-C", repo, "log", "-g", "--branches", "--remotes=origin", "--format=%gD%x09%gs")
	if err != nil {
		return origins, fmt.Errorf("gitworktree: read branch logs: %w", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		ref, subject, ok := strings.Cut(strings.TrimRight(line, "\r"), "\t")
		if !ok {
			continue
		}
		// refs/heads/x@{3}, which Git may shorten.
		ref, _, _ = strings.Cut(ref, "@{")
		ref = strings.TrimPrefix(ref, "refs/")
		name, remote := strings.CutPrefix(ref, "remotes/origin/")
		if !remote {
			name, remote = strings.CutPrefix(ref, "origin/")
		}
		if remote {
			if subject == "update by push" {
				origins.Pushed[name] = true
			}
			continue
		}
		name = strings.TrimPrefix(ref, "heads/")
		if strings.HasPrefix(subject, "branch: Created from ") {
			origins.Created[name] = true
			continue
		}
		rest, ok := strings.CutPrefix(subject, "Branch: renamed refs/heads/")
		if !ok {
			continue
		}
		// Only the rename that gave it this name counts.
		if from, to, ok := strings.Cut(rest, " to refs/heads/"); ok && to == name {
			origins.RenamedFrom[name] = append(origins.RenamedFrom[name], from)
		}
	}
	return origins, nil
}
