package domain

import "context"

// Why deleting an orchestrator left one of its branches.
const (
	KeptDefault     = "default"
	KeptProtected   = "protected"
	KeptInUse       = "in_use"
	KeptOtherPR     = "other_pr"
	KeptNewCommits  = "new_commits"
	KeptCheckedOut  = "checked_out"
	KeptNotCreated  = "not_created"
	KeptUnreachable = "unreachable"
	KeptNoProvider  = "no_provider"
	KeptRefused     = "refused"
	KeptFailed      = "failed"
)

// KeptBranch is a branch, or one side of it, that stayed.
type KeptBranch struct {
	// Repo names the repository of a workspace project, empty otherwise.
	Repo   string
	Branch string
	// Remote says only the provider's copy stayed; this computer's is gone.
	Remote bool
	Reason string
	// Detail is the session, folder or error behind the reason.
	Detail string
}

// UnmergedBranch is a commit that deleting an orchestrator would take out of a
// branch and that the default branch does not have.
type UnmergedBranch struct {
	// Repo names the repository of a workspace project, empty otherwise.
	Repo    string
	Branch  string
	HeadSHA string
	// SessionID is the session the branch belongs to.
	SessionID SessionID
}

// BranchDiscardPlan is the one reading of which branches go. The person is told
// about Unmerged, and Run deletes nothing unmerged beyond those commits.
type BranchDiscardPlan struct {
	Unmerged []UnmergedBranch
	// Run deletes the branches and returns what stayed. It can be repeated.
	Run func(context.Context) []KeptBranch
}
