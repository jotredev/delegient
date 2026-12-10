package usage

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// ToolCallSink stores the tool calls a transcript reports. The store's
// UpsertToolCall is idempotent per (session, call id), which is what makes a
// transcript read twice, or a hook and a transcript reporting one call, safe.
type ToolCallSink interface {
	UpsertToolCall(ctx context.Context, call domain.ToolCall) error
}

// recordToolCalls stores the events of one parsed chunk against the session the
// source is bound to. Recording is best effort: a failure is logged and never
// holds back usage ingestion.
func (i *Ingestor) recordToolCalls(ctx context.Context, session domain.SessionID, events []domain.ToolEvent) {
	if i.toolCalls == nil || session == "" || len(events) == 0 {
		return
	}
	for _, event := range events {
		call, ok := toolCallOfEvent(session, event, i.now().UTC())
		if !ok {
			continue
		}
		if err := i.toolCalls.UpsertToolCall(ctx, call); err != nil {
			slog.Default().Warn("record transcript tool call failed", "session", session, "tool", call.ToolUseID, "err", err)
		}
	}
}

// toolCallOfEvent turns a transcript ToolEvent into the row the tool-call table
// stores. Only what the contract allows is copied: names, a command's text and
// output excerpt, paths, times, status and a response size.
func toolCallOfEvent(session domain.SessionID, e domain.ToolEvent, received time.Time) (domain.ToolCall, bool) {
	id := strings.TrimSpace(e.ID)
	if id == "" || session == "" {
		return domain.ToolCall{}, false
	}
	clean := func(s string, limit int) string {
		s = domain.SanitizeControlChars(strings.TrimSpace(s))
		if len(s) > limit {
			s = s[:limit]
		}
		return strings.ToValidUTF8(s, "")
	}
	call := domain.ToolCall{
		SessionID: session, ToolUseID: clean(id, 256), Kind: e.Kind, Name: clean(e.DisplayName(), 256),
		MCPServer: clean(e.MCPServer, 256), MCPTool: clean(e.MCPTool, 256), ToolName: clean(e.ToolName, 256),
		Summary: clean(e.Summary, 512), Failed: e.Failed(), ExitCode: e.ExitCode,
		Harness: e.Harness, Source: string(e.Source), Status: string(e.Status), TimeOrigin: string(e.TimeOrigin),
		InSubagent: e.Subagent,
	}
	switch e.Kind {
	case domain.ToolCallCommand, domain.ToolCallMCP, domain.ToolCallSearch, domain.ToolCallWeb, domain.ToolCallSubagent,
		domain.ToolCallSkill, domain.ToolCallOther:
	case domain.ToolCallRead, domain.ToolCallEdit:
		call.FilePath = clean(e.FilePath(), 4096)
		if call.FilePath == "" {
			return domain.ToolCall{}, false
		}
	default:
		return domain.ToolCall{}, false
	}
	call.StartedAt = received
	if e.StartedAt != nil && !e.StartedAt.IsZero() {
		call.StartedAt = e.StartedAt.UTC()
	}
	if e.EndedAt != nil && !e.EndedAt.IsZero() {
		ended := e.EndedAt.UTC()
		call.EndedAt = &ended
	}
	if call.EndedAt == nil && e.Status != domain.ToolStatusRunning {
		call.EndedAt = &call.StartedAt
	}
	if e.Kind == domain.ToolCallMCP && e.ResponseBytes != nil && *e.ResponseBytes >= 0 {
		call.ResponseBytes = e.ResponseBytes
	}
	if e.Kind == domain.ToolCallCommand {
		call.Command = domain.CapToolCallCommand(strings.ToValidUTF8(e.Command, ""))
		call.OutputExcerpt = domain.ExcerptHeadTail(strings.ToValidUTF8(e.OutputExcerpt, ""), domain.MaxToolCallOutputBytes)
	}
	return call, true
}
