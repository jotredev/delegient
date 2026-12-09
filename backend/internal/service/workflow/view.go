package workflow

import "time"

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
	EstimateSeconds       *int64       `json:"estimateSeconds"`
	StartedAt             *time.Time   `json:"startedAt"`
	FinishedAt            *time.Time   `json:"finishedAt"`
	ServerNow             time.Time    `json:"serverNow"`
	UpdatedAt             time.Time    `json:"updatedAt"`
	Nodes                 []NodeView   `json:"nodes"`
	Totals                TotalsView   `json:"totals"`
}

// IssueView names the parent issue.
type IssueView struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	Branch string `json:"branch"`
}

// FinalPRView is the PR from the issue branch into the default branch.
type FinalPRView struct {
	URL            string `json:"url"`
	Number         int    `json:"number"`
	State          string `json:"state" enum:",draft,open,merged,closed"`
	CI             string `json:"ci" enum:"unknown,pending,passing,failing"`
	Mergeability   string `json:"mergeability"`
	ReviewDecision string `json:"reviewDecision"`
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
	State      string `json:"state" enum:"waiting_deps,queued,working,waiting_ci,in_review,fixing,waiting_human,ready_to_integrate,integrated,failed,terminated"`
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
}

// ReviewerView is a node's reviewer lane.
type ReviewerView struct {
	ReviewID            string      `json:"reviewId"`
	Agent               string      `json:"agent"`
	State               string      `json:"state" enum:"waiting_pr,reviewing,approved,changes_requested"`
	Rounds              []RoundView `json:"rounds"`
	RuleChecksAvailable bool        `json:"ruleChecksAvailable"`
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
}

// NodeView is one plan node.
type NodeView struct {
	ID              string           `json:"id"`
	Kind            string           `json:"kind" enum:"worker,sync,e2e"`
	Position        int              `json:"position"`
	SubIssue        SubIssueView     `json:"subIssue"`
	Branch          string           `json:"branch"`
	State           string           `json:"state" enum:"waiting_deps,queued,working,waiting_ci,in_review,fixing,waiting_human,ready_to_integrate,integrated,failed,terminated"`
	StateSince      time.Time        `json:"stateSince"`
	WorkerSessionID *string          `json:"workerSessionId"`
	Agent           string           `json:"agent"`
	Model           string           `json:"model"`
	Effort          string           `json:"effort"`
	DependsOn       []string         `json:"dependsOn"`
	Dependencies    []DependencyView `json:"dependencies"`
	PR              *NodePRView      `json:"pr"`
	Reviewer        *ReviewerView    `json:"reviewer"`
	EstimateSeconds *int64           `json:"estimateSeconds"`
	Timing          TimingView       `json:"timing"`
	Usage           UsageView        `json:"usage"`
	// Brief is the sub-issue body, criteria and planned files the orchestrator
	// reported. Absent until it reports them.
	Brief *BriefView `json:"brief,omitempty"`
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
