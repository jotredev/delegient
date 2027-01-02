package domain

import (
	"errors"
	"strings"
	"time"
)

// Project planning: ideas talked through in planning chats, their documents,
// the questions still to decide, and the sessions they were launched into.

// PlanningIdeaStatus is derived on read and never stored.
type PlanningIdeaStatus string

// Idea statuses, in the order in which they win.
const (
	PlanningIdeaDone     PlanningIdeaStatus = "done"
	PlanningIdeaQueued   PlanningIdeaStatus = "queued"
	PlanningIdeaRunning  PlanningIdeaStatus = "running"
	PlanningIdeaNeedsYou PlanningIdeaStatus = "needs_you"
	PlanningIdeaReady    PlanningIdeaStatus = "ready"
	PlanningIdeaPaused   PlanningIdeaStatus = "paused"
	PlanningIdeaNew      PlanningIdeaStatus = "idea"
)

// PlanningIdeaPausedAfter is how long an unfinished idea goes without activity
// before it reads as paused.
const PlanningIdeaPausedAfter = 72 * time.Hour

// PlanningAuthor is who wrote a version of an idea's document.
type PlanningAuthor string

// Document authors.
const (
	PlanningAuthorAgent PlanningAuthor = "agent"
	PlanningAuthorUser  PlanningAuthor = "user"
)

// PlanningIssue is the tracker issue an idea is tied to.
type PlanningIssue struct {
	Provider string
	Repo     string
	Number   int
	URL      string
	// ClosedAt is set once the issue was seen closed as completed.
	ClosedAt *time.Time
}

