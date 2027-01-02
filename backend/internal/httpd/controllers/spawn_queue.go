package controllers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apispec"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/envelope"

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

// ProjectQueue is a project's worker queue as its routes see it.
type ProjectQueue interface {
	Nudge(projectID domain.ProjectID)
	List(ctx context.Context, projectID domain.ProjectID) (workerqueue.QueueView, error)
	Remove(ctx context.Context, projectID domain.ProjectID, id domain.QueuedSpawnID, byUser bool) error
}

// WorkerQueue is the daemon's worker queue as the HTTP layer sees it.
// *workerqueue.Service implements it.
type WorkerQueue interface {
	SpawnAdmission
	ProjectQueue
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
	// PromptPreview and Planned are listed by the queue route only.
	PromptPreview string            `json:"promptPreview,omitempty" description:"The task prompt the worker receives when it starts, built now; the issue context fetched at start is not in it."`
	Planned       *PlannedStartView `json:"planned,omitempty" description:"The agent, model and effort it would start with now."`
}

// PlannedStartView is what a queued worker would start with now.
type PlannedStartView struct {
	Agent  string `json:"agent,omitempty"`
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}

// WorkerQueueView is a project's worker places and its queue, oldest first.
type WorkerQueueView struct {
	Active  int               `json:"active"`
	Limit   *int              `json:"limit" description:"The project's worker limit; null when unlimited."`
	Entries []QueuedSpawnView `json:"entries"`
}

// WorkerQueueEntryParams names one queued entry of a project.
type WorkerQueueEntryParams struct {
	ID      string `path:"id"`
	EntryID int64  `path:"entryId"`
	By      string `query:"by" description:"The session removing it. Omitted means the user, and the orchestrator that asked for it is told."`
}

// QueuedSpawnResponse answers a spawn that waits in the queue (202).
type QueuedSpawnResponse struct {
	Queued QueuedSpawnView `json:"queued"`
}

func spawnAdmitInput(in SpawnSessionRequest, displayName, requestHash string, hasAttachments bool) workerqueue.AdmitInput {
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
			Mode: in.Mode, ApprovalMode: in.ApprovalMode, RequestedOutput: in.RequestedOutput, TaskType: in.TaskType,
			DisplayNameExplicit: in.DisplayNameExplicit && displayName != "", TerminateOnPRMerge: in.TerminateOnPRMerge,
			EffortOverride: strings.TrimSpace(in.Effort) != "", FastMode: in.FastMode, Async: in.Async && in.ProjectID != "",
			ClientRequestID: in.ClientRequestID, ClientRequestHash: requestHash,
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

func workerQueueView(v workerqueue.QueueView) WorkerQueueView {
	out := WorkerQueueView{Active: v.Capacity.Active, Entries: make([]QueuedSpawnView, 0, len(v.Entries))}
	if !v.Capacity.Unlimited {
		limit := v.Capacity.Limit
		out.Limit = &limit
	}
	for _, e := range v.Entries {
		view := queuedSpawnView(e.QueuedSpawn, e.Position, v.Capacity)
		view.PromptPreview = e.Preview.Prompt
		view.Planned = &PlannedStartView{Agent: string(e.Preview.Agent), Model: e.Preview.Model, Effort: e.Preview.Effort}
		out.Entries = append(out.Entries, view)
	}
	return out
}

func (c *ProjectsController) listWorkerQueue(w http.ResponseWriter, r *http.Request) {
	if c.Queue == nil {
		apispec.NotImplemented(w, r, "GET", "/api/v1/projects/{id}/worker-queue")
		return
	}
	view, err := c.Queue.List(r.Context(), projectID(r))
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	envelope.WriteJSON(w, http.StatusOK, workerQueueView(view))
}

func (c *ProjectsController) removeQueuedWorker(w http.ResponseWriter, r *http.Request) {
	if c.Queue == nil {
		apispec.NotImplemented(w, r, "DELETE", "/api/v1/projects/{id}/worker-queue/{entryId}")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "entryId"), 10, 64)
	if err != nil || id <= 0 {
		envelope.WriteAPIError(w, r, http.StatusBadRequest, "validation", "INVALID_QUEUE_ENTRY", "entryId must be a positive number", nil)
		return
	}
	byUser := strings.TrimSpace(r.URL.Query().Get("by")) == ""
	if err := c.Queue.Remove(r.Context(), projectID(r), domain.QueuedSpawnID(id), byUser); err != nil {
		if errors.Is(err, workerqueue.ErrEntryNotFound) {
			envelope.WriteAPIError(w, r, http.StatusNotFound, "not_found", "QUEUE_ENTRY_NOT_FOUND", "The project has no queued worker with that id", nil)
			return
		}
		if errors.Is(err, workerqueue.ErrEntryStarting) {
			envelope.WriteAPIError(w, r, http.StatusConflict, "conflict", "WORKER_QUEUE_ENTRY_STARTING", "That task is already starting, so it can no longer be removed", nil)
			return
		}
		envelope.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
