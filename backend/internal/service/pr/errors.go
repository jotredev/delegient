package pr

import "errors"

// Sentinel errors returned by the PR action service.
var (
	ErrInvalidPR      = errors.New("pr: invalid identity")
	ErrPRNotFound     = errors.New("pr: not found")
	ErrPRNotMergeable = errors.New("pr: not mergeable")
	// ErrPRStacked is a plain merge of a layer with unmerged layers below it.
	ErrPRStacked     = errors.New("pr: unmerged layers below it in its stack")
	ErrPRHeadChanged = errors.New("pr: head changed")
	// ErrPRQueued is a merge of a PR already waiting in its merge queue.
	ErrPRQueued = errors.New("pr: already in the merge queue")
	// ErrPRNotQueued is a dequeue of a PR that isn't in a merge queue.
	ErrPRNotQueued      = errors.New("pr: not in a merge queue")
	ErrPRPreconditions  = errors.New("pr: merge preconditions unmet")
	ErrNothingToResolve = errors.New("pr: nothing to resolve")
	// ErrInvalidAction is an unknown merge method or state action.
	ErrInvalidAction = errors.New("pr: invalid action")
	// ErrInvalidTransition is a state action the PR's current state does not allow.
	ErrInvalidTransition = errors.New("pr: invalid state transition")
	// ErrPRRejected is the provider refusing a well-formed mutation.
	ErrPRRejected = errors.New("pr: provider rejected mutation")
	// ErrInvalidComment is an empty or oversized comment body.
	ErrInvalidComment = errors.New("pr: invalid comment")
	// ErrThreadNotFound is a review thread id that is not part of the PR.
	ErrThreadNotFound = errors.New("pr: review thread not found")
	// ErrUnsupported is a mutation the PR's SCM provider cannot express.
	ErrUnsupported = errors.New("pr: unsupported by provider")
	// ErrInvalidAttachment is an attachment with no name or no content.
	ErrInvalidAttachment = errors.New("pr: invalid attachment")
	// ErrAttachmentTooLarge is an attachment over MaxAttachmentBytes.
	ErrAttachmentTooLarge = errors.New("pr: attachment too large")
	// ErrAttachmentTypeNotAllowed is an attachment whose declared type, file
	// extension, or content is outside the allowlist or disagrees with the others.
	ErrAttachmentTypeNotAllowed = errors.New("pr: attachment type not allowed")
	// ErrAttachmentsForbidden is a comment with files on a PR whose repository
	// the signed-in account cannot write to, where the files would be stored.
	ErrAttachmentsForbidden = errors.New("pr: no write access for attachments")
	// ErrPRDefaultBranchForbidden is an orchestrator asking to merge into the
	// project's default branch, which only a person may do.
	ErrPRDefaultBranchForbidden = errors.New("pr: orchestrators never merge into the default branch")
	// ErrSubPRNotOrchestrator is a sub-PR merge from a session that is not the
	// orchestrator of the PR's project.
	ErrSubPRNotOrchestrator = errors.New("pr: only an orchestrator session may merge a sub-PR")
	// ErrSubPRNotOwner is an orchestrator acting on another live
	// orchestrator's PR.
	ErrSubPRNotOwner = errors.New("pr: this pull request belongs to another orchestrator")
	// ErrSubPRAutoMergeOff is a sub-PR merge in a project that keeps sub-PR
	// integration manual.
	ErrSubPRAutoMergeOff = errors.New("pr: automatic sub-PR merge is off for this project")
	// ErrSubPRNoChecks is a sub-PR on which no check ran: a person must merge it.
	ErrSubPRNoChecks = errors.New("pr: no check ran on this sub-PR; a person must merge it")
	// ErrSubPRNotReady is a sub-PR missing a passed CI or a clean merge, or one
	// whose review is running or asked for changes.
	ErrSubPRNotReady = errors.New("pr: sub-PR needs CI passed, no conflicts and no running or changes-requested review; outside a workflow plan it also needs an approval")
	// ErrSubPRBaseNotIssueBranch is a PR that does not go from a branch into an
	// issue branch.
	ErrSubPRBaseNotIssueBranch = errors.New("pr: target is not an issue branch")
	// ErrSyncConflicts is a default-branch sync that hit conflicts.
	ErrSyncConflicts = errors.New("pr: syncing with the default branch hit conflicts; a sync worker must resolve them")
	// ErrSyncSubPRsPending is a sync asked while open sub-PRs still target the
	// issue branch.
	ErrSyncSubPRsPending = errors.New("pr: open sub-PRs target the issue branch; merge them first")
	// ErrSyncNotFinalPR is a sync of a PR whose target is not the default branch.
	ErrSyncNotFinalPR = errors.New("pr: only a PR whose target is the default branch can be synced")
)