// PlanningIdea is one stored idea.
type PlanningIdea struct {
	ID            string
	ProjectID     ProjectID
	ChatSessionID SessionID // empty once its chat is deleted
	Title         string
	Summary       string
	// Body is the stored, editable Markdown. The document a person reads also
	// lists the pending questions.
	Body     string
	Locale   string
	Version  int
	Author   PlanningAuthor
	Complete bool // the agent found nothing left to decide
	DoneAt   *time.Time
	Issue    *PlanningIssue
	// IssueRequestedAt marks an issue creation that has not been confirmed.
	IssueRequestedAt *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// PlanningIdeaVersion is one saved version of an idea's document.
type PlanningIdeaVersion struct {
	Version   int
	Title     string
	Summary   string
	Body      string
	Author    PlanningAuthor
	CreatedAt time.Time
}

// PlanningQuestion is one thing still to decide about an idea.
type PlanningQuestion struct {
	ID         string
	IdeaID     string
	Text       string
	Options    []string
	Answer     string
	AskedAt    time.Time
	AnsweredAt *time.Time
	// NeedsDelivery is set when the answer has to reach the chat as a message.
	NeedsDelivery bool
	DeliveredAt   *time.Time
}

// Pending reports whether the question still waits for an answer.
func (q PlanningQuestion) Pending() bool { return q.AnsweredAt == nil }

// PlanningLaunchTarget is what an idea was launched into.
type PlanningLaunchTarget string

// Launch targets.
const (
	PlanningTargetOrchestrator PlanningLaunchTarget = "orchestrator"
	PlanningTargetWorker       PlanningLaunchTarget = "worker"
)

// PlanningLaunch is one launch of an idea.
type PlanningLaunch struct {
	ID     string
	IdeaID string
	Target PlanningLaunchTarget
	// SessionID is the orchestrator or the worker. It is empty from the launch
	// being recorded until its session is seen.
	SessionID SessionID
	// Queued and Starting are read, never stored: the worker waits in the
	// project's queue, or its session's request is not confirmed yet.
	Queued       bool
	Starting     bool
	RequestID    string
	IntegratedAt *time.Time
	CreatedAt    time.Time
}

// planningClientRequestPrefix is Planning's own space of client request ids: the
// session API refuses them, so a session carries one only if Planning asked.
const planningClientRequestPrefix = "planning:"

// ReservedClientRequestID reports whether a caller of the API may not use the id.
func ReservedClientRequestID(id string) bool {
	n := len(planningClientRequestPrefix)
	return len(id) >= n && strings.EqualFold(id[:n], planningClientRequestPrefix)
}

// PlanningClientRequestID is the client request id of a launch's session, which
// finds it whether it started at once, from the queue or before a crash.
func PlanningClientRequestID(project ProjectID, requestID string) string {
	return planningClientRequestPrefix + string(project) + ":" + requestID
}

// IsPlanningRequestID reports whether Planning made the request. The report
// queries apply the same condition in SQL.
func IsPlanningRequestID(id string) bool {
	return strings.HasPrefix(id, planningClientRequestPrefix)
}

// LaunchedFromPlan reports whether the session is a worker launched from
// Planning. One with no orchestrator of its own reports to nobody.
func LaunchedFromPlan(rec SessionRecord) bool {
	return rec.Kind == KindWorker && IsPlanningRequestID(rec.ClientRequestID)
}

// PlanningLaunchPR is a pull request a launched idea's orchestrator produced.
type PlanningLaunchPR struct {
	URL    string
	Number int
	Merged bool
	Closed bool
	// Final marks the plan's final pull request.
	Final bool
}

// PlanningLaunchWork is what was last seen of a launch's work.
type PlanningLaunchWork struct {
	PlanID string
	// PendingWorkers had no pull request yet.
	PendingWorkers []SessionID
	PRs            []PlanningLaunchPR
}

// PlanningChatState is what a planning chat remembers about itself.
type PlanningChatState struct {
	// NameFixed: the person or its first plan named it; it no longer changes by
	// itself.
	NameFixed bool
	// ClosedImplemented: it was closed because its plans are implemented, so
	// unmarking one reopens it.
	ClosedImplemented bool
	// QueueHeld: Planning refused to send its queued messages, which reopening
	// therefore sends. A queue paused by a failed turn is not held.
	QueueHeld bool
}

// Planning errors.
var (
	ErrPlanningIdeaNotFound     = errors.New("planning idea not found")
	ErrPlanningQuestionNotFound = errors.New("planning question not found")
	// ErrPlanningIdeaConflict: the idea changed since the version the writer read.
	ErrPlanningIdeaConflict = errors.New("planning idea changed since it was read")
)

// PlanningIdeaFacts are the durable facts an idea's status is derived from.
type PlanningIdeaFacts struct {
	DoneByPerson bool
	// The latest launch only: an idea launched again follows its new launch.
	LaunchIntegrated  bool // its work merged, or its plan is integrated
	LaunchQueued      bool
	SessionLive       bool // its orchestrator or worker
	IssueCompleted    bool
	HasLaunch         bool
	PendingQuestions  int
	Complete          bool
	LastActivity, Now time.Time
}

// DerivePlanningIdeaStatus returns the first status that applies.
func DerivePlanningIdeaStatus(f PlanningIdeaFacts) PlanningIdeaStatus {
	switch {
	case f.DoneByPerson || f.LaunchIntegrated || f.IssueCompleted:
		return PlanningIdeaDone
	case f.HasLaunch && f.LaunchQueued:
		return PlanningIdeaQueued
	case f.HasLaunch && f.SessionLive:
		return PlanningIdeaRunning
	case f.PendingQuestions > 0:
		return PlanningIdeaNeedsYou
	case f.Complete:
		return PlanningIdeaReady
	case f.Now.Sub(f.LastActivity) >= PlanningIdeaPausedAfter:
		return PlanningIdeaPaused
	default:
		return PlanningIdeaNew
	}
}

// PlanningChatImplementedCode refuses a message to a planning chat whose plans
// are all implemented. Nothing that meets it counts it as a failed delivery.
const PlanningChatImplementedCode = "PLANNING_CHAT_IMPLEMENTED"
