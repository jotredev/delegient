package controllers

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apispec"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/envelope"
)

// ToolCallRecorder stores the commands, skills and MCP calls a tool-use hook
// reports.
type ToolCallRecorder interface {
	UpsertToolCall(ctx context.Context, call domain.ToolCall) error
}

// SessionActivityLog serves a session's recorded tool calls and servers.
type SessionActivityLog interface {
	// SessionMode reports how the session talks to its agent ("chat" or "tui"),
	// or found=false for an unknown session.
	SessionMode(ctx context.Context, id domain.SessionID) (mode domain.SessionMode, found bool, err error)
	ListToolCalls(ctx context.Context, id domain.SessionID, kind string, before time.Time, limit int) ([]domain.ToolCall, error)
	ListChatToolCalls(ctx context.Context, id domain.SessionID, kind string, before time.Time, limit int) ([]domain.ToolCall, error)
	ListServerRuns(ctx context.Context, id domain.SessionID, limit int) ([]domain.ServerRun, error)
}

// SessionActivityController serves GET /sessions/{sessionId}/tool-calls and
// /servers.
type SessionActivityController struct {
	Log SessionActivityLog
	// Prompts serves GET /sessions/{sessionId}/delivered-prompts; nil refuses it.
	Prompts DeliveredPromptLog
	// Events serves GET /sessions/{sessionId}/events; nil refuses it.
	Events SessionEventSource
	// MCPUsage serves GET /sessions/{sessionId}/mcp-usage; nil refuses it.
	MCPUsage MCPUsageSource
	// Now is the clock; nil uses the system clock.
	Now func() time.Time
}

// Register mounts the routes on r.
func (c *SessionActivityController) Register(r chi.Router) {
	r.Get("/sessions/{sessionId}/tool-calls", c.toolCalls)
	r.Get("/sessions/{sessionId}/servers", c.servers)
	r.Get("/sessions/{sessionId}/delivered-prompts", c.deliveredPrompts)
	r.Get("/sessions/{sessionId}/events", c.events)
	r.Get("/sessions/{sessionId}/mcp-usage", c.mcpUsage)
}

const (
	defaultToolCallLimit = 50
	maxToolCallLimit     = 200
)

