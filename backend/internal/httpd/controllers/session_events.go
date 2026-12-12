package controllers

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apispec"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/envelope"
)

// SessionEventSource is what the merged session timeline reads beyond the tool
// call log and the delivered prompts.
type SessionEventSource interface {
	ListFileToolCalls(ctx context.Context, id domain.SessionID, before time.Time, limit int) ([]domain.ToolCall, error)
	ListReviewRunsBySession(ctx context.Context, id domain.SessionID) ([]domain.ReviewRun, error)
	ListPRFactsForSession(ctx context.Context, id domain.SessionID) ([]domain.PRFacts, error)
}

const (
	defaultEventLimit = 100
	maxEventLimit     = 500
	// currentFileWindow bounds how long an edit that never reported its end can
	// still count as the file being edited now.
	currentFileWindow = 10 * time.Minute
)

// ListSessionEventsQuery is the query string of GET
// /api/v1/sessions/{sessionId}/events.
type ListSessionEventsQuery struct {
	Limit  int    `query:"limit,omitempty" minimum:"1" maximum:"500" description:"Page size, default 100."`
	Before string `query:"before,omitempty" description:"RFC 3339 time: only events that happened before it. Pass the oldest at of the previous page."`
}

// SessionEventResponse is one entry of a session's timeline. Only the fields of
// its type are set.
type SessionEventResponse struct {
	ID      string     `json:"id" description:"Stable id: tool:<n>, file:<n>, prompt:<n>, review:<runId>, pr:<number>:state or pr:<number>:ci."`
	Type    string     `json:"type" enum:"command,skill,mcp,file_read,file_edit,prompt,review,pr_state,pr_ci"`
	At      time.Time  `json:"at"`
	EndedAt *time.Time `json:"endedAt,omitempty"`

	Name      string `json:"name,omitempty" description:"Tool, skill or MCP tool name."`
	MCPServer string `json:"mcpServer,omitempty"`
	Command   string `json:"command,omitempty"`
	ExitCode  *int   `json:"exitCode,omitempty"`
	Failed    bool   `json:"failed,omitempty"`
	Path      string `json:"path,omitempty" description:"File a read or edit touched."`

	Role   string `json:"role,omitempty" enum:",system,task,correction" description:"For a prompt: its role. The text is served by delivered-prompts."`
	Origin string `json:"origin,omitempty" description:"For a prompt: who caused it."`

	Round     int    `json:"round,omitempty" description:"For a review: its round, counted per reviewer."`
	Verdict   string `json:"verdict,omitempty"`
	Status    string `json:"status,omitempty"`
	TargetSHA string `json:"targetSha,omitempty"`

	PRNumber int    `json:"prNumber,omitempty"`
	PRURL    string `json:"prUrl,omitempty"`
	PRState  string `json:"prState,omitempty" enum:",draft,open,merged,closed"`
	CI       string `json:"ci,omitempty" enum:",unknown,pending,passing,failing"`
}

// CurrentFileResponse is the file an agent is editing right now.
type CurrentFileResponse struct {
	Path   string    `json:"path"`
	Action string    `json:"action" enum:"edit"`
	Since  time.Time `json:"since"`
}

// ListSessionEventsResponse is a session's merged timeline, newest first.
type ListSessionEventsResponse struct {
	ServerNow time.Time              `json:"serverNow"`
	Events    []SessionEventResponse `json:"events"`
	// CurrentFile is the file with an edit that started recently and has not
	// reported its end; null otherwise.
	CurrentFile *CurrentFileResponse `json:"currentFile"`
}

