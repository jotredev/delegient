package httpd

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/caller"
	"github.com/aoagents/agent-orchestrator/backend/internal/config"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/controllers"
)

type onePlanner struct{}

func (onePlanner) IsPlanningChat(_ context.Context, id domain.SessionID) (bool, error) {
	return id == "p-planner", nil
}

func TestPlanningChatCannotStartClaimMergeOrRegister(t *testing.T) {
	router := NewRouterWithControl(config.Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, APIDeps{PlannerSessions: onePlanner{}}, ControlDeps{})
	do := func(session, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Host = "127.0.0.1"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(caller.Header, session)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	refused := []struct{ name, method, path string }{
		{"spawn a session", http.MethodPost, "/api/v1/sessions"},
		{"spawn an orchestrator", http.MethodPost, "/api/v1/orchestrators"},
		{"delegate a task", http.MethodPost, "/api/v1/orchestrators/delegate"},
		{"prepare a task", http.MethodPost, "/api/v1/projects/p/tasks/prepare"},
		{"claim a pull request", http.MethodPost, "/api/v1/sessions/p-planner/pr/claim"},
		{"merge", http.MethodPost, "/api/v1/prs/1/merge"},
		{"merge a sub pull request", http.MethodPost, "/api/v1/prs/1/merge-sub"},
		{"merge a stack", http.MethodPost, "/api/v1/prs/1/stack/merge"},
		{"register a plan", http.MethodPut, "/api/v1/workflow-plans"},
		{"run a cue", http.MethodPost, "/api/v1/cues/c/invoke"},
		{"create an automation", http.MethodPost, "/api/v1/automations"},
		{"create issues", http.MethodPost, "/api/v1/projects/p/planning/issues"},
		{"launch ideas", http.MethodPost, "/api/v1/projects/p/planning/launch"},
		{"delete an idea", http.MethodDelete, "/api/v1/planning/ideas/i"},
		{"mark an idea done", http.MethodPost, "/api/v1/planning/ideas/i/done"},
		{"reorder ideas", http.MethodPut, "/api/v1/planning/ideas/i/position"},
	}
	for _, tc := range refused {
		rec := do("p-planner", tc.method, tc.path, "{}")
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "PLANNING_CHAT_READ_ONLY") {
			t.Errorf("%s: %d %s", tc.name, rec.Code, rec.Body.String())
		}
		if other := do("p-worker", tc.method, tc.path, "{}"); strings.Contains(other.Body.String(), "PLANNING_CHAT_READ_ONLY") {
			t.Errorf("%s: a worker was refused as a planning chat", tc.name)
		}
	}
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/projects/p/planning/ideas"},
		{http.MethodPost, "/api/v1/projects/p/planning/ideas"},
		{http.MethodPatch, "/api/v1/planning/ideas/i"},
		{http.MethodPost, "/api/v1/planning/ideas/i/questions"},
		{http.MethodPost, "/api/v1/planning/ideas/i/questions/q/answer"},
		{http.MethodDelete, "/api/v1/planning/ideas/i/questions/q"},
	} {
		if rec := do("p-planner", tc.method, tc.path, "{}"); rec.Code == http.StatusForbidden {
			t.Errorf("%s %s was refused: %s", tc.method, tc.path, rec.Body.String())
		}
	}
}

func TestPlanningIssueAndLaunchAreNotAvailableYet(t *testing.T) {
	router := NewRouterWithControl(config.Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, APIDeps{Planning: unused{}}, ControlDeps{})
	for _, path := range []string{"/api/v1/projects/p/planning/issues", "/api/v1/projects/p/planning/launch"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"ideaIds":["a"]}`))
		req.Host = "127.0.0.1"
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotImplemented || !strings.Contains(rec.Body.String(), "PLANNING_NOT_AVAILABLE") {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
}

// unused stands in for a planning service no route here calls.
type unused struct{ controllers.PlanningService }
