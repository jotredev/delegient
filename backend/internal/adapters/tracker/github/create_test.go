package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func newCreateTracker(t *testing.T, handler http.HandlerFunc) *Tracker {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	tr, err := New(Options{Token: StaticTokenSource("t"), BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

var createRepo = domain.TrackerRepo{Provider: domain.TrackerProviderGitHub, Native: "o/r"}

func TestCreateIssuePostsTitleAndBody(t *testing.T) {
	var sent map[string]any
	var path, method string
	tr := newCreateTracker(t, func(w http.ResponseWriter, r *http.Request) {
		path, method = r.URL.Path, r.Method
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &sent)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"number":7,"title":"T","state":"open","html_url":"https://github.com/o/r/issues/7"}`))
	})
	issue, err := tr.CreateIssue(context.Background(), createRepo, "T", "B")
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || path != "/repos/o/r/issues" || sent["title"] != "T" || sent["body"] != "B" {
		t.Fatalf("request = %s %s %v", method, path, sent)
	}
	if issue.ID.Native != "o/r#7" || issue.URL != "https://github.com/o/r/issues/7" {
		t.Fatalf("issue = %+v", issue)
	}
}

func TestCreateIssueSaysWhetherNothingWasCreated(t *testing.T) {
	for _, tc := range []struct {
		status     int
		notCreated bool
	}{{401, true}, {403, true}, {404, true}, {422, true}, {429, true}, {500, false}, {502, false}, {408, false}} {
		tr := newCreateTracker(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(`{"message":"no"}`))
		})
		_, err := tr.CreateIssue(context.Background(), createRepo, "T", "B")
		if err == nil || errors.Is(err, ports.ErrIssueNotCreated) != tc.notCreated {
			t.Fatalf("status %d: err = %v", tc.status, err)
		}
	}
}

func TestIssueClosedAsDuplicateIsNotCompleted(t *testing.T) {
	if got := mapStateFromGitHub("closed", "duplicate", nil); got != domain.IssueCancelled {
		t.Fatalf("state = %s", got)
	}
}
