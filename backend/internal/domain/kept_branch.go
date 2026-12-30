package domain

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