func (c *SessionActivityController) toolCalls(w http.ResponseWriter, r *http.Request) {
	if c.Log == nil {
		apispec.NotImplemented(w, r, "GET", "/api/v1/sessions/{sessionId}/tool-calls")
		return
	}
	q := r.URL.Query()
	kind := q.Get("kind")
	switch kind {
	case "", domain.ToolCallCommand, domain.ToolCallSkill, domain.ToolCallMCP:
	default:
		envelope.WriteAPIError(w, r, http.StatusBadRequest, "bad_request", "INVALID_QUERY", "kind must be command, skill or mcp", nil)
		return
	}
	limit := defaultToolCallLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxToolCallLimit {
			envelope.WriteAPIError(w, r, http.StatusBadRequest, "bad_request", "INVALID_QUERY", "limit must be between 1 and 200", nil)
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
	mode, found, err := c.Log.SessionMode(r.Context(), id)
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	if !found {
		envelope.WriteAPIError(w, r, http.StatusNotFound, "not_found", "SESSION_NOT_FOUND", "Unknown session", nil)
		return
	}
	var calls []domain.ToolCall
	if mode == domain.SessionModeChat {
		calls, err = c.Log.ListChatToolCalls(r.Context(), id, kind, before, limit)
	} else {
		calls, err = c.Log.ListToolCalls(r.Context(), id, kind, before, limit)
	}
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	out := make([]ToolCallResponse, 0, len(calls))
	for _, call := range calls {
		out = append(out, toolCallResponse(call))
	}
	envelope.WriteJSON(w, http.StatusOK, ListSessionToolCallsResponse{ToolCalls: out})
}

func toolCallResponse(c domain.ToolCall) ToolCallResponse {
	resp := ToolCallResponse{
		ID: c.ID, Kind: c.Kind, Name: c.Name, MCPServer: c.MCPServer, Summary: c.Summary, Command: c.Command,
		Output: c.OutputExcerpt, OutputTruncated: strings.Contains(c.OutputExcerpt, "[output truncated]"),
		ExitCode: c.ExitCode, Failed: c.Failed, StartedAt: c.StartedAt, EndedAt: c.EndedAt,
	}
	if c.Kind == domain.ToolCallCommand {
		resp.Category = domain.ClassifyCommand(c.Command)
	}
	if c.EndedAt != nil {
		d := c.EndedAt.Sub(c.StartedAt).Milliseconds()
		if d < 0 {
			d = 0
		}
		resp.DurationMs = &d
	}
	return resp
}

func (c *SessionActivityController) servers(w http.ResponseWriter, r *http.Request) {
	if c.Log == nil {
		apispec.NotImplemented(w, r, "GET", "/api/v1/sessions/{sessionId}/servers")
		return
	}
	id := domain.SessionID(chi.URLParam(r, "sessionId"))
	if _, found, err := c.Log.SessionMode(r.Context(), id); err != nil {
		envelope.WriteError(w, r, err)
		return
	} else if !found {
		envelope.WriteAPIError(w, r, http.StatusNotFound, "not_found", "SESSION_NOT_FOUND", "Unknown session", nil)
		return
	}
	runs, err := c.Log.ListServerRuns(r.Context(), id, 100)
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	out := make([]SessionServerResponse, 0, len(runs))
	for _, run := range runs {
		out = append(out, SessionServerResponse{
			ID: run.ID, Port: run.Port, URL: run.URL, Command: run.Command, Running: run.StoppedAt == nil,
			StartedAt: run.StartedAt, StoppedAt: run.StoppedAt,
		})
	}
	envelope.WriteJSON(w, http.StatusOK, ListSessionServersResponse{Servers: out})
}

// recordToolCall stores a tool call a hook reported. Failures are logged, never
// returned: recording must not fail the activity signal that carried it.
func recordToolCall(ctx context.Context, rec ToolCallRecorder, session domain.SessionID, event, toolUseID string, observedAt time.Time, f *SessionToolCallFacts) {
	if rec == nil || f == nil || toolUseID == "" {
		return
	}
	switch f.Kind {
	case domain.ToolCallCommand, domain.ToolCallSkill, domain.ToolCallMCP:
	case domain.ToolCallTool:
		if strings.TrimSpace(f.FilePath) == "" {
			return
		}
	default:
		return
	}
	at := observedAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	clean := func(s string, limit int) string {
		s = domain.SanitizeControlChars(strings.TrimSpace(s))
		if len(s) > limit {
			s = s[:limit]
		}
		return strings.ToValidUTF8(s, "")
	}
	call := domain.ToolCall{
		SessionID: session, ToolUseID: toolUseID, Kind: f.Kind, Name: clean(f.Name, 256), MCPServer: clean(f.MCPServer, 256),
		Summary: clean(f.Summary, 512), Failed: f.Failed, ExitCode: f.ExitCode, StartedAt: at,
	}
	if f.Kind == domain.ToolCallMCP {
		// Only the size of an MCP response is kept, never its content.
		if f.ResponseBytes != nil && *f.ResponseBytes >= 0 {
			call.ResponseBytes = f.ResponseBytes
		}
		call.InSubagent = f.Subagent
	}
	if f.Kind == domain.ToolCallTool {
		call.FilePath = clean(f.FilePath, 4096)
	}
	if f.Kind == domain.ToolCallCommand {
		call.Command = domain.CapToolCallCommand(strings.ToValidUTF8(f.Command, ""))
		call.OutputExcerpt = domain.ExcerptHeadTail(strings.ToValidUTF8(f.OutputExcerpt, ""), domain.MaxToolCallOutputBytes)
	}
	if event != "pre-tool-use" {
		call.EndedAt = &at
	}
	if err := rec.UpsertToolCall(ctx, call); err != nil {
		slog.Default().Warn("record tool call failed", "session", session, "tool", toolUseID, "err", err)
	}
}
