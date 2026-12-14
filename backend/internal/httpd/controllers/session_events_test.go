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

type fakeEventSource struct {
	files []domain.ToolCall
	runs  []domain.ReviewRun
	prs   []domain.PRFacts
}

func (f fakeEventSource) ListFileToolCalls(_ context.Context, _ domain.SessionID, before time.Time, limit int) ([]domain.ToolCall, error) {
	return f.files, nil
}
func (f fakeEventSource) ListReviewRunsBySession(context.Context, domain.SessionID) ([]domain.ReviewRun, error) {
	return f.runs, nil
}
func (f fakeEventSource) ListPRFactsForSession(context.Context, domain.SessionID) ([]domain.PRFacts, error) {
	return f.prs, nil
}

var evNow = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

func eventsRouter(log SessionActivityLog, prompts DeliveredPromptLog, src SessionEventSource) http.Handler {
	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) {
		(&SessionActivityController{Log: log, Prompts: prompts, Events: src, Now: func() time.Time { return evNow }}).Register(r)
	})
	return r
}

func getEvents(t *testing.T, h http.Handler, query string) (int, struct {
	ServerNow   time.Time        `json:"serverNow"`
	Events      []map[string]any `json:"events"`
	CurrentFile map[string]any   `json:"currentFile"`
}) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/sessions/w1/events"+query, nil))
	var out struct {
		ServerNow   time.Time        `json:"serverNow"`
		Events      []map[string]any `json:"events"`
		CurrentFile map[string]any   `json:"currentFile"`
	}
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}
	return rec.Code, out
}

func TestSessionEventsMergesEverySourceNewestFirst(t *testing.T) {
	code0 := 0
	end := func(d time.Duration) *time.Time { t := evNow.Add(d); return &t }
	log := &fakeActivityLog{mode: domain.SessionModeTUI, known: true, tui: []domain.ToolCall{
		{ID: "12", Kind: "command", Name: "Bash", Command: "go test", StartedAt: evNow.Add(-50 * time.Minute), EndedAt: end(-49 * time.Minute), ExitCode: &code0},
		{ID: "13", Kind: "skill", Name: "brainstorming", StartedAt: evNow.Add(-40 * time.Minute)},
		{ID: "14", Kind: "mcp", Name: "create_issue", MCPServer: "github", StartedAt: evNow.Add(-30 * time.Minute)},
	}}
	src := fakeEventSource{
		files: []domain.ToolCall{
			{ID: "5", Kind: "tool", Name: "Edit", FilePath: "src/a.go", StartedAt: evNow.Add(-20 * time.Minute), EndedAt: end(-20*time.Minute + time.Second)},
			{ID: "4", Kind: "tool", Name: "Read", FilePath: "src/b.go", StartedAt: evNow.Add(-25 * time.Minute), EndedAt: end(-25*time.Minute + time.Second)},
		},
		runs: []domain.ReviewRun{
			{ID: "r2", ReviewID: "rev", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictApproved, TargetSHA: "bbb", CreatedAt: evNow.Add(-5 * time.Minute)},
			{ID: "r1", ReviewID: "rev", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictChangesRequested, TargetSHA: "aaa", CreatedAt: evNow.Add(-15 * time.Minute)},
		},
		prs: []domain.PRFacts{{URL: "https://github.com/o/r/pull/7", Number: 7, CI: domain.CIPassing,
			StateChangedAt: evNow.Add(-45 * time.Minute), CIChangedAt: evNow.Add(-10 * time.Minute)}},
	}
	prompts := fakePromptLog{prompts: []domain.DeliveredPrompt{
		{ID: 1, Role: domain.PromptRoleSystem, Origin: domain.PromptOriginDelegient, Text: "rules", CreatedAt: evNow.Add(-60 * time.Minute)},
		{ID: 2, Role: domain.PromptRoleCorrection, Origin: domain.PromptOriginReviewer, Text: "fix it", CreatedAt: evNow.Add(-12 * time.Minute)},
	}}
	status, got := getEvents(t, eventsRouter(log, prompts, src), "")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	var types []string
	for _, e := range got.Events {
		types = append(types, e["type"].(string))
	}
	want := []string{"review", "pr_ci", "prompt", "review", "file_edit", "file_read", "mcp", "skill", "pr_state", "command", "prompt"}
	if len(types) != len(want) {
		t.Fatalf("types = %v, want %v", types, want)
	}
	for i := range want {
		if types[i] != want[i] {
			t.Fatalf("types = %v, want %v", types, want)
		}
	}
	byID := map[string]map[string]any{}
	for _, e := range got.Events {
		byID[e["id"].(string)] = e
	}
	if e := byID["file:5"]; e["path"] != "src/a.go" || e["type"] != "file_edit" {
		t.Fatalf("edit = %v", e)
	}
	if e := byID["review:r1"]; e["round"].(float64) != 1 || e["verdict"] != "changes_requested" || e["targetSha"] != "aaa" {
		t.Fatalf("round 1 = %v", e)
	}
	if e := byID["review:r2"]; e["round"].(float64) != 2 || e["verdict"] != "approved" {
		t.Fatalf("round 2 = %v", e)
	}
	if e := byID["prompt:2"]; e["origin"] != "reviewer" || e["role"] != "correction" {
		t.Fatalf("prompt = %v", e)
	}
	if e := byID["pr:7:ci"]; e["ci"] != "passing" || e["prNumber"].(float64) != 7 {
		t.Fatalf("ci = %v", e)
	}
	if e := byID["pr:7:state"]; e["prState"] != "open" {
		t.Fatalf("pr state = %v", e)
	}
	if e := byID["tool:12"]; e["command"] != "go test" || e["exitCode"].(float64) != 0 {
		t.Fatalf("command = %v", e)
	}
	if _, bodyLeak := byID["prompt:1"]["text"]; bodyLeak {
		t.Fatal("the timeline carries the prompt's role and origin, not its text; the text is served by delivered-prompts")
	}
	if got.CurrentFile != nil {
		t.Fatalf("the edit finished, so no file is being edited: %v", got.CurrentFile)
	}
}

