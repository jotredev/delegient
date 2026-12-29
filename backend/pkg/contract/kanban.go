package contract

import (
	"strings"
	"time"
)

// KanbanColumn is the derived delivery-lifecycle placement of a session. It
// answers where the session sits between first commit and merge, and which
// loop is turning it. It is independent of the display SessionStatus and is
// never persisted.
type KanbanColumn string

// KanbanColumn values shown as board lanes by AO clients.
const (
	// KanbanBuilding is a session with no PR yet, or one a person prompted
	// again after all of its PRs merged or closed.
	KanbanBuilding KanbanColumn = "building"
	// KanbanValidating is a PR inside an AO-driven loop: AO's own review of
	// the current head (scheduled, running, cancelled, failed, or asking for
	// changes), auto review holding the PR until its own pass approves, AO
	// addressing review feedback, or AO fixing CI.
	KanbanValidating KanbanColumn = "validating"
	// KanbanNeedsReview is the human side of the review-feedback loop: the PR
	// is waiting on a person's review on the provider, on an answer to that
	// review's feedback, or on a decision about a failing check that no AO
	// loop is fixing. It is not limited to PRs awaiting a first human review,
	// and it does not mean the work is idle.
	KanbanNeedsReview KanbanColumn = "needs_review"
	// KanbanReady is a PR merged, closed, mergeable, or approved by a person
	// with no merge conflicts or failing CI in the way. A PR stacked on
	// another open PR is never ready: it can only land after its parent.
	KanbanReady KanbanColumn = "ready"
	// KanbanArchive is a terminated session.
	KanbanArchive KanbanColumn = "archive"
)

// KanbanSessionFacts are the session-level durable facts the Kanban reducers
// read: the worker facts DeriveStatus already reads, plus which follow-up loops
// AO drives on the session's behalf. The inject flags decide whether the
// review-feedback loop is turned by AO or by a person; the embedded worker
// facts are what a session with no PR yet, or a worker that stopped mid-loop,
// has to report.
type KanbanSessionFacts struct {
	SessionFacts
	// Interrupted reports that the worker's latest Chat turn settled as
	// interrupted, the same state the timeline shows. That is usually the
	// person pressing Stop, but an account switch can settle a turn the same
	// way. It only speaks while the worker is idle: a new turn supersedes it.
	Interrupted       bool
	HasArtifactOutput bool
	AutoReview        bool
	AutoInjectReview  bool
	AutoInjectCI      bool
	// HumanPromptAt is when a person last prompted the worker. Messages from
	// other sessions (an orchestrator's wrap-up note, a report) and passive
	// changes such as PR polls, CI results, previews and artifact writes never
	// move it. Zero when unknown.
	HumanPromptAt time.Time
	// PendingReport reports that the worker's latest report asks for input or
	// says it is stuck and nothing has answered it yet.
	PendingReport bool
	// BackgroundTask reports an idle worker that still waits on a background
	// task it started.
	BackgroundTask bool
}

// KanbanReviewRunFacts summarize AO's own review passes against one PR's
// current head commit. Passes recorded for an earlier head are excluded before
// this struct is built, so a stale run can never decide the column.
type KanbanReviewRunFacts struct {
	// Present reports that AO recorded at least one pass for the current head.
	Present bool
	// Running reports that a pass for the current head is still in flight.
	Running bool
	// ChangesRequested reports that a pass for the current head asked the
	// worker for changes.
	ChangesRequested bool
	// Outcome reports that a pass for the current head returned a verdict.
	// Present without Outcome is a head AO tried and failed to review, which
	// still owes the PR the pass auto review promised it.
	Outcome bool
	// Failed reports that a pass for the current head ended without producing
	// a verdict.
	Failed bool
	// Cancelled reports that a pass for the current head was cancelled.
	Cancelled bool
	// Approved reports that a pass for the current head approved it.
	Approved bool
	// RetryExhausted reports that auto review will not try a failed pass again
	// on this commit: it reached its retry limit, or an earlier pass on the
	// head was cancelled or returned a verdict.
	RetryExhausted bool
}