func (c *SessionActivityController) now() time.Time {
	if c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

func (c *SessionActivityController) events(w http.ResponseWriter, r *http.Request) {
	if c.Log == nil || c.Events == nil {
		apispec.NotImplemented(w, r, "GET", "/api/v1/sessions/{sessionId}/events")
		return
	}
	q := r.URL.Query()
	limit := defaultEventLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxEventLimit {
			envelope.WriteAPIError(w, r, http.StatusBadRequest, "bad_request", "INVALID_QUERY", "limit must be between 1 and 500", nil)
			return
		}
		limit = n
	}
	var before time.Time
	if v := q.Get("before"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			envelope.WriteAPIError(w, r, http.StatusBadRequest, "bad_request", "INVALID_QUERY", "before must be an RFC 3339 time", nil)
			return
		}
		before = t
	}
	id := domain.SessionID(chi.URLParam(r, "sessionId"))
	ctx := r.Context()
	mode, found, err := c.Log.SessionMode(ctx, id)
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	if !found {
		envelope.WriteAPIError(w, r, http.StatusNotFound, "not_found", "SESSION_NOT_FOUND", "Unknown session", nil)
		return
	}

	var events []SessionEventResponse
	var calls []domain.ToolCall
	if mode == domain.SessionModeChat {
		calls, err = c.Log.ListChatToolCalls(ctx, id, "", before, limit)
	} else {
		calls, err = c.Log.ListToolCalls(ctx, id, "", before, limit)
	}
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	for _, call := range calls {
		events = append(events, toolCallEvent(call))
	}
	var files []domain.ToolCall
	if mode == domain.SessionModeChat {
		files, err = c.Log.ListChatFileToolCalls(ctx, id, before, limit)
	} else {
		files, err = c.Events.ListFileToolCalls(ctx, id, before, limit)
	}
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	for _, call := range files {
		events = append(events, fileCallEvent(call))
	}
	if c.Prompts != nil {
		prompts, err := c.Prompts.ListDeliveredPrompts(ctx, id)
		if err != nil {
			envelope.WriteError(w, r, err)
			return
		}
		for _, p := range prompts {
			events = append(events, SessionEventResponse{
				ID: "prompt:" + strconv.FormatInt(p.ID, 10), Type: "prompt", At: p.CreatedAt, Role: string(p.Role), Origin: string(p.Origin),
			})
		}
	}
	runs, err := c.Events.ListReviewRunsBySession(ctx, id)
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	events = append(events, reviewEvents(runs)...)
	prs, err := c.Events.ListPRFactsForSession(ctx, id)
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	for _, pr := range prs {
		events = append(events, prEvents(pr)...)
	}

	now := c.now()
	out := ListSessionEventsResponse{ServerNow: now, Events: []SessionEventResponse{}, CurrentFile: currentFile(files, now)}
	for _, e := range events {
		if !before.IsZero() && !e.At.Before(before) {
			continue
		}
		out.Events = append(out.Events, e)
	}
	sort.SliceStable(out.Events, func(i, j int) bool {
		if !out.Events[i].At.Equal(out.Events[j].At) {
			return out.Events[i].At.After(out.Events[j].At)
		}
		return out.Events[i].ID > out.Events[j].ID
	})
	if len(out.Events) > limit {
		out.Events = out.Events[:limit]
	}
	envelope.WriteJSON(w, http.StatusOK, out)
}

func toolCallEvent(c domain.ToolCall) SessionEventResponse {
	return SessionEventResponse{
		ID: "tool:" + c.ID, Type: c.Kind, At: c.StartedAt, EndedAt: c.EndedAt, Name: c.Name, MCPServer: c.MCPServer,
		Command: c.Command, ExitCode: c.ExitCode, Failed: c.Failed,
	}
}

func fileCallEvent(c domain.ToolCall) SessionEventResponse {
	typ := "file_edit"
	if c.Name == "Read" || c.Kind == domain.ToolCallRead {
		typ = "file_read"
	}
	return SessionEventResponse{
		ID: "file:" + c.ID, Type: typ, At: c.StartedAt, EndedAt: c.EndedAt, Name: c.Name, Path: c.FilePath, Failed: c.Failed,
	}
}

// reviewEvents lists review passes with their round numbers, counted per
// reviewer from the oldest.
func reviewEvents(runs []domain.ReviewRun) []SessionEventResponse {
	ordered := append([]domain.ReviewRun(nil), runs...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].CreatedAt.Before(ordered[j].CreatedAt) })
	rounds := map[string]int{}
	out := make([]SessionEventResponse, 0, len(ordered))
	for _, run := range ordered {
		rounds[run.ReviewID]++
		out = append(out, SessionEventResponse{
			ID: "review:" + run.ID, Type: "review", At: run.CreatedAt, Round: rounds[run.ReviewID], Verdict: string(run.Verdict),
			Status: string(run.Status), TargetSHA: run.TargetSHA, PRURL: run.PRURL,
		})
	}
	return out
}

func prEvents(pr domain.PRFacts) []SessionEventResponse {
	var out []SessionEventResponse
	prefix := "pr:" + strconv.Itoa(pr.Number)
	if !pr.StateChangedAt.IsZero() {
		state := "open"
		switch {
		case pr.Merged:
			state = "merged"
		case pr.Closed:
			state = "closed"
		case pr.Draft:
			state = "draft"
		}
		out = append(out, SessionEventResponse{ID: prefix + ":state", Type: "pr_state", At: pr.StateChangedAt, PRNumber: pr.Number, PRURL: pr.URL, PRState: state})
	}
	if !pr.CIChangedAt.IsZero() {
		out = append(out, SessionEventResponse{ID: prefix + ":ci", Type: "pr_ci", At: pr.CIChangedAt, PRNumber: pr.Number, PRURL: pr.URL, CI: string(pr.CI)})
	}
	return out
}

// currentFile is the newest file call when it is an edit that started within
// currentFileWindow and has not ended. calls are newest first.
func currentFile(calls []domain.ToolCall, now time.Time) *CurrentFileResponse {
	if len(calls) == 0 {
		return nil
	}
	c := calls[0]
	if c.Name == "Read" || c.Kind == domain.ToolCallRead || c.EndedAt != nil || c.FilePath == "" || now.Sub(c.StartedAt) > currentFileWindow {
		return nil
	}
	return &CurrentFileResponse{Path: c.FilePath, Action: "edit", Since: c.StartedAt}
}
