package controllers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	projectsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/project"
)

type settingsOnlyProjects struct {
	projectsvc.Manager
}

func (settingsOnlyProjects) SetConfig(context.Context, domain.ProjectID, projectsvc.SetConfigInput) (projectsvc.Project, error) {
	return projectsvc.Project{}, nil
}

func (settingsOnlyProjects) UpdateSettings(context.Context, domain.ProjectID, projectsvc.UpdateSettingsInput) (projectsvc.Project, error) {
	return projectsvc.Project{}, nil
}

type nudgeSpy struct {
	ProjectQueue
	projects []domain.ProjectID
}

func (n *nudgeSpy) Nudge(p domain.ProjectID) { n.projects = append(n.projects, p) }

func TestSavingProjectSettingsNudgesTheWorkerQueue(t *testing.T) {
	spy := &nudgeSpy{}
	c := &ProjectsController{Mgr: settingsOnlyProjects{}, Queue: spy}
	r := chi.NewRouter()
	c.Register(r)
	for _, path := range []string{"/projects/p1/config", "/projects/p1"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, path, strings.NewReader(`{}`)))
		if rec.Code != http.StatusOK {
			t.Fatalf("PUT %s = %d %s", path, rec.Code, rec.Body)
		}
	}
	if len(spy.projects) != 2 || spy.projects[0] != "p1" || spy.projects[1] != "p1" {
		t.Fatalf("nudges = %v", spy.projects)
	}
}