// KanbanExternalReviewFacts are the provider review verdicts on one PR that AO
// did not author. AO's own provider reviews are matched by review id and
// excluded, because the aggregate ReviewDecision mixes both sources and cannot
// tell whose turn the review-feedback loop is on.
type KanbanExternalReviewFacts struct {
	Approved         bool
	ChangesRequested bool
	Comments         bool
}

// KanbanPRFacts are the per-PR facts the column reducer reads.
type KanbanPRFacts struct {
	URL string
	// Host and Repo locate the PR. StackParent is a PR number in the same
	// repository, so a session's PRs in different repositories can share a
	// number without being one another's parent.
	Host string
	Repo string
	// Number is the provider's PR number, which StackParent refers to; 0 when
	// unknown.
	Number       int
	Draft        bool
	Merged       bool
	Closed       bool
	CI           CIState
	Review       ReviewDecision
	Mergeability Mergeability
	UpdatedAt    time.Time
	// SettledAt is when the PR merged or closed: the time its current
	// lifecycle state began. Zero while it is open, or when that time is
	// unknown.
	SettledAt      time.Time
	ReviewRun      KanbanReviewRunFacts
	ExternalReview KanbanExternalReviewFacts
	// StackParent is the number of the open PR whose branch this PR targets,
	// or 0 when no open PR owns its base branch. The provider judges a
	// stacked PR's mergeability against that parent branch, so a clean
	// stacked PR still cannot reach the default branch until the parent lands.
	StackParent int
}

// derivePRKanbanColumn places one PR. A PR that would be ready on its own but
// is stacked on an open parent waits in review instead: it is mergeable only
// into the parent's branch, which is not where the work has to land.
func derivePRKanbanColumn(session KanbanSessionFacts, pr KanbanPRFacts) KanbanColumn {
	column := prKanbanColumnOnItsOwn(session, pr)
	if column == KanbanReady && waitsOnStackParent(pr) {
		return KanbanNeedsReview
	}
	return column
}

// placeSessionPR places one of a session's PRs. A child stacked on a parent
// the session also owns is placed on its own: the parent is in the same pool
// and speaks for the stack, and landing it is the session's next step, so the
// child waiting on it must not pull the session back into review.
func placeSessionPR(session KanbanSessionFacts, pr KanbanPRFacts, owned map[kanbanPRKey]bool) KanbanColumn {
	if pr.StackParent > 0 && owned[kanbanPRKeyOf(pr, pr.StackParent)] {
		return prKanbanColumnOnItsOwn(session, pr)
	}
	return derivePRKanbanColumn(session, pr)
}

// kanbanPRKey names a PR by repository and number. Repository names compare
// case-insensitively, like the stack-parent lookup.
type kanbanPRKey struct {
	host, repo string
	number     int
}

func kanbanPRKeyOf(pr KanbanPRFacts, number int) kanbanPRKey {
	return kanbanPRKey{host: pr.Host, repo: strings.ToLower(pr.Repo), number: number}
}

// waitsOnStackParent reports a live PR whose base branch belongs to another
// open PR.
func waitsOnStackParent(pr KanbanPRFacts) bool {
	return pr.StackParent > 0 && !pr.Merged && !pr.Closed
}

func prKanbanColumnOnItsOwn(session KanbanSessionFacts, pr KanbanPRFacts) KanbanColumn {
	switch {
	case pr.Merged || pr.Closed:
		return KanbanReady
	case pr.Draft:
		return KanbanValidating
	case pr.ExternalReview.ChangesRequested:
		return KanbanNeedsReview
	case externallyApproved(pr) && !mergeBlockedByPR(pr):
		return KanbanReady
	case aoOwnsNextStep(session, pr):
		return KanbanValidating
	// Approved, but conflicts or failing CI keep it from merging and no AO
	// loop is fixing that, so the next turn is a person's.
	case externallyApproved(pr):
		return KanbanNeedsReview
	// Validating holds everything about AO's own review: a pass that asked for
	// changes, and, while auto review is on, every head its own pass has not
	// approved yet, whether that pass is scheduled, failed, or was cancelled.
	// A cancelled pass stays here even if another harness approved the head.
	// In review is reserved for a person's review on the provider.
	case pr.ReviewRun.ChangesRequested:
		return KanbanValidating
	case session.AutoReview && (!approvedByAO(pr) || pr.ReviewRun.Cancelled):
		return KanbanValidating
	// Without auto review nothing will run AO's pass again, so a pass that
	// was cancelled or failed without a verdict hands the PR to a person.
	case pr.ReviewRun.Cancelled || (pr.ReviewRun.Failed && !pr.ReviewRun.Outcome):
		return KanbanNeedsReview
	case pr.Mergeability == MergeMergeable:
		return KanbanReady
	// Fallthrough: the PR is in its review cycle and no AO loop is turning it,
	// so the next turn is a person's -- give the review, answer the feedback
	// already on it, or decide what to do about a failing check.
	default:
		return KanbanNeedsReview
	}
}

