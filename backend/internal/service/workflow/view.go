package workflow

import (
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// The view types mirror the frozen public contract of the workflow plan API.
// They carry enums and numbers only, never user-facing prose.

// PlanView is the full plan read model.
type PlanView struct {
	ID                    string       `json:"id"`
	ProjectID             string       `json:"projectId"`
	OrchestratorSessionID string       `json:"orchestratorSessionId"`
	Status                string       `json:"status" enum:"planning,running,syncing,ready,integrated,abandoned"`
	Issue                 IssueView    `json:"issue"`
	DefaultBranch         string       `json:"defaultBranch"`
	FinalPR               *FinalPRView `json:"finalPr"`
	// FinalReview is the reviewer lane of the final PR, the one review of the
	// issue. Status no_pr means none was requested for its current commit.
	FinalReview     *ReviewerView `json:"finalReview"`
	EstimateSeconds *int64        `json:"estimateSeconds"`
	StartedAt       *time.Time    `json:"startedAt"`
	FinishedAt      *time.Time    `json:"finishedAt"`
	ServerNow       time.Time     `json:"serverNow"`
	UpdatedAt       time.Time     `json:"updatedAt"`
	Nodes           []NodeView    `json:"nodes"`
	// OrchestratorWaiting is true while the orchestrator session has an open
	// question or permission request for the person.
	OrchestratorWaiting bool       `json:"orchestratorWaiting"`
	Totals              TotalsView `json:"totals"`
	// AutoReview and AutoMerge are the project's workflow settings: whether the
	// review starts on its own and whether Delegient integrates the final PR.
	AutoReview bool `json:"autoReview"`
	AutoMerge  bool `json:"autoMerge"`
}

// IssueView names the parent issue.
type IssueView struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	Branch string `json:"branch"`
	// Sync is how the issue branch stands against the default branch. Absent
	// when git could not read it.
	Sync *IssueSyncView `json:"sync,omitempty"`
}

// IssueSyncView is the issue branch against the default branch.
type IssueSyncView struct {
	// BehindDefault is how many default-branch commits the issue branch lacks.
	BehindDefault int `json:"behindDefault"`
	// LastSyncedAt is when the default branch was last merged into the issue
	// branch; null when it never was.
	LastSyncedAt *time.Time `json:"lastSyncedAt"`
}

// CheckView is one CI check of a PR.
type CheckView struct {
	Name       string `json:"name"`
	Status     string `json:"status" enum:"unknown,queued,in_progress,passed,failed,skipped,cancelled"`
	Conclusion string `json:"conclusion"`
	URL        string `json:"url"`
	Commit     string `json:"commit"`
}

// ChangesView is a PR's accumulated change size.
type ChangesView struct {
	Files     int `json:"files"`
	Additions int `json:"additions"`
	Deletions int `json:"deletions"`
}

// NodeGitView is a worker's branch and push facts, as the daemon observed them.
type NodeGitView struct {
	Branch string `json:"branch"`
	// RemoteBranch is the remote-tracking branch; empty means never pushed.
	RemoteBranch string `json:"remoteBranch"`
	// Commits is how many commits the branch has on top of Base.
	Commits int `json:"commits"`
	// UnpushedCommits is how many branch commits are not on RemoteBranch.
	UnpushedCommits int `json:"unpushedCommits"`
	// LastPushedAt is when a push last moved the remote branch; null when none
	// is known.
	LastPushedAt *time.Time `json:"lastPushedAt"`
	// Base is the branch Commits and BehindBase count against; empty when the
	// base is known only as a commit.
	Base       string `json:"base"`
	BehindBase int    `json:"behindBase"`
}

