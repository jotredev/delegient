package domain

import "time"

// WorkFlow is what Delegient already did for one pull request of its own work,
// so a restart or a repeated observation never does it twice. The correction
// round is derived from the review runs (LoopFor), not stored here.
type WorkFlow struct {
	PRURL     string
	ProjectID ProjectID
	SessionID SessionID
	// SentFeedback maps each comment and review a person left to the correction
	// that carried it, so it is not sent again after that correction merges.
	SentFeedback map[string]int
	FixHeadSHA   string
	// FixNumber counts the correction workers launched for the issue, and
	// FixIssue is the sub-issue of the last one.
	FixNumber      int
	FixIssue       int
	FixRequestedAt time.Time
	// CIFixes counts correction workers launched with no review round spent:
	// CI failures and conflicts.
	CIFixes int
	// ReadyNotified is set once the person was told the work is ready.
	ReadyNotified bool
	// StopKey names the last reason the person was told Delegient stopped.
	StopKey         string
	MergeAttemptSHA string
	UpdatedAt       time.Time
}

// FlowNotifiesReady reports that Delegient, not the PR observation, announces
// when a session's work is ready to integrate: the final PR of an issue, work
// with automatic review, or work Delegient integrates itself.
func FlowNotifiesReady(session SessionRecord, config ProjectConfig) bool {
	return session.Kind == KindOrchestrator || session.AutoReviewEnabled || config.AutoMerge
}
