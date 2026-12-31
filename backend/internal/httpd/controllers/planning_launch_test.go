package controllers_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/controllers"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/sqlitetest"
)

func TestLaunchingIdeasWithDifferentIssuesIsRefused(t *testing.T) {
	ctx := context.Background()
	store, err := sqlitetest.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	if err := store.UpsertProject(ctx, domain.ProjectRecord{ID: "p", Path: t.TempDir(), RegisteredAt: now}); err != nil {
		t.Fatal(err)
	}
	svc := planning.New(planning.Deps{Store: store})
	ids := []string{}
	for i, title := range []string{"Alpha", "Beta"} {
		idea, err := svc.CreateIdea(ctx, "p", planning.IdeaInput{Title: title}, planning.Actor{})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SetPlanningIdeaIssue(ctx, idea.ID, domain.PlanningIssue{Provider: "github", Repo: "o/r", Number: i + 1}, now); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, `"`+idea.ID+`"`)
	}
	r := chi.NewRouter()
	(&controllers.PlanningController{Svc: planning.NewLauncher(svc, planning.LaunchDeps{Store: store})}).Register(r)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	resp, err := http.Post(srv.URL+"/projects/p/planning/launch", "application/json",
		strings.NewReader(`{"requestId":"r1","ideaIds":[`+strings.Join(ids, ",")+`]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(body), "PLANNING_DIFFERENT_ISSUES") {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
}
