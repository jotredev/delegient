package ports

import "context"

// SCMPRFile is one file of a pull request as the code host reports it, with
// the host's own patch. It is read from the provider, never from a local
// checkout, so it keeps working once the worktree is gone.
type SCMPRFile struct {
	Path         string
	PreviousPath string
	// Status is one of added, modified, deleted or renamed.
	Status    string
	Additions int
	Deletions int
	// Patch holds the unified-diff hunks (from the first "@@" line). Empty
	// when the host did not return one; see PatchOmitted.
	Patch string
	// PatchOmitted is true when the file changed but the host sent no patch,
	// as it does for binary files and for diffs past its size limits.
	PatchOmitted bool
}

// SCMPRFiles is the changed-file set of a pull request.
type SCMPRFiles struct {
	Files []SCMPRFile
	// Truncated means the pull request has more files than were read.
	Truncated bool
}

// SCMPRFilesReader reads the changed files of a pull request from the
// provider. Providers that cannot do so return ErrSCMUnsupported.
type SCMPRFilesReader interface {
	PullRequestFiles(ctx context.Context, ref SCMPRRef) (SCMPRFiles, error)
}
