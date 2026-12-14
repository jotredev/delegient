package controllers

import (
	"context"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/workerqueue"
)

// spawnWhenFullQueue is the app asking to wait in the project's queue when its
// worker limit is reached.
const spawnWhenFullQueue = "queue"

// SpawnAdmission decides whether a worker spawn starts now or waits in the
// project's queue. *workerqueue.Service implements it.
type SpawnAdmission interface {
	Admit(ctx context.Context, in workerqueue.AdmitInput) (workerqueue.Ticket, error)
}

// WorkerQueue is the daemon's worker queue as the HTTP layer sees it.
type WorkerQueue interface {
	SpawnAdmission
	Nudge(projectID domain.ProjectID)
}

// QueuedSpawnView is a worker spawn waiting in a project's queue.
type QueuedSpawnView struct {
	ID          int64     `json:"id"`
	ProjectID   string    `json:"projectId"`
	IssueNumber int       `json:"issueNumber,omitempty" description:"The sub-issue it will work on; omitted when the spawn names no issue."`
	DisplayName string    `json:"displayName,omitempty"`
	Reason      string    `json:"reason" enum:"capacity,dependencies"`
	WaitingOn   []int     `json:"waitingOn" description:"Sub-issue numbers it still waits for when reason is dependencies."`
	Position    int       `json:"position" description:"1-based place in the project's queue."`
	CreatedAt   time.Time `json:"createdAt"`
	RequestedBy string    `json:"requestedBy,omitempty" description:"The session that asked for it, usually an orchestrator."`
	Active      int       `json:"active" description:"Workers of the project holding a place now."`
	Limit       *int      `json:"limit" description:"The project's worker limit; null when unlimited."`
}

// QueuedSpawnResponse answers a spawn that waits in the queue (202).
type QueuedSpawnResponse struct {
	Queued QueuedSpawnView `json:"queued"`
}

func spawnAdmitInput(in SpawnSessionRequest, displayName string, hasAttachments bool) workerqueue.AdmitInput {
	issue, _ := domain.ParseIssueNumber(in.IssueID)
	return workerqueue.AdmitInput{
		ProjectID:       in.ProjectID,
		IssueNumber:     issue,
		ParentSessionID: in.ParentSessionID,
		WantsQueue:      in.WhenFull == spawnWhenFullQueue,
		HasAttachments:  hasAttachments,
		Kind:            in.Kind,
		Request: domain.QueuedSpawnRequest{
			IssueID: in.IssueID, ParentSessionID: in.ParentSessionID, TrackerProvider: in.TrackerProvider, Harness: in.Harness,
			Branch: in.Branch, BaseBranch: strings.TrimSpace(in.BaseBranch), Prompt: in.Prompt, DisplayName: displayName,
			Model: in.Model, Effort: in.Effort, AccountID: strings.TrimSpace(in.AccountID), AutoCompactWindow: in.AutoCompactWindow,
			Mode: in.Mode, ApprovalMode: in.ApprovalMode, RequestedOutput: in.RequestedOutput,
			DisplayNameExplicit: in.DisplayNameExplicit && displayName != "", TerminateOnPRMerge: in.TerminateOnPRMerge,
			EffortOverride: strings.TrimSpace(in.Effort) != "", FastMode: in.FastMode, Async: in.Async && in.ProjectID != "",
		},
	}
}

func queuedSpawnView(e domain.QueuedSpawn, position int, c workerqueue.Capacity) QueuedSpawnView {
	waiting := e.WaitingOn
	if waiting == nil {
		waiting = []int{}
	}
	v := QueuedSpawnView{
		ID: int64(e.ID), ProjectID: string(e.ProjectID), IssueNumber: e.IssueNumber, DisplayName: e.Request.DisplayName,
		Reason: string(e.Reason), WaitingOn: waiting, Position: position, CreatedAt: e.CreatedAt,
		RequestedBy: string(e.Request.ParentSessionID), Active: c.Active,
	}
	if !c.Unlimited {
		limit := c.Limit
		v.Limit = &limit
	}
	return v
}