// FinalPRView is the PR from the issue branch into the default branch.
type FinalPRView struct {
	URL            string `json:"url"`
	Number         int    `json:"number"`
	State          string `json:"state" enum:",draft,open,merged,closed"`
	CI             string `json:"ci" enum:"unknown,pending,passing,failing"`
	Mergeability   string `json:"mergeability"`
	ReviewDecision string `json:"reviewDecision"`
	// OpenedAt is when the PR was opened on the provider. Absent when unknown.
	OpenedAt *time.Time `json:"openedAt,omitempty"`
	// Checks lists the PR's CI checks as last observed. Absent when none.
	Checks []CheckView `json:"checks,omitempty"`
	// ChecksObservedAt is when the CI of the current commit was last seen to
	// change, which tells "no check yet" from "nothing checks it". Absent when
	// unknown.
	ChecksObservedAt *time.Time `json:"checksObservedAt,omitempty"`
	// Changes is the PR's accumulated change size, absent until observed.
	Changes *ChangesView `json:"changes,omitempty"`
}

// SubIssueView names a node's sub-issue.
type SubIssueView struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	Title  string `json:"title"`
}

// DependencyView is a dependency chip: the dependency's state and whether it is
// integrated.
type DependencyView struct {
	NodeID     string `json:"nodeId"`
	State      string `json:"state" enum:"waiting_deps,queued,working,waiting_ci,in_review,fixing,waiting_human,ready_to_integrate,integrated,done,failed,terminated"`
	Integrated bool   `json:"integrated"`
}

// IntegrableView lists the conditions a sub-PR must meet to be integrated.
type IntegrableView struct {
	CI          bool `json:"ci"`
	Approved    bool `json:"approved"`
	NoConflicts bool `json:"noConflicts"`
	ChecksRan   bool `json:"checksRan"`
}

// NodePRView is a node's sub-PR.
type NodePRView struct {
	URL            string         `json:"url"`
	Number         int            `json:"number"`
	State          string         `json:"state" enum:"draft,open,merged,closed"`
	CI             string         `json:"ci" enum:"unknown,pending,passing,failing"`
	Mergeability   string         `json:"mergeability"`
	ReviewDecision string         `json:"reviewDecision"`
	TargetBranch   string         `json:"targetBranch"`
	Integrable     IntegrableView `json:"integrable"`
}

// RuleCheckView is one reviewer rule check of a round.
type RuleCheckView struct {
	ID         string `json:"id"`
	Kind       string `json:"kind" enum:"project,builtin"`
	Source     string `json:"source"`
	SourceLine int    `json:"sourceLine"`
	Text       string `json:"text"`
	Status     string `json:"status" enum:"pending,passed,failed"`
}

// RoundView is one reviewer round.
type RoundView struct {
	RunID      string          `json:"runId"`
	Round      int             `json:"round"`
	Commit     string          `json:"commit"`
	Status     string          `json:"status"`
	Verdict    string          `json:"verdict" enum:",approved,changes_requested"`
	Body       string          `json:"body"`
	CreatedAt  time.Time       `json:"createdAt"`
	RuleChecks []RuleCheckView `json:"ruleChecks"`
	// ReviewerHarness is the agent that ran this pass; ReviewerModel its model,
	// empty when the harness default was used.
	ReviewerHarness string `json:"reviewerHarness,omitempty"`
	ReviewerModel   string `json:"reviewerModel,omitempty"`
	// TriggerSource says who requested the pass.
	TriggerSource string `json:"triggerSource,omitempty" enum:",manual,agent,auto"`
	// GithubReviewID is the GitHub review this pass posted, when it did.
	GithubReviewID string `json:"githubReviewId,omitempty"`
	// ThreadIDs are the review threads (SessionPRThread.id) whose comments
	// belong to this pass's GitHub review.
	ThreadIDs []string `json:"threadIds,omitempty"`
	// DeniedCommandCount is how many tool calls the reviewer was denied during
	// the pass; DeniedCommands their distinct labels.
	DeniedCommandCount int      `json:"deniedCommandCount,omitempty"`
	DeniedCommands     []string `json:"deniedCommands,omitempty"`
}