// approvedByAO reports whether AO's own review pass approved the PR's current
// head. A pass that requested changes, one that has not run yet, and one that
// failed or was cancelled without a verdict are all "not approved."
func approvedByAO(pr KanbanPRFacts) bool {
	return pr.ReviewRun.Outcome && !pr.ReviewRun.ChangesRequested
}

// externallyApproved requires both the provider's aggregate decision (which
// honors dismissed reviews) and a surviving approval AO did not author.
func externallyApproved(pr KanbanPRFacts) bool {
	return pr.Review == ReviewApproved && pr.ExternalReview.Approved
}

// mergeBlockedByPR reports facts on the PR itself that stop it merging and
// that someone has to fix: merge conflicts or failing CI.
func mergeBlockedByPR(pr KanbanPRFacts) bool {
	return pr.Mergeability == MergeConflicting || pr.CI == CIFailing
}

// aoOwnsNextStep reports whether AO itself is turning the PR's review-feedback
// loop: its review pass on the current head is still running, it is addressing
// review feedback, or it is fixing failing CI. When it is not, the same loop
// continues with a person taking the next turn.
func aoOwnsNextStep(session KanbanSessionFacts, pr KanbanPRFacts) bool {
	if pr.ReviewRun.Running {
		return true
	}
	if session.AutoInjectReview && pr.ReviewRun.ChangesRequested {
		return true
	}
	return session.AutoInjectCI && pr.CI == CIFailing
}

func liveKanbanPRs(prs []KanbanPRFacts) []KanbanPRFacts {
	live := make([]KanbanPRFacts, 0, len(prs))
	for _, pr := range prs {
		if !pr.Merged && !pr.Closed {
			live = append(live, pr)
		}
	}
	return live
}

// outranksKanban picks the least ready of two placements: a session is only as
// far along as its furthest-behind live PR, so one mergeable PR must not make
// a session whose other PRs still need review read as ready to merge. Within a
// column, a PR something is wrong with (conflicts, failing CI, changes
// requested) speaks before one that is simply waiting, and a PR waiting on a
// stack parent speaks last. Remaining ties break on the most recently updated
// PR and finally on URL so the board never flickers between equal PRs.
func outranksKanban(candidate KanbanColumn, pr KanbanPRFacts, current KanbanColumn, chosen KanbanPRFacts) bool {
	if kanbanPriority(candidate) != kanbanPriority(current) {
		return kanbanPriority(candidate) < kanbanPriority(current)
	}
	if a, b := prNeedsFixing(pr), prNeedsFixing(chosen); a != b {
		return a
	}
	if a, b := waitsOnStackParent(pr), waitsOnStackParent(chosen); a != b {
		return b
	}
	if !pr.UpdatedAt.Equal(chosen.UpdatedAt) {
		return pr.UpdatedAt.After(chosen.UpdatedAt)
	}
	return pr.URL < chosen.URL
}

// kanbanPriority orders columns from least to most ready. In review comes
// first because the next turn there is a person's, ahead of AO's own loops.
func kanbanPriority(column KanbanColumn) int {
	switch column {
	case KanbanNeedsReview:
		return 0
	case KanbanValidating:
		return 1
	case KanbanReady:
		return 2
	default:
		return 3
	}
}

