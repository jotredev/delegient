package controllers_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/config"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/controllers"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
)

type orchestratorDeletingService struct {
	*fakeSessionService
	queued []sessionsvc.QueuedTask
	opts   []sessionsvc.DeleteOrchestratorOptions
}

func (s *orchestratorDeletingService) CheckOrchestratorDeletion(_ context.Context, _ domain.SessionID, queued []sessionsvc.QueuedTask) (sessionsvc.DeletionCheck, error) {
	s.queued = queued
	return sessionsvc.DeletionCheck{Workers: 2, Pending: []sessionsvc.DeletionItem{
		{Key: "queued:4", Cause: sessionsvc.PendingQueued, Name: "Fix it"},
	}}, nil
}

func (s *orchestratorDeletingService) DeleteOrchestrator(ctx context.Context, _ domain.SessionID, opts sessionsvc.DeleteOrchestratorOptions) error {
	queued, err := opts.Queued(ctx)
	if err != nil {
		return err
	}
	s.queued = queued
	s.opts = append(s.opts, opts)
	return opts.Stopped()
}

type recordingQueue struct {
	controllers.WorkerQueue
	removed   []string
	cancelled int
}

func (q *recordingQueue) QueuedBy(context.Context, domain.ProjectID, domain.SessionID) ([]domain.QueuedSpawn, error) {
	return []domain.QueuedSpawn{{ID: 4, IssueNumber: 7, Request: domain.QueuedSpawnRequest{Prompt: "Fix it\nmore"}}}, nil
}

func (q *recordingQueue) RemoveOrchestrator(_ context.Context, projectID domain.ProjectID, id domain.SessionID, remove func(func() error) error) error {
	q.removed = append(q.removed, string(projectID)+"/"+string(id))
	return remove(func() error { q.cancelled++; return nil })
}

func TestSessionsAPI_DeleteOrchestrator(t *testing.T) {
	svc := &orchestratorDeletingService{fakeSessionService: newFakeSessionService()}
	queue := &recordingQueue{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(httpd.NewRouterWithControl(config.Config{}, log, nil, httpd.APIDeps{Sessions: svc, SpawnQueue: queue}, httpd.ControlDeps{}))
	t.Cleanup(srv.Close)

	body, status, _ := doRequest(t, srv, http.MethodGet, "/api/v1/sessions/ao-1/deletion", "")
	want := `{"workers":2,"pending":[{"key":"queued:4","cause":"queued","name":"Fix it"}],"keptHistories":[]}`
	if status != http.StatusOK || strings.TrimSpace(string(body)) != want {
		t.Fatalf("check = %d %s", status, body)
	}
	if !slices.Equal(svc.queued, []sessionsvc.QueuedTask{{ID: 4, Label: "#7"}}) {
		t.Fatalf("queued = %v", svc.queued)
	}
	if len(queue.removed) != 0 {
		t.Fatal("a check held the queue")
	}

	body, status, _ = doRequest(t, srv, http.MethodPost, "/api/v1/sessions/ao-1/deletion", `{"acknowledged":["queued:4"],"keepArtifacts":true}`)
	if status != http.StatusOK {
		t.Fatalf("delete = %d %s", status, body)
	}
	if len(svc.opts) != 1 || !svc.opts[0].KeepArtifacts || !slices.Equal(svc.opts[0].Acknowledged, []string{"queued:4"}) {
		t.Fatalf("options = %+v", svc.opts)
	}
	if queue.cancelled != 1 || !slices.Equal(queue.removed, []string{"ao/ao-1"}) || len(svc.deleted) != 0 {
		t.Fatalf("cancelled = %d, removals = %v, deleted = %v", queue.cancelled, queue.removed, svc.deleted)
	}
}