// ReviewerFailureView is the newest failed reviewer pass of a node.
type ReviewerFailureView struct {
	// Reason is the run's failure reason; empty when none was recorded.
	Reason string `json:"reason" enum:",preflight_failed,launch_failed,never_started,exited_during_launch,turn_ended_without_submit,process_exited,timed_out,daemon_restarted,cancel_unconfirmed"`
	// At is when the pass ended, or when it was created if it never recorded an end.
	At time.Time `json:"at"`
	// DeniedCommandCount is how many tool calls the reviewer was denied during
	// the pass; DeniedCommands their distinct labels.
	DeniedCommandCount int      `json:"deniedCommandCount,omitempty"`
	DeniedCommands     []string `json:"deniedCommands,omitempty"`
}

// ReviewerView is a node's reviewer lane.
type ReviewerView struct {
	ReviewID string `json:"reviewId"`
	Agent    string `json:"agent"`
	State    string `json:"state" enum:"waiting_pr,reviewing,approved,changes_requested"`
	// Status is the session's derived reviewer status, the one value every
	// surface shows. State above only drives time segments.
	Status              string      `json:"status" enum:"no_pr,scheduled,reviewing,approved,changes_requested,cancelled,retrying,failed"`
	Rounds              []RoundView `json:"rounds"`
	RuleChecksAvailable bool        `json:"ruleChecksAvailable"`
	// Usage is the reviewer's token use. Reviewer sessions are not recorded in
	// the usage tables, so it is always reported unavailable (never zeros read
	// as real).
	Usage *UsageView `json:"usage,omitempty"`
	// PlannedAgent is the reviewer agent the project will use, shown before the
	// first review exists (Agent is empty until then). Absent once a reviewer
	// ran, when auto review is off, or when the agent cannot be known yet.
	PlannedAgent string `json:"plannedAgent,omitempty"`
	// FailedAttempts counts the failed passes since the last pass with a verdict.
	FailedAttempts int `json:"failedAttempts"`
	// LastFailure is the newest of those failed passes. Absent when there are none.
	LastFailure *ReviewerFailureView `json:"lastFailure,omitempty"`
	// CorrectionRound is the correction round the PR is on: how many commits a
	// reviewer asked changes for, capped at CorrectionLimit. 0 before the first.
	CorrectionRound int `json:"correctionRound"`
	// CorrectionLimit is the project's maximum number of rounds; 0 is unlimited.
	CorrectionLimit int `json:"correctionLimit"`
}

// TimingView is the counted time of one node.
type TimingView struct {
	WorkSeconds    int64 `json:"workSeconds"`
	WaitSeconds    int64 `json:"waitSeconds"`
	ReworkSeconds  int64 `json:"reworkSeconds"`
	ElapsedSeconds int64 `json:"elapsedSeconds"`
	Overrun        bool  `json:"overrun"`
}

// UsageView is tokens with and without cache plus cost.
type UsageView struct {
	Available           bool    `json:"available"`
	UncachedInputTokens int64   `json:"uncachedInputTokens"`
	CacheReadTokens     int64   `json:"cacheReadTokens"`
	CacheWriteTokens    int64   `json:"cacheWriteTokens"`
	OutputTokens        int64   `json:"outputTokens"`
	CacheHitRatio       float64 `json:"cacheHitRatio"`
	CostNanos           int64   `json:"costNanos"`
	CostKind            string  `json:"costKind" enum:"reported,calculated,none"`
	// Requests is how many model responses (usage events) the session
	// recorded. Absent when none were.
	Requests int64 `json:"requests,omitempty"`
}

// CriterionView is one acceptance criterion of a sub-issue with the result the
// orchestrator recorded for it. Status is empty when none was reported.
type CriterionView struct {
	Text       string `json:"text"`
	HowChecked string `json:"howChecked"`
	Status     string `json:"status" enum:",pending,met,unmet"`
}

// BriefView is what the orchestrator reported about a sub-issue.
type BriefView struct {
	Body         string          `json:"body"`
	Criteria     []CriterionView `json:"criteria"`
	PlannedFiles []string        `json:"plannedFiles"`
	// Goal, Context, MayTouch, MustNotTouch and Delivery are the fixed
	// sections of the sub-issue body ("## Goal", "## Context", "## May touch",
	// "## Must not touch", "## Delivery"). Each is absent when the body does
	// not have that section; the text is never filled in.
	Goal         string   `json:"goal,omitempty"`
	Context      string   `json:"context,omitempty"`
	MayTouch     []string `json:"mayTouch,omitempty"`
	MustNotTouch []string `json:"mustNotTouch,omitempty"`
	Delivery     []string `json:"delivery,omitempty"`
}

