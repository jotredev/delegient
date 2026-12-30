package httpd_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/config"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd"
	planningsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
	sessionmanager "github.com/aoagents/agent-orchestrator/backend/internal/session_manager"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/sqlitetest"
)

// Deleting a planning chat uses the session route, and its ideas stay.
func TestDeletingAPlanningChatByItsSessionRouteKeepsItsIdeas(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := sqlitetest.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Now().UTC()
	if err := store.UpsertProject(ctx, domain.ProjectRecord{ID: "p", Path: dir, RegisteredAt: now}); err != nil {
		t.Fatal(err)
	}
	chat, err := store.CreateSession(ctx, domain.SessionRecord{
		ProjectID: "p", Kind: domain.KindPlanner, Mode: domain.SessionModeChat, IsTerminated: true,
		Metadata:  domain.SessionMetadata{WorkspacePath: dir},
		Activity:  domain.Activity{State: domain.ActivityExited, LastActivityAt: now},
		CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	planning := planningsvc.New(planningsvc.Deps{Store: store, DataDir: dir})
	idea, err := planning.CreateIdea(ctx, "p", planningsvc.IdeaInput{Title: "Keep me", ChatSessionID: chat.ID}, planningsvc.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	manager := sessionmanager.New(sessionmanager.Deps{Store: store, DataDir: dir})
	sessions := sessionsvc.NewWithDeps(sessionsvc.Deps{Manager: manager, Store: store})
	router := httpd.NewRouterWithControl(config.Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, httpd.APIDeps{Sessions: sessions}, httpd.ControlDeps{})

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/sessions/"+string(chat.ID), nil)
	req.Host = "127.0.0.1"
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code >= 300 {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body.String())
	}
	if _, found, err := store.GetSession(ctx, chat.ID); err != nil || found {
		t.Fatalf("chat after delete: found %v, %v", found, err)
	}
	got, err := planning.Idea(ctx, idea.ID)
	if err != nil || got.Title != "Keep me" || got.ChatSessionID != nil {
		t.Fatalf("idea after delete = %+v, %v", got, err)
	}
}