// prNeedsFixing reports a live PR that something is wrong with, as opposed to
// one that is only waiting on a review, a check, or a parent.
func prNeedsFixing(pr KanbanPRFacts) bool {
	if pr.Merged || pr.Closed {
		return false
	}
	return mergeBlockedByPR(pr) || changesRequestedOn(pr)
}

// DisplayStatus is the one derived status of a session: the short phrase every
// surface prints as-is. The Kanban column is a grouping of it (KanbanColumnFor),
// never an input, so the two cannot disagree.
type DisplayStatus string

// DisplayStatus values shown on AO session cards, grouped by the column
// KanbanColumnFor places them in.
const (
	// Worker.
	DisplayWorking     DisplayStatus = "Working"
	DisplayBlocked     DisplayStatus = "Blocked"
	DisplayNeedsInput  DisplayStatus = "Needs input"
	DisplayExited      DisplayStatus = "Exited"
	DisplayNoSignal    DisplayStatus = "No signal"
	DisplayInterrupted DisplayStatus = "Interrupted"
	DisplayIdle        DisplayStatus = "Idle"
	// DisplayNeedsOrchestrator is an idle worker whose report still waits on
	// the orchestrator. The person does not act, so it is not a needs-you state.
	DisplayNeedsOrchestrator DisplayStatus = "Needs orchestrator"
	// DisplayBackgroundTask is a worker whose turn ended while a background
	// task it started, such as a test run, is still going.
	DisplayBackgroundTask DisplayStatus = "Background task"
	// Validating.
	DisplayFixingCI           DisplayStatus = "Fixing CI failures"
	DisplayAddressingComments DisplayStatus = "Addressing comments"
	DisplayChecking           DisplayStatus = "Checking"
	DisplayReviewing          DisplayStatus = "Reviewing"
	DisplayRetryingReview     DisplayStatus = "Retrying review"
	DisplayDraft              DisplayStatus = "Draft"
	// In review.
	DisplayAwaitingReview   DisplayStatus = "Awaiting review"
	DisplayYourReview       DisplayStatus = "Your review"
	DisplayReviewFailed     DisplayStatus = "Review failed"
	DisplayReviewCancelled  DisplayStatus = "Review cancelled"
	DisplayCIFailing        DisplayStatus = "CI failing"
	DisplayMergeConflicts   DisplayStatus = "Merge conflicts"
	DisplayCommented        DisplayStatus = "Commented"
	DisplayChangesRequested DisplayStatus = "Changes requested"
	// DisplayWaitingOnBasePR is a PR that is clean against its base, but that
	// base is another open PR's branch, so it lands only after that PR.
	DisplayWaitingOnBasePR DisplayStatus = "Waiting on base PR"
	// Ready.
	DisplayMergeable DisplayStatus = "Mergeable"
	DisplayApproved  DisplayStatus = "Approved"
	DisplayMerged    DisplayStatus = "Merged"
	DisplayClosed    DisplayStatus = "Closed without merge"
	// Archive.
	DisplayTerminated DisplayStatus = "Terminated"
)

// ReviewerStatus is the derived state of AO's own reviewer on the PR that
// governs a session. It is the single source for what the reviewer is doing,
// so no surface infers it from the worker's status. Never persisted.
type ReviewerStatus string

// ReviewerStatus values.
const (
	// ReviewerNoPR means the session has no live PR to review and no settled
	// one with a review.
	ReviewerNoPR ReviewerStatus = "no_pr"
	// ReviewerScheduled means a live PR exists and nothing has run on its
	// current head yet.
	ReviewerScheduled ReviewerStatus = "scheduled"
	// ReviewerReviewing means a pass on the current head is in flight.
	ReviewerReviewing ReviewerStatus = "reviewing"
	// ReviewerApproved means the latest pass on the current head approved.
	ReviewerApproved ReviewerStatus = "approved"
	// ReviewerChangesRequested means a pass on the current head asked for
	// changes.
	ReviewerChangesRequested ReviewerStatus = "changes_requested"
	// ReviewerCancelled means a pass on the current head was cancelled.
	ReviewerCancelled ReviewerStatus = "cancelled"
	// ReviewerRetrying means a pass failed and auto review will try again.
	ReviewerRetrying ReviewerStatus = "retrying"
	// ReviewerFailed means a pass failed and no further retry will happen.
	ReviewerFailed ReviewerStatus = "failed"
)

