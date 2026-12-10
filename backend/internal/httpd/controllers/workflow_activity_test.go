package controllers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

type fakeActivityLog struct {
	mode      domain.SessionMode
	known     bool
	tui       []domain.ToolCall
	chat      []domain.ToolCall
	runs      []domain.ServerRun
	lastKind  string
	lastLimit int
	lastBeore time.Time
}

func (f *fakeActivityLog) SessionMode(context.Context, domain.SessionID) (domain.SessionMode, bool, error) {
	return f.mode, f.known, nil
}
func (f *fakeActivityLog) ListToolCalls(_ context.Context, _ domain.SessionID, kind string, before time.Time, limit int) ([]domain.ToolCall, error) {
	f.lastKind, f.lastLimit, f.lastBeore = kind, limit, before
	return f.tui, nil
}
func (f *fakeActivityLog) ListChatToolCalls(_ context.Context, _ domain.SessionID, kind string, before time.Time, limit int) ([]domain.ToolCall, error) {
	f.lastKind, f.lastLimit, f.lastBeore = kind, limit, before
	return f.chat, nil
}
func (f *fakeActivityLog) ListServerRuns(context.Context, domain.SessionID, int) ([]domain.ServerRun, error) {
	return f.runs, nil
}

func activityRouter(log SessionActivityLog) http.Handler {
	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) { (&SessionActivityController{Log: log}).Register(r) })
	return r
}

func getJSON(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestListToolCallsChatSessionUsesConversationActivities(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	end := now.Add(1500 * time.Millisecond)
	code := 0
	log := &fakeActivityLog{
		mode: domain.SessionModeChat, known: true,
		chat: []domain.ToolCall{{ID: "act-1", Kind: "command", Name: "command", Command: "ls", ExitCode: &code, StartedAt: now, EndedAt: &end}},
		tui:  []domain.ToolCall{{ID: "9", Kind: "skill", Name: "wrong-source", StartedAt: now}},
	}
	rec := getJSON(activityRouter(log), "/api/v1/sessions/s1/tool-calls?kind=command&limit=5&before=2026-12-09T13:00:00Z")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}
	var got ListSessionToolCallsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.ToolCalls) != 1 || got.ToolCalls[0].ID != "act-1" || got.ToolCalls[0].Command != "ls" {
		t.Fatalf("chat session must read conversation activities: %+v", got)
	}
	if d := got.ToolCalls[0].DurationMs; d == nil || *d != 1500 {
		t.Fatalf("duration = %v", d)
	}
	if log.lastKind != "command" || log.lastLimit != 5 || log.lastBeore.IsZero() {
		t.Fatalf("query not forwarded: %+v", log)
	}
	// A TUI session reads the recorded table.
	log.mode = domain.SessionModeTUI
	rec = getJSON(activityRouter(log), "/api/v1/sessions/s1/tool-calls")
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if len(got.ToolCalls) != 1 || got.ToolCalls[0].ID != "9" || log.lastLimit != defaultToolCallLimit {
		t.Fatalf("tui: %+v limit=%d", got, log.lastLimit)
	}
	if got.ToolCalls[0].EndedAt != nil || got.ToolCalls[0].DurationMs != nil {
		t.Fatalf("an open call has no end or duration: %+v", got.ToolCalls[0])
	}
}

func TestListToolCallsValidatesQuery(t *testing.T) {
	log := &fakeActivityLog{mode: domain.SessionModeTUI, known: true}
	for _, path := range []string{
		"/api/v1/sessions/s1/tool-calls?kind=file",
		"/api/v1/sessions/s1/tool-calls?limit=0",
		"/api/v1/sessions/s1/tool-calls?limit=500",
		"/api/v1/sessions/s1/tool-calls?before=yesterday",
	} {
		if rec := getJSON(activityRouter(log), path); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d", path, rec.Code)
		}
	}
	missing := &fakeActivityLog{known: false}
	if rec := getJSON(activityRouter(missing), "/api/v1/sessions/none/tool-calls"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown session: %d", rec.Code)
	}
	if rec := getJSON(activityRouter(nil), "/api/v1/sessions/s1/servers"); rec.Code != http.StatusNotImplemented {
		t.Errorf("unwired: %d", rec.Code)
	}
}