func TestSessionEventsCurrentFileIsAnOpenRecentEdit(t *testing.T) {
	log := &fakeActivityLog{mode: domain.SessionModeTUI, known: true}
	open := fakeEventSource{files: []domain.ToolCall{
		{ID: "5", Kind: "tool", Name: "Edit", FilePath: "src/a.go", StartedAt: evNow.Add(-30 * time.Second)},
		{ID: "4", Kind: "tool", Name: "Read", FilePath: "src/b.go", StartedAt: evNow.Add(-60 * time.Second), EndedAt: &evNow},
	}}
	_, got := getEvents(t, eventsRouter(log, nil, open), "")
	if got.CurrentFile == nil || got.CurrentFile["path"] != "src/a.go" || got.CurrentFile["action"] != "edit" {
		t.Fatalf("current file = %v", got.CurrentFile)
	}

	stale := fakeEventSource{files: []domain.ToolCall{{ID: "5", Kind: "tool", Name: "Edit", FilePath: "src/a.go", StartedAt: evNow.Add(-2 * time.Hour)}}}
	if _, got = getEvents(t, eventsRouter(log, nil, stale), ""); got.CurrentFile != nil {
		t.Fatalf("an edit that never closed hours ago is not the current file: %v", got.CurrentFile)
	}
}

func TestSessionEventsLimitBeforeAndErrors(t *testing.T) {
	log := &fakeActivityLog{mode: domain.SessionModeTUI, known: true}
	src := fakeEventSource{files: []domain.ToolCall{
		{ID: "3", Kind: "tool", Name: "Read", FilePath: "c", StartedAt: evNow.Add(-1 * time.Minute)},
		{ID: "2", Kind: "tool", Name: "Read", FilePath: "b", StartedAt: evNow.Add(-2 * time.Minute)},
		{ID: "1", Kind: "tool", Name: "Read", FilePath: "a", StartedAt: evNow.Add(-3 * time.Minute)},
	}}
	h := eventsRouter(log, nil, src)
	if _, got := getEvents(t, h, "?limit=2"); len(got.Events) != 2 || got.Events[0]["id"] != "file:3" {
		t.Fatalf("limit: %v", got.Events)
	}
	before := evNow.Add(-90 * time.Second).Format(time.RFC3339Nano)
	if _, got := getEvents(t, h, "?before="+before); len(got.Events) != 2 || got.Events[0]["id"] != "file:2" {
		t.Fatalf("before: %v", got.Events)
	}
	for _, q := range []string{"?limit=0", "?limit=501", "?limit=x", "?before=yesterday"} {
		if status, _ := getEvents(t, h, q); status != http.StatusBadRequest {
			t.Fatalf("%s = %d, want 400", q, status)
		}
	}
	if status, _ := getEvents(t, eventsRouter(&fakeActivityLog{known: false}, nil, src), ""); status != http.StatusNotFound {
		t.Fatalf("unknown session = %d", status)
	}
	if status, _ := getEvents(t, eventsRouter(log, nil, nil), ""); status != http.StatusNotImplemented {
		t.Fatalf("unwired = %d", status)
	}
}

// A chat session's reads and edits come from its activities through the chat
// adapter, not from the terminal tool-call table (which a chat session never
// writes), and a read is a read whatever name the agent gave the tool.
func TestSessionEventsChatSessionListsItsFileCalls(t *testing.T) {
	log := &fakeActivityLog{mode: domain.SessionModeChat, known: true,
		chatFiles: []domain.ToolCall{
			{ID: "act-2", Kind: "edit", Name: "edit", FilePath: "src/a.go", StartedAt: evNow.Add(-2 * time.Minute)},
			{ID: "act-1", Kind: "read", Name: "read", FilePath: "src/b.go", StartedAt: evNow.Add(-3 * time.Minute)},
		}}
	src := fakeEventSource{files: []domain.ToolCall{{ID: "9", Kind: "tool", Name: "Edit", FilePath: "wrong-source", StartedAt: evNow.Add(-1 * time.Minute)}}}
	status, got := getEvents(t, eventsRouter(log, fakePromptLog{}, src), "")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	var types, paths []string
	for _, e := range got.Events {
		types = append(types, e["type"].(string))
		if p, ok := e["path"].(string); ok {
			paths = append(paths, p)
		}
	}
	if len(types) != 2 || types[0] != "file_edit" || types[1] != "file_read" || paths[0] != "src/a.go" || paths[1] != "src/b.go" {
		t.Fatalf("types = %v paths = %v", types, paths)
	}
}