// KanbanPresentation is a session's derived board presentation: the status
// shown for the session, the column that status belongs to, and the reviewer's
// own status on the same governing PR.
type KanbanPresentation struct {
	Column         KanbanColumn
	DisplayStatus  DisplayStatus
	ReviewerStatus ReviewerStatus
}

// KanbanColumnFor is the only place a status becomes a column: the column is
// a grouping of the status, never an input to it.
func KanbanColumnFor(status DisplayStatus) KanbanColumn {
	switch status {
	case DisplayTerminated:
		return KanbanArchive
	case DisplayMerged, DisplayClosed, DisplayMergeable, DisplayApproved:
		return KanbanReady
	case DisplayYourReview, DisplayReviewFailed, DisplayCommented:
		return KanbanNeedsReview
	case DisplayChecking, DisplayAwaitingReview, DisplayReviewing, DisplayChangesRequested,
		DisplayCIFailing, DisplayMergeConflicts, DisplayReviewCancelled,
		DisplayRetryingReview, DisplayWaitingOnBasePR:
		return KanbanValidating
	default:
		return KanbanBuilding
	}
}

// DeriveKanbanPresentation derives, in one pass, the status shown for a
// session, the column that status belongs to, and the reviewer's status.
//
// With several PRs the governing PR is picked by ranking each PR's placement
// (the least ready live PR wins); both statuses are then derived from that same
// PR, so the worker and reviewer lines can never describe different PRs. A
// merged or closed PR cannot speak for a session that still has live work.
// Within a stack the session owns, the parent speaks: a child waiting only on
// it is ranked on its own and, tied, yields to the parent.
func DeriveKanbanPresentation(
	session KanbanSessionFacts,
	prs []KanbanPRFacts,
	now time.Time,
	noSignalGrace time.Duration,
) KanbanPresentation {
	present := func(status DisplayStatus, reviewer ReviewerStatus) KanbanPresentation {
		return KanbanPresentation{Column: KanbanColumnFor(status), DisplayStatus: status, ReviewerStatus: reviewer}
	}
	pool := liveKanbanPRs(prs)
	owned := make(map[kanbanPRKey]bool, len(pool))
	for _, pr := range pool {
		if pr.Number > 0 {
			owned[kanbanPRKeyOf(pr, pr.Number)] = true
		}
	}
	// The governing PR is chosen by the placement rules; the status is derived
	// from it afterwards, so placement only decides which PR speaks.
	var (
		governing    KanbanPRFacts
		hasGoverning bool
	)
	if len(pool) > 0 {
		placement := KanbanColumn("")
		for _, pr := range pool {
			candidate := placeSessionPR(session, pr, owned)
			if !hasGoverning || outranksKanban(candidate, pr, placement, governing) {
				placement, governing, hasGoverning = candidate, pr, true
			}
		}
	}
	reviewer := ReviewerNoPR
	switch {
	case hasGoverning:
		reviewer = deriveReviewerStatus(governing.ReviewRun)
	case len(prs) > 0 && (session.IsTerminated || !resumedAfterPRsSettled(session, prs)):
		// With no live PR the settled one speaks, so its review is not lost
		// when it lands. A settled PR nobody reviewed gets no new pass, so it
		// keeps ReviewerNoPR instead of reading as scheduled.
		if settled := settledGoverningPR(prs); settled.ReviewRun.Present {
			reviewer = deriveReviewerStatus(settled.ReviewRun)
		}
	}

	if session.IsTerminated {
		return present(DisplayTerminated, reviewer)
	}
	if len(prs) == 0 {
		if session.HasArtifactOutput {
			return present(artifactDisplayStatus(session, now, noSignalGrace), reviewer)
		}
		return present(buildingDisplayStatus(session, now, noSignalGrace), reviewer)
	}
	if !hasGoverning {
		// Prompted again after every PR landed: the session is building its
		// next change, so it reads as building rather than done. Its merged
		// and closed PRs stay on the card as history. HasArtifactOutput is
		// deliberately not consulted here: it says the session has ever
		// written an artifact, not that the resumed work did, so honouring it
		// would park every resumed session with older files in Validating.
		if resumedAfterPRsSettled(session, prs) {
			return present(buildingDisplayStatus(session, now, noSignalGrace), reviewer)
		}
		// A terminal PR speaks only once nothing is live.
		governing = settledGoverningPR(prs)
	}
	parentOwned := governing.StackParent > 0 && owned[kanbanPRKeyOf(governing, governing.StackParent)]
	return present(deriveWorkerStatus(session, governing, parentOwned, now, noSignalGrace), reviewer)
}

