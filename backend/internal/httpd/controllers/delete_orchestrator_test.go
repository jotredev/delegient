package controllers_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/config"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/controllers"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
)

type orchestratorDeletingService struct {
	*fakeSessionService
	orchestratorsDeleted []domain.SessionID
	keptArtifacts        []bool
}

func (s *orchestratorDeletingService) DeleteOrchestrator(_ context.Context, id domain.SessionID, opts sessionsvc.DeleteOrchestratorOptions) error {
	s.keptArtifacts = append(s.keptArtifacts, opts.KeepArtifacts)
	if err := opts.Stopped(); err != nil {
		return err
	}
	s.orchestratorsDeleted = append(s.orchestratorsDeleted, id)
	return nil
}

type recordingQueue struct {
	controllers.WorkerQueue
	removed []string
}

func (q *recordingQueue) RemoveOrchestrator(_ context.Context, projectID domain.ProjectID, id domain.SessionID, remove func(func() error) error) error {
	q.removed = append(q.removed, string(projectID)+"/"+string(id))
	return remove(func() error { return nil })
}

// stop=true stops and deletes an orchestrator in one step, and nothing else.
func TestSessionsAPI_DeleteOrchestrator(t *testing.T) {
	svc := &orchestratorDeletingService{fakeSessionService: newFakeSessionService()}
	queue := &recordingQueue{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(httpd.NewRouterWithControl(config.Config{}, log, nil, httpd.APIDeps{Sessions: svc, SpawnQueue: queue}, httpd.ControlDeps{}))
	t.Cleanup(srv.Close)
	if body, status, _ := doRequest(t, srv, http.MethodDelete, "/api/v1/sessions/ao-1?stop=true", ""); status != http.StatusOK {
		t.Fatalf("delete = %d %s", status, body)
	}
	if body, status, _ := doRequest(t, srv, http.MethodDelete, "/api/v1/sessions/ao-1?stop=true&keepArtifacts=true", ""); status != http.StatusOK {
		t.Fatalf("delete keeping = %d %s", status, body)
	}
	if !slices.Equal(svc.keptArtifacts, []bool{false, true}) {
		t.Fatalf("keptArtifacts = %v", svc.keptArtifacts)
	}
	if !slices.Equal(svc.orchestratorsDeleted, []domain.SessionID{"ao-1", "ao-1"}) || len(svc.deleted) != 0 || len(svc.keepingDeleted) != 0 {
		t.Fatalf("orchestrators = %v, deleted = %v, keeping = %v", svc.orchestratorsDeleted, svc.deleted, svc.keepingDeleted)
	}
	if !slices.Equal(queue.removed, []string{"ao/ao-1", "ao/ao-1"}) {
		t.Fatalf("queue removals = %v, want the orchestrator's", queue.removed)
	}
}
