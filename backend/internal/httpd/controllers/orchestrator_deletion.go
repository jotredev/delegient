package controllers

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apispec"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/envelope"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
)

const deletionPath = "/api/v1/sessions/{sessionId}/deletion"

// orchestratorDeleteService checks and deletes an orchestrator with all it owns.
type orchestratorDeleteService interface {
	CheckOrchestratorDeletion(ctx context.Context, id domain.SessionID, queued []sessionsvc.QueuedTask) (sessionsvc.DeletionCheck, error)
	DeleteOrchestrator(ctx context.Context, id domain.SessionID, opts sessionsvc.DeleteOrchestratorOptions) error
}

// orchestratorQueue lists, holds and then cancels a deleted orchestrator's
// queued worker tasks. *workerqueue.Service implements it.
type orchestratorQueue interface {
	QueuedBy(ctx context.Context, projectID domain.ProjectID, id domain.SessionID) ([]domain.QueuedSpawn, error)
	RemoveOrchestrator(ctx context.Context, projectID domain.ProjectID, id domain.SessionID, remove func(cancelQueued func() error) error) error
}

// queuedTasks is how the deletion reads the orchestrator's queue.
func queuedTasks(queue orchestratorQueue, projectID domain.ProjectID, id domain.SessionID) func(context.Context) ([]sessionsvc.QueuedTask, error) {
	return func(ctx context.Context) ([]sessionsvc.QueuedTask, error) {
		entries, err := queue.QueuedBy(ctx, projectID, id)
		if err != nil {
			return nil, err
		}
		tasks := make([]sessionsvc.QueuedTask, len(entries))
		for i, e := range entries {
			label := e.Request.DisplayName
			if label == "" && e.IssueNumber > 0 {
				label = fmt.Sprintf("#%d", e.IssueNumber)
			}
			if label == "" {
				label, _, _ = strings.Cut(e.Request.Prompt, "\n")
			}
			tasks[i] = sessionsvc.QueuedTask{ID: int64(e.ID), Label: label}
		}
		return tasks, nil
	}
}

func (c *SessionsController) checkDeletion(w http.ResponseWriter, r *http.Request) {
	svc, ok := c.Svc.(orchestratorDeleteService)
	if !ok {
		apispec.NotImplemented(w, r, http.MethodGet, deletionPath)
		return
	}
	id := sessionID(r)
	var queued []sessionsvc.QueuedTask
	if queue, ok := c.Queue.(orchestratorQueue); ok {
		sess, err := c.Svc.Get(r.Context(), id)
		if err == nil {
			queued, err = queuedTasks(queue, sess.ProjectID, id)(r.Context())
		}
		if err != nil {
			envelope.WriteError(w, r, err)
			return
		}
	}
	check, err := svc.CheckOrchestratorDeletion(r.Context(), id, queued)
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	out := OrchestratorDeletionResponse{
		Workers:       check.Workers,
		Pending:       make([]OrchestratorDeletionItem, len(check.Pending)),
		KeptHistories: append([]string{}, check.KeptHistories...),
	}
	for i, item := range check.Pending {
		out.Pending[i] = OrchestratorDeletionItem{
			Key: item.Key, Cause: item.Cause, SessionID: item.SessionID, Name: item.Name, Detail: item.Detail,
		}
	}
	envelope.WriteJSON(w, http.StatusOK, out)
}

func (c *SessionsController) deleteOrchestrator(w http.ResponseWriter, r *http.Request) {
	svc, ok := c.Svc.(orchestratorDeleteService)
	if !ok {
		apispec.NotImplemented(w, r, http.MethodPost, deletionPath)
		return
	}
	var in DeleteOrchestratorRequest
	if err := decodeJSON(r, &in); err != nil {
		envelope.WriteAPIError(w, r, http.StatusBadRequest, "bad_request", "INVALID_JSON", "Invalid JSON body", nil)
		return
	}
	id := sessionID(r)
	opts := sessionsvc.DeleteOrchestratorOptions{Acknowledged: in.Acknowledged, KeepArtifacts: in.KeepArtifacts}
	keptBranches := []OrchestratorKeptBranch{}
	opts.BranchesKept = func(kept []domain.KeptBranch) {
		for _, k := range kept {
			keptBranches = append(keptBranches, OrchestratorKeptBranch{
				Repo: k.Repo, Branch: k.Branch, Remote: k.Remote, Reason: k.Reason, Detail: k.Detail,
			})
		}
	}
	var err error
	if queue, ok := c.Queue.(orchestratorQueue); ok {
		var sess domain.Session
		if sess, err = c.Svc.Get(r.Context(), id); err == nil {
			opts.Queued = queuedTasks(queue, sess.ProjectID, id)
			err = queue.RemoveOrchestrator(r.Context(), sess.ProjectID, id, func(cancelQueued func() error) error {
				opts.Stopped = cancelQueued
				return svc.DeleteOrchestrator(r.Context(), id, opts)
			})
		}
	} else {
		err = svc.DeleteOrchestrator(r.Context(), id, opts)
	}
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	envelope.WriteJSON(w, http.StatusOK, DeleteOrchestratorResponse{OK: true, SessionID: id, KeptBranches: keptBranches})
}