// settledGoverningPR picks which merged or closed PR speaks when none is live,
// using the same ordering as live PRs.
func settledGoverningPR(prs []KanbanPRFacts) KanbanPRFacts {
	chosen := prs[0]
	for _, pr := range prs[1:] {
		if outranksKanban(KanbanReady, pr, KanbanReady, chosen) {
			chosen = pr
		}
	}
	return chosen
}

// deriveReviewerStatus reads AO's own reviewer from the governing PR's
// current-head review facts.
func deriveReviewerStatus(run KanbanReviewRunFacts) ReviewerStatus {
	switch {
	case run.Running:
		return ReviewerReviewing
	case run.Approved:
		return ReviewerApproved
	case run.ChangesRequested:
		return ReviewerChangesRequested
	case run.Cancelled:
		return ReviewerCancelled
	case run.Failed && !run.RetryExhausted:
		return ReviewerRetrying
	case run.Failed:
		return ReviewerFailed
	default:
		return ReviewerScheduled
	}
}

// resumedAfterPRsSettled reports a session whose PRs are all merged or closed
// and that a person prompted again after the last of them settled. A PR whose
// settle time is unknown keeps the session done: without it, a prompt cannot
// be shown to come after the merge.
func resumedAfterPRsSettled(session KanbanSessionFacts, prs []KanbanPRFacts) bool {
	if session.HumanPromptAt.IsZero() || len(prs) == 0 {
		return false
	}
	for _, pr := range prs {
		if pr.SettledAt.IsZero() || !session.HumanPromptAt.After(pr.SettledAt) {
			return false
		}
	}
	return true
}

// deriveWorkerStatus is the one ordered derivation of a session's status over
// its governing PR's current-head facts; the first matching line wins. What
// happened to the PR (merged, closed) comes first, then a worker that cannot
// continue, then work the worker is doing now, then the PR's own state from
// the most urgent problem down to the quiet states. parentOwned says the PR's
// stack parent belongs to this session, so the parent speaks for the stack.
func deriveWorkerStatus(
	session KanbanSessionFacts,
	pr KanbanPRFacts,
	parentOwned bool,
	now time.Time,
	noSignalGrace time.Duration,
) DisplayStatus {
	switch {
	case pr.Merged:
		return DisplayMerged
	case pr.Closed:
		return DisplayClosed
	}
	if status, ok := workerNeedsAttention(session, now, noSignalGrace); ok {
		return status
	}
	// The review-related statuses are read from the reviewer's own derived
	// status for this PR, so the worker line can never name a review state the
	// reviewer line does not (for example «Review cancelled» beside an
	// approving reviewer).
	reviewer := deriveReviewerStatus(pr.ReviewRun)
	changesRequested := reviewer == ReviewerChangesRequested || pr.ExternalReview.ChangesRequested
	if session.Activity == ActivityActive {
		switch {
		case pr.CI == CIFailing && session.AutoInjectCI:
			return DisplayFixingCI
		case changesRequestedOn(pr):
			return DisplayAddressingComments
		case pr.ExternalReview.Comments && session.AutoInjectReview:
			return DisplayAddressingComments
		default:
			return DisplayWorking
		}
	}
	// An open report outranks every PR state: the worker asked and nothing
	// answered, so the next move is the orchestrator's.
	if session.PendingReport {
		return DisplayNeedsOrchestrator
	}
	// The worker is still busy, so no PR state reads as nobody working.
	if session.BackgroundTask {
		return DisplayBackgroundTask
	}
	ciFinished := pr.CI != CIPending
	noVerdict := !pr.ReviewRun.Outcome && !pr.ExternalReview.Approved && !pr.ExternalReview.ChangesRequested
	switch {
	case pr.Draft:
		return DisplayDraft
	case changesRequested:
		return DisplayChangesRequested
	case pr.CI == CIFailing:
		return DisplayCIFailing
	case pr.Mergeability == MergeConflicting:
		return DisplayMergeConflicts
	case reviewer == ReviewerFailed:
		return DisplayReviewFailed
	case pr.ExternalReview.Comments && !pr.ReviewRun.Outcome:
		return DisplayCommented
	// A person's review is owed only when nothing will run it for them: auto
	// review is off, checks have finished, and no verdict exists on this head.
	case ciFinished && !session.AutoReview && noVerdict && reviewer != ReviewerReviewing:
		return DisplayYourReview
	case reviewer == ReviewerReviewing:
		return DisplayReviewing
	case reviewer == ReviewerCancelled:
		return DisplayReviewCancelled
	case reviewer == ReviewerRetrying:
		return DisplayRetryingReview
	case waitsOnStackParent(pr) && !parentOwned:
		return DisplayWaitingOnBasePR
	case !ciFinished:
		return DisplayChecking
	case externallyApproved(pr) || approvedByAO(pr):
		if pr.Mergeability == MergeMergeable {
			return DisplayMergeable
		}
		return DisplayApproved
	default:
		return DisplayAwaitingReview
	}
}

