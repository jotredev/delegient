package controllers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

type fakePromptLog struct{ prompts []domain.DeliveredPrompt }

func (f fakePromptLog) ListDeliveredPrompts(context.Context, domain.SessionID) ([]domain.DeliveredPrompt, error) {
	return f.prompts, nil
}

func promptsRouter(log SessionActivityLog, prompts DeliveredPromptLog) http.Handler {
	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) {
		(&SessionActivityController{Log: log, Prompts: prompts}).Register(r)
	})
	return r
}

func TestDeliveredPromptsEndpoint(t *testing.T) {
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	prompts := fakePromptLog{prompts: []domain.DeliveredPrompt{
		{ID: 1, Role: domain.PromptRoleSystem, Origin: domain.PromptOriginDelegient, Text: "rules", CreatedAt: at},
		{ID: 2, Role: domain.PromptRoleCorrection, Text: "fix it", CreatedAt: at.Add(time.Minute)},
	}}
	h := promptsRouter(&fakeActivityLog{mode: domain.SessionModeTUI, known: true}, prompts)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/sessions/w1/delivered-prompts", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var got struct {
		Prompts []map[string]any `json:"prompts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Prompts) != 2 || got.Prompts[0]["role"] != "system" || got.Prompts[0]["origin"] != "delegient" || got.Prompts[0]["text"] != "rules" ||
		got.Prompts[1]["origin"] != "" || got.Prompts[1]["role"] != "correction" {
		t.Fatalf("prompts = %v", got.Prompts)
	}
}

func TestDeliveredPromptsUnknownSession404AndNotWired501(t *testing.T) {
	h := promptsRouter(&fakeActivityLog{known: false}, fakePromptLog{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/sessions/none/delivered-prompts", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown session = %d", rec.Code)
	}
	h = promptsRouter(&fakeActivityLog{known: true}, nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/sessions/w1/delivered-prompts", nil))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("unwired = %d", rec.Code)
	}
}

func TestDeliveredPromptsEndpointServesTheReviewRoundOnlyWhenKnown(t *testing.T) {
	at := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	prompts := fakePromptLog{prompts: []domain.DeliveredPrompt{
		{ID: 1, Role: domain.PromptRoleCorrection, Origin: domain.PromptOriginReviewer, Text: "round two", CreatedAt: at, ReviewRound: 2},
		{ID: 2, Role: domain.PromptRoleCorrection, Origin: domain.PromptOriginReviewer, Text: "before rounds", CreatedAt: at},
		{ID: 3, Role: domain.PromptRoleCorrection, Origin: domain.PromptOriginOrchestrator, Text: "orchestrator", CreatedAt: at},
	}}
	h := promptsRouter(&fakeActivityLog{mode: domain.SessionModeTUI, known: true}, prompts)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/sessions/w1/delivered-prompts", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var got struct {
		Prompts []map[string]any `json:"prompts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Prompts) != 3 || got.Prompts[0]["reviewRound"] != float64(2) {
		t.Fatalf("prompts = %v", got.Prompts)
	}
	for _, p := range got.Prompts[1:] {
		if _, has := p["reviewRound"]; has {
			t.Fatalf("a prompt without a round carries one: %v", p)
		}
	}
}
