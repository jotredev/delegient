package controllers_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/config"
	"github.com/aoagents/agent-orchestrator/backend/internal/copyenv"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd"
)

type portVariables struct{}

func (portVariables) Variables(_ context.Context, id domain.ProjectID) ([]copyenv.Variable, []copyenv.Problem, bool, error) {
	switch id {
	case "app":
		return []copyenv.Variable{{Name: "PORT", Moved: true}}, nil, true, nil
	case "empty":
		return nil, nil, true, nil
	}
	return nil, nil, false, nil
}

func TestProjectsAPI_PortVariables(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(httpd.NewRouterWithControl(config.Config{}, log, nil, httpd.APIDeps{PortVariables: portVariables{}}, httpd.ControlDeps{}))
	t.Cleanup(srv.Close)
	for id, want := range map[string]struct {
		status int
		body   string
	}{
		"app":     {http.StatusOK, `"name":"PORT"`},
		"empty":   {http.StatusOK, `"variables":[]`},
		"unknown": {http.StatusNotFound, "PROJECT_NOT_FOUND"},
	} {
		body, status, _ := doRequest(t, srv, "GET", "/api/v1/projects/"+id+"/port-variables", "")
		if status != want.status || !strings.Contains(string(body), want.body) {
			t.Errorf("%s: %d %s", id, status, body)
		}
	}
}