// workerNeedsAttention reports a worker that cannot carry on by itself: it is
// blocked, asked a question, exited, or never reported. That outranks whatever
// the PR would otherwise say.
func workerNeedsAttention(session KanbanSessionFacts, now time.Time, noSignalGrace time.Duration) (DisplayStatus, bool) {
	switch {
	case session.Activity == ActivityBlocked:
		return DisplayBlocked, true
	case session.Activity == ActivityWaitingInput:
		return DisplayNeedsInput, true
	case session.Activity == ActivityExited:
		return DisplayExited, true
	case silentPastGrace(session.SessionFacts, now, noSignalGrace):
		return DisplayNoSignal, true
	default:
		return "", false
	}
}

// buildingDisplayStatus explains worker progress, because a session with no PR
// has produced no delivery facts to report yet.
func buildingDisplayStatus(session KanbanSessionFacts, now time.Time, noSignalGrace time.Duration) DisplayStatus {
	return noPRDisplayStatus(session, now, noSignalGrace, DisplayIdle)
}

// artifactDisplayStatus is the same reading for a session whose output is
// files rather than a PR: once the worker settles, the files wait on a person.
func artifactDisplayStatus(session KanbanSessionFacts, now time.Time, noSignalGrace time.Duration) DisplayStatus {
	return noPRDisplayStatus(session, now, noSignalGrace, DisplayAwaitingReview)
}

func noPRDisplayStatus(session KanbanSessionFacts, now time.Time, noSignalGrace time.Duration, settled DisplayStatus) DisplayStatus {
	if session.Activity == ActivityActive {
		return DisplayWorking
	}
	if status, ok := workerNeedsAttention(session, now, noSignalGrace); ok {
		return status
	}
	if session.PendingReport {
		return DisplayNeedsOrchestrator
	}
	if session.BackgroundTask {
		return DisplayBackgroundTask
	}
	if interruptedWhileIdle(session) {
		return DisplayInterrupted
	}
	return settled
}

// interruptedWhileIdle reports a worker the person stopped mid-turn. Without
// it, an idle worker with nothing delivered reads as if it had finished and
// was waiting on its own PR or review.
func interruptedWhileIdle(session KanbanSessionFacts) bool {
	return session.Interrupted && session.Activity == ActivityIdle
}

// changesRequestedOn reports whether anyone asked the worker for changes on the
// PR, whether that was AO's own pass or a person.
func changesRequestedOn(pr KanbanPRFacts) bool {
	return pr.ReviewRun.ChangesRequested || pr.ExternalReview.ChangesRequested
}
