package httpd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/config"
)

type powerCall struct {
	suspended bool
	at        time.Time
}

func postPower(t *testing.T, handler http.Handler, body, origin string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:1234/power", strings.NewReader(body))
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestPowerRouteForwardsSuspendAndResume(t *testing.T) {
	var calls []powerCall
	router := NewRouterWithControl(config.Config{}, discardLogger(), nil, APIDeps{}, ControlDeps{
		PowerChanged: func(_ context.Context, suspended bool, at time.Time) error {
			calls = append(calls, powerCall{suspended, at})
			return nil
		},
	})
	if rec := postPower(t, router, `{"state":"suspend","at":"2026-12-09T12:00:00Z"}`, ""); rec.Code != http.StatusAccepted {
		t.Fatalf("suspend = %d %s", rec.Code, rec.Body)
	}
	if rec := postPower(t, router, `{"state":"resume","suspendedAt":"2026-12-09T12:00:00Z"}`, ""); rec.Code != http.StatusAccepted {
		t.Fatalf("resume = %d %s", rec.Code, rec.Body)
	}
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	if len(calls) != 2 || !calls[0].suspended || !calls[0].at.Equal(at) || calls[1].suspended || !calls[1].at.Equal(at) {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestPowerRouteRejectsBrowsersAndBadBodies(t *testing.T) {
	called := false
	router := NewRouterWithControl(config.Config{}, discardLogger(), nil, APIDeps{}, ControlDeps{
		PowerChanged: func(context.Context, bool, time.Time) error { called = true; return nil },
	})
	if rec := postPower(t, router, `{"state":"suspend"}`, "http://evil.example"); rec.Code != http.StatusForbidden {
		t.Fatalf("an Origin-bearing request = %d, want 403", rec.Code)
	}
	for _, body := range []string{`{"state":"nap"}`, `not json`, `{"state":"resume","suspendedAt":"yesterday"}`} {
		if rec := postPower(t, router, body, ""); rec.Code != http.StatusBadRequest {
			t.Fatalf("%q = %d, want 400", body, rec.Code)
		}
	}
	if called {
		t.Fatal("nothing invalid may reach the hook")
	}
}

func TestPowerRouteIsBlockedOnLAN(t *testing.T) {
	if !isLANControlBlockedPath("/power") {
		t.Fatal("/power must not be reachable from the LAN listener")
	}
}