func TestListSessionServersRunningFlag(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	stopped := now.Add(time.Hour)
	log := &fakeActivityLog{known: true, mode: domain.SessionModeTUI, runs: []domain.ServerRun{
		{ID: 2, Port: 5173, URL: "http://127.0.0.1:5173", Command: "npm run dev", StartedAt: now.Add(2 * time.Hour)},
		{ID: 1, Port: 3000, StartedAt: now, StoppedAt: &stopped},
	}}
	rec := getJSON(activityRouter(log), "/api/v1/sessions/s1/servers")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var got struct {
		Servers []map[string]any `json:"servers"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if len(got.Servers) != 2 || got.Servers[0]["running"] != true || got.Servers[0]["stoppedAt"] != nil || got.Servers[1]["running"] != false || got.Servers[1]["stoppedAt"] == nil {
		t.Fatalf("servers = %v", got.Servers)
	}
	if _, present := got.Servers[0]["stoppedAt"]; !present {
		t.Fatal("a running server must carry stoppedAt:null")
	}
	empty := &fakeActivityLog{known: true}
	rec = getJSON(activityRouter(empty), "/api/v1/sessions/s1/servers")
	if !strings.Contains(rec.Body.String(), `"servers":[]`) {
		t.Fatalf("empty list must be [], got %s", rec.Body)
	}
}

type captureRecorder struct{ calls []domain.ToolCall }

func (c *captureRecorder) UpsertToolCall(_ context.Context, call domain.ToolCall) error {
	c.calls = append(c.calls, call)
	return nil
}

func TestRecordToolCallPreOpensAndPostCloses(t *testing.T) {
	rec := &captureRecorder{}
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	code := 2
	recordToolCall(context.Background(), rec, "s1", "pre-tool-use", "tu1", at, &SessionToolCallFacts{Kind: "command", Name: "Bash", Command: "make test"})
	recordToolCall(context.Background(), rec, "s1", "post-tool-use", "tu1", at.Add(time.Second), &SessionToolCallFacts{Kind: "command", Name: "Bash", Command: "make test", OutputExcerpt: "FAIL", ExitCode: &code, Failed: true})
	recordToolCall(context.Background(), rec, "s1", "post-tool-use", "", at, &SessionToolCallFacts{Kind: "command"})
	recordToolCall(context.Background(), rec, "s1", "post-tool-use", "tu9", at, &SessionToolCallFacts{Kind: "file"})
	recordToolCall(context.Background(), nil, "s1", "post-tool-use", "tu1", at, &SessionToolCallFacts{Kind: "command"})
	if len(rec.calls) != 2 {
		t.Fatalf("calls = %+v: calls without a tool use id or with an unknown kind must be dropped", rec.calls)
	}
	pre, post := rec.calls[0], rec.calls[1]
	if pre.EndedAt != nil || pre.Command != "make test" || !pre.StartedAt.Equal(at) {
		t.Fatalf("pre = %+v", pre)
	}
	if post.EndedAt == nil || !post.EndedAt.Equal(at.Add(time.Second)) || post.OutputExcerpt != "FAIL" || post.ExitCode == nil || !post.Failed {
		t.Fatalf("post = %+v", post)
	}
}

func TestRecordToolCallDropsCommandFieldsForNonCommands(t *testing.T) {
	rec := &captureRecorder{}
	recordToolCall(context.Background(), rec, "s1", "post-tool-use", "m1", time.Now(), &SessionToolCallFacts{
		Kind: "mcp", Name: "create_issue", MCPServer: "github", Command: "secret", OutputExcerpt: "secret",
	})
	if len(rec.calls) != 1 || rec.calls[0].Command != "" || rec.calls[0].OutputExcerpt != "" || rec.calls[0].MCPServer != "github" {
		t.Fatalf("calls = %+v", rec.calls)
	}
}

func TestToolCallResponseCategorizesOnlyCommands(t *testing.T) {
	cmd := toolCallResponse(domain.ToolCall{ID: "1", Kind: "command", Name: "Bash", Command: "cd backend && go test ./...", Summary: ""})
	if cmd.Category != "test" || cmd.Summary != "" {
		t.Fatalf("command = %+v: the category is a fixed word, the agent's own summary stays empty", cmd)
	}
	if unknown := toolCallResponse(domain.ToolCall{ID: "2", Kind: "command", Command: "./scripts/custom.sh"}); unknown.Category != "" {
		t.Fatalf("an unknown command has no category: %+v", unknown)
	}
	if skill := toolCallResponse(domain.ToolCall{ID: "3", Kind: "skill", Name: "go", Command: "go test"}); skill.Category != "" {
		t.Fatalf("only commands are categorized: %+v", skill)
	}
}

func TestRecordToolCallKeepsFilePathOnlyForFileTools(t *testing.T) {
	rec := &captureRecorder{}
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	recordToolCall(context.Background(), rec, "s1", "pre-tool-use", "e1", at, &SessionToolCallFacts{
		Kind: "tool", Name: "Edit", FilePath: "src/a.go", Command: "secret", OutputExcerpt: "secret",
	})
	recordToolCall(context.Background(), rec, "s1", "pre-tool-use", "e2", at, &SessionToolCallFacts{Kind: "tool", Name: "Edit"})
	recordToolCall(context.Background(), rec, "s1", "pre-tool-use", "m1", at, &SessionToolCallFacts{Kind: "mcp", Name: "t", MCPServer: "s", FilePath: "leak"})
	if len(rec.calls) != 2 {
		t.Fatalf("a file tool without a path must be dropped: %+v", rec.calls)
	}
	edit := rec.calls[0]
	if edit.Kind != "tool" || edit.Name != "Edit" || edit.FilePath != "src/a.go" || edit.Command != "" || edit.OutputExcerpt != "" || edit.EndedAt != nil {
		t.Fatalf("edit = %+v", edit)
	}
	if rec.calls[1].FilePath != "" {
		t.Fatalf("only file tools carry a path: %+v", rec.calls[1])
	}
}
