package gitworktree

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

var _ ports.WorkspaceBranchInspector = (*Workspace)(nil)

// BranchWork implements ports.WorkspaceBranchInspector from local refs only, so
// it answers offline. A default branch this clone is behind on can only make a
// branch look unintegrated, never the reverse. merged holds the last commit of
// each pull request already taken into it, which covers squash merges.
func (w *Workspace) BranchWork(ctx context.Context, info ports.WorkspaceInfo, defaultBranch string, merged []string) (ports.BranchWork, error) {
	branch := strings.TrimSpace(info.Branch)
	out := ports.BranchWork{Branch: branch}
	if branch == "" {
		return out, nil
	}
	repo, err := w.repoPathForInfo(info)
	if err != nil {
		return out, err
	}
	if err := w.requireReachableRepo(repo); err != nil {
		return out, err
	}
	head, err := w.refSHA(ctx, repo, "refs/heads/"+branch)
	if err != nil || head == "" {
		return out, err
	}
	out.HeadSHA = head

	out.Unintegrated, err = w.unintegrated(ctx, repo, head, defaultBranch, merged)
	return out, err
}

// unintegrated counts the commits of head missing from the default branch.
func (w *Workspace) unintegrated(ctx context.Context, repo, head, defaultBranch string, merged []string) (int, error) {
	name := strings.TrimPrefix(strings.TrimSpace(defaultBranch), "origin/")
	candidates := []string{"refs/remotes/origin/" + name, "refs/heads/" + name}
	if name == "" {
		candidates = []string{"refs/remotes/origin/HEAD", "refs/heads/main", "refs/heads/master"}
	}
	args := []string{"-C", repo, "rev-list", "--count", head}
	for _, ref := range candidates {
		sha, err := w.refSHA(ctx, repo, ref)
		if err != nil {
			return 0, err
		}
		if sha != "" {
			args = append(args, "^"+sha)
		}
	}
	if len(args) == 5 {
		return 0, fmt.Errorf("gitworktree: default branch of %q not found", repo)
	}
	for _, sha := range merged {
		// rev-list rejects a commit this clone does not have: leave it out.
		if _, err := w.run(ctx, w.binary, "-C", repo, "cat-file", "-e", sha+"^{commit}"); err == nil {
			args = append(args, "^"+sha)
		}
	}
	count, err := w.run(ctx, w.binary, args...)
	if err != nil {
		return 0, fmt.Errorf("gitworktree: count unintegrated commits: %w", err)
	}
	return strconv.Atoi(strings.TrimSpace(string(count)))
}

// refSHA is the commit a full ref name points at, empty when it does not exist.
func (w *Workspace) refSHA(ctx context.Context, repo, ref string) (string, error) {
	out, err := w.run(ctx, w.binary, "-C", repo, "for-each-ref", "--format=%(refname) %(objectname)", ref)
	if err != nil {
		return "", fmt.Errorf("gitworktree: read %s: %w", ref, err)
	}
	// for-each-ref also matches refs below a name, so take the exact one.
	for _, line := range strings.Split(string(out), "\n") {
		if name, sha, ok := strings.Cut(strings.TrimSpace(line), " "); ok && name == ref {
			return sha, nil
		}
	}
	return "", nil
}
