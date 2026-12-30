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
