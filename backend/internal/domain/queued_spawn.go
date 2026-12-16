package domain

import "time"

// QueuedSpawnID identifies one worker spawn waiting in a project's queue.
type QueuedSpawnID int64

// QueueReason says why a queued spawn has not started yet.
type QueueReason string

const (
	// QueueReasonCapacity means the project's workers fill its worker limit.
	QueueReasonCapacity QueueReason = "capacity"
	// QueueReasonDependencies means a sub-issue it depends on is not merged
	// into the issue branch yet.
	QueueReasonDependencies QueueReason = "dependencies"
)

// Valid reports whether r is a known reason.
func (r QueueReason) Valid() bool {
	return r == QueueReasonCapacity || r == QueueReasonDependencies
}

// QueuedSpawnRequest is the part of a spawn request a queued entry keeps, so
// the daemon can make the same request when the entry starts. Requests with
// attachments, forks or transfers are never queued, so none is kept here.
type QueuedSpawnRequest struct {
	IssueID             IssueID         `json:"issueId,omitempty"`
	ParentSessionID     SessionID       `json:"parentSessionId,omitempty"`
	TrackerProvider     TrackerProvider `json:"trackerProvider,omitempty"`
	Harness             AgentHarness    `json:"harness,omitempty"`
	Branch              string          `json:"branch,omitempty"`
	BaseBranch          string          `json:"baseBranch,omitempty"`
	Prompt              string          `json:"prompt,omitempty"`
	DisplayName         string          `json:"displayName,omitempty"`
	Model               string          `json:"model,omitempty"`
	Effort              string          `json:"effort,omitempty"`
	AccountID           string          `json:"accountId,omitempty"`
	AutoCompactWindow   string          `json:"autoCompactWindow,omitempty"`
	Mode                SessionMode     `json:"mode,omitempty"`
	ApprovalMode        PermissionMode  `json:"approvalMode,omitempty"`
	RequestedOutput     RequestedOutput `json:"requestedOutput,omitempty"`
	TaskType            TaskType        `json:"taskType,omitempty"`
	DisplayNameExplicit bool            `json:"displayNameExplicit,omitempty"`
	TerminateOnPRMerge  *bool           `json:"terminateOnPrMerge,omitempty"`
	EffortOverride      bool            `json:"effortOverride,omitempty"`
	FastMode            bool            `json:"fastMode,omitempty"`
	Async               bool            `json:"async,omitempty"`
	// ClientRequestID and ClientRequestHash keep a retried request from
	// queuing twice, and let a retry after the start replay its session.
	ClientRequestID   string `json:"clientRequestId,omitempty"`
	ClientRequestHash string `json:"clientRequestHash,omitempty"`
}

// QueuedSpawn is one worker spawn waiting for a place or for its dependencies.
// IssueNumber is 0 when the request names no issue. WaitingOn lists the
// sub-issue numbers it still waits for when Reason is dependencies.
type QueuedSpawn struct {
	ID          QueuedSpawnID
	ProjectID   ProjectID
	IssueNumber int
	Request     QueuedSpawnRequest
	Reason      QueueReason
	WaitingOn   []int
	CreatedAt   time.Time
}
