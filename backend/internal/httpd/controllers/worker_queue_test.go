package controllers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/workerqueue"
	sessionmanager "github.com/aoagents/agent-orchestrator/backend/internal/session_manager"
)

type fakeProjectQueue struct {
	nudgeSpy
	view    workerqueue.QueueView
	removed []domain.QueuedSpawnID
	byUser  []bool
}

func (f *fakeProjectQueue) List(context.Context, domain.ProjectID) (workerqueue.QueueView, error) {
	return f.view, nil
}

func (f *fakeProjectQueue) Remove(_ context.Context, _ domain.ProjectID, id domain.QueuedSpawnID, byUser bool) error {
	if id != 7 {
		return fmt.Errorf("%w: %d", workerqueue.ErrEntryNotFound, id)
	}
	f.removed, f.byUser = append(f.removed, id), append(f.byUser, byUser)
	return nil
}

func queueRouter(q *fakeProjectQueue) chi.Router {
	r := chi.NewRouter()
	(&ProjectsController{Mgr: settingsOnlyProjects{}, Queue: q}).Register(r)
	return r
}

func TestWorkerQueueEndpointListsPlacesAndEntries(t *testing.T) {
	q := &fakeProjectQueue{view: workerqueue.QueueView{
		Capacity: workerqueue.Capacity{Active: 5, Limit: 5},
		Entries: []workerqueue.QueueEntry{{
			QueuedSpawn: domain.QueuedSpawn{ID: 7, ProjectID: "p1", IssueNumber: 6, Reason: domain.QueueReasonDependencies, WaitingOn: []int{4}, CreatedAt: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), Request: domain.QueuedSpawnRequest{DisplayName: "Panels", ParentSessionID: "p1-orch"}},
			Position:    1,
			Preview:     sessionmanager.WorkerStartPreview{Prompt: "Build the panels", Agent: domain.HarnessCodex, Model: "gpt-5", Effort: "high"},
		}},
	}}
	rec := httptest.NewRecorder()
	queueRouter(q).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/projects/p1/worker-queue", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Active  int  `json:"active"`
		Limit   *int `json:"limit"`
		Entries []struct {
			ID            int64  `json:"id"`
			IssueNumber   int    `json:"issueNumber"`
			Reason        string `json:"reason"`
			WaitingOn     []int  `json:"waitingOn"`
			Position      int    `json:"position"`
			PromptPreview string `json:"promptPreview"`
			Planned       struct {
				Agent, Model, Effort string
			} `json:"planned"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Active != 5 || out.Limit == nil || *out.Limit != 5 || len(out.Entries) != 1 {
		t.Fatalf("view = %s", rec.Body)
	}
	e := out.Entries[0]
	if e.ID != 7 || e.IssueNumber != 6 || e.Reason != "dependencies" || len(e.WaitingOn) != 1 || e.Position != 1 || e.PromptPreview != "Build the panels" || e.Planned.Agent != "codex" || e.Planned.Model != "gpt-5" || e.Planned.Effort != "high" {
		t.Fatalf("entry = %+v", e)
	}
}

func TestWorkerQueueEndpointRemovesAnEntry(t *testing.T) {
	q := &fakeProjectQueue{}
	r := queueRouter(q)
	for _, tc := range []struct {
		path   string
		status int
	}{
		{"/projects/p1/worker-queue/7", http.StatusNoContent},
		{"/projects/p1/worker-queue/7?by=p1-orch", http.StatusNoContent},
		{"/projects/p1/worker-queue/8", http.StatusNotFound},
		{"/projects/p1/worker-queue/abc", http.StatusBadRequest},
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, tc.path, nil))
		if rec.Code != tc.status {
			t.Fatalf("DELETE %s = %d %s; want %d", tc.path, rec.Code, rec.Body, tc.status)
		}
	}
	if len(q.byUser) != 2 || !q.byUser[0] || q.byUser[1] {
		t.Fatalf("byUser = %v; the app removes as the user, an orchestrator does not", q.byUser)
	}
}
