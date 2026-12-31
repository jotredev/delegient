package ports

import "context"

// SCMMergedPR is what the provider says about a pull request right now.
type SCMMergedPR struct {
	Merged     bool
	HeadSHA    string
	BaseBranch string
}

// SCMBranchCleaner deletes the branches a merged pull request made redundant.
type SCMBranchCleaner interface {
	MergedPR(ctx context.Context, pr SCMPRRef) (SCMMergedPR, error)
	// DeleteMergedBranch deletes branch only if every commit of it is in
	// mergedHead, no open pull request uses it, and it did not change after
	// that check. It returns why the branch stays, or "" once it is gone. An
	// error means nothing could be told and the call is worth repeating.
	DeleteMergedBranch(ctx context.Context, repo SCMRepo, branch, mergedHead string) (kept string, err error)
}

// MergedBranchWorkspace is the local half of the same cleanup. A branch checked
// out in a folder is ErrWorkspaceBranchCheckedOutElsewhere: it may be free later.
type MergedBranchWorkspace interface {
	FetchMergedHead(ctx context.Context, repo string, number int, sha string) error
	LocalBranches(ctx context.Context, repo string) (map[string]string, error)
	CheckMergedBranch(ctx context.Context, repo, branch, mergedHead string) (kept string, err error)
	DeleteMergedBranch(ctx context.Context, repo, branch, mergedHead string) (kept string, err error)
	UnsavedWork(ctx context.Context, path, mergedHead string) (reason string, err error)
}

// SCMBranch is what the provider says about one branch right now.
type SCMBranch struct {
	Tip                string // "" when the branch does not exist
	Default, Protected bool
	// BasePRs holds the head branch of each open pull request into it, "" for
	// one that comes from a fork or could not be listed.
	BasePRs []string
}

// SCMBranchDiscarder deletes the branches of work the person chose to lose.
type SCMBranchDiscarder interface {
	ParseRepository(remote string) (SCMRepo, bool)
	InspectBranch(ctx context.Context, repo SCMRepo, branch string) (SCMBranch, error)
	// DeleteBranchAt deletes branch only while it is still at tip. It returns
	// why the provider will not delete it, or "" once it is gone.
	DeleteBranchAt(ctx context.Context, repo SCMRepo, branch, tip string) (kept string, err error)
}

// DiscardBranchWorkspace is the local half of the same deletion.
type DiscardBranchWorkspace interface {
	LocalBranches(ctx context.Context, repo string) (map[string]string, error)
	// BranchTips maps the local branches, and origin's as last seen, to their
	// commits.
	BranchTips(ctx context.Context, repo string) (local, origin map[string]string, err error)
	// ContainsCommit reports whether commit is of or one of its ancestors. A
	// commit this clone does not have is contained in nothing.
	ContainsCommit(ctx context.Context, repo, commit, of string) (bool, error)
	// CommitIntegrated reports whether the default branch already has all of
	// commit, counting merged, the last commits of merged pull requests.
	CommitIntegrated(ctx context.Context, repo, commit, defaultBranch string, merged []string) (bool, error)
	// CheckedOutAt is the folder that has branch checked out, "" for none.
	CheckedOutAt(ctx context.Context, repo, branch string) (string, error)
	// DeleteBranchAt deletes the local branch only while it is still at tip.
	DeleteBranchAt(ctx context.Context, repo, branch, tip string) error
	// ForgetOriginBranch drops the record of a branch origin no longer has.
	ForgetOriginBranch(ctx context.Context, repo, branch string) error
	// BranchOrigins reads the branches' reflogs.
	BranchOrigins(ctx context.Context, repo string) (BranchOrigins, error)
}