// NodeView is one plan node.
type NodeView struct {
	ID         string       `json:"id"`
	Kind       string       `json:"kind" enum:"worker,sync,e2e"`
	Position   int          `json:"position"`
	SubIssue   SubIssueView `json:"subIssue"`
	Branch     string       `json:"branch"`
	State      string       `json:"state" enum:"waiting_deps,queued,working,waiting_ci,in_review,fixing,waiting_human,ready_to_integrate,integrated,done,failed,terminated"`
	StateSince time.Time    `json:"stateSince"`
	// DisplayStatus is the worker session's derived status, the one value every
	// surface shows. Empty when the node has no session. State above only
	// drives time segments.
	DisplayStatus string `json:"displayStatus"`
	// ActiveAfterIntegration is true while the node is integrated and its worker
	// is still working, so its later commits are outside the integration.
	ActiveAfterIntegration bool    `json:"activeAfterIntegration,omitempty"`
	WorkerSessionID        *string `json:"workerSessionId"`
	// PendingReport is the worker's latest report while it still waits on an
	// answer from the orchestrator. Absent otherwise.
	PendingReport   *domain.PendingReport `json:"pendingReport,omitempty"`
	Agent           string                `json:"agent"`
	Model           string                `json:"model"`
	Effort          string                `json:"effort"`
	DependsOn       []string              `json:"dependsOn"`
	Dependencies    []DependencyView      `json:"dependencies"`
	PR              *NodePRView           `json:"pr"`
	Reviewer        *ReviewerView         `json:"reviewer"`
	EstimateSeconds *int64                `json:"estimateSeconds"`
	Timing          TimingView            `json:"timing"`
	Usage           UsageView             `json:"usage"`
	// Brief is the sub-issue body, criteria and planned files the orchestrator
	// reported. Absent until it reports them.
	Brief *BriefView `json:"brief,omitempty"`
	// Git is the worker's branch and push facts; absent until the daemon has
	// observed the worker's branch.
	Git *NodeGitView `json:"git,omitempty"`
}

// TotalsView is the issue-level aggregate. Stopped time is in none of it.
type TotalsView struct {
	IssueElapsedSeconds int64     `json:"issueElapsedSeconds"`
	AgentWorkSeconds    int64     `json:"agentWorkSeconds"`
	WaitSeconds         int64     `json:"waitSeconds"`
	ReworkSeconds       int64     `json:"reworkSeconds"`
	ParallelFactor      float64   `json:"parallelFactor"`
	EstimateSeconds     *int64    `json:"estimateSeconds"`
	Overrun             bool      `json:"overrun"`
	Usage               UsageView `json:"usage"`
}

// SegmentView is one recorded time segment. EndedAt is nil while it is open.
type SegmentView struct {
	ID          int64      `json:"id"`
	NodeID      string     `json:"nodeId"`
	SubjectKind string     `json:"subjectKind" enum:"worker,reviewer"`
	SubjectID   string     `json:"subjectId"`
	State       string     `json:"state"`
	StartedAt   time.Time  `json:"startedAt"`
	EndedAt     *time.Time `json:"endedAt"`
}

// NodeTimeView is the counted time of one node.
type NodeTimeView struct {
	NodeID         string `json:"nodeId"`
	WorkSeconds    int64  `json:"workSeconds"`
	WaitSeconds    int64  `json:"waitSeconds"`
	ReworkSeconds  int64  `json:"reworkSeconds"`
	ElapsedSeconds int64  `json:"elapsedSeconds"`
}

// TimeView is the data behind the Time tabs and the Gantt.
type TimeView struct {
	ServerNow time.Time      `json:"serverNow"`
	Segments  []SegmentView  `json:"segments"`
	PerNode   []NodeTimeView `json:"perNode"`
	Totals    TotalsView     `json:"totals"`
}
