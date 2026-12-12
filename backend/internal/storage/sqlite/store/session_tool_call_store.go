package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/gen"
	"github.com/aoagents/agent-orchestrator/backend/internal/toolevents"
)

// UpsertToolCall records one tool call. A PreToolUse hook opens the row; the
// PostToolUse hook of the same tool_use_id merges its output, exit code and end
// time into it. A post that arrives first still creates the row.
func (s *Store) UpsertToolCall(ctx context.Context, c domain.ToolCall) error {
	if c.ToolUseID == "" || c.SessionID == "" {
		return fmt.Errorf("upsert tool call: session and tool use id are required")
	}
	c.Command = domain.CapToolCallCommand(c.Command)
	c.OutputExcerpt = domain.ExcerptHeadTail(c.OutputExcerpt, domain.MaxToolCallOutputBytes)
	var exit sql.NullInt64
	if c.ExitCode != nil {
		exit = sql.NullInt64{Int64: int64(*c.ExitCode), Valid: true}
	}
	failed := int64(0)
	if c.Failed {
		failed = 1
	}
	started := c.StartedAt
	if started.IsZero() && c.EndedAt != nil {
		started = *c.EndedAt
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.qw.UpsertSessionToolCall(ctx, gen.UpsertSessionToolCallParams{
		SessionID: string(c.SessionID), ToolUseID: c.ToolUseID, Kind: c.Kind, Name: c.Name, McpServer: c.MCPServer,
		Summary: c.Summary, Command: c.Command, OutputExcerpt: c.OutputExcerpt, ExitCode: exit, Failed: failed,
		StartedAt: started.UTC(), EndedAt: wfNullTime(c.EndedAt), FilePath: c.FilePath,
		ResponseBytes: nullInt(c.ResponseBytes), InSubagent: boolInt(c.InSubagent),
		Harness: nullString(string(c.Harness)), Source: nullString(c.Source), ToolName: nullString(c.ToolName),
		McpTool: nullString(c.MCPTool), Status: nullString(c.Status), TimeOrigin: nullString(c.TimeOrigin),
	}); err != nil {
		return fmt.Errorf("upsert tool call %s/%s: %w", c.SessionID, c.ToolUseID, err)
	}
	return nil
}

// ListToolCalls returns a session's recorded tool calls, newest first. kind ""
// lists every kind; a non-zero before keeps only calls that started earlier.
func (s *Store) ListToolCalls(ctx context.Context, sessionID domain.SessionID, kind string, before time.Time, limit int) ([]domain.ToolCall, error) {
	useBefore := int64(0)
	if !before.IsZero() {
		useBefore = 1
	}
	rows, err := s.qr.ListSessionToolCalls(ctx, gen.ListSessionToolCallsParams{
		SessionID: string(sessionID), Kind: kind, UseBefore: useBefore, Before: before.UTC(), RowLimit: int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list tool calls for %s: %w", sessionID, err)
	}
	out := make([]domain.ToolCall, 0, len(rows))
	for _, r := range rows {
		out = append(out, toolCallFromRow(r.ID, r.SessionID, r.ToolUseID, r.Kind, r.Name, r.McpServer, r.Summary, r.Command, r.OutputExcerpt,
			r.ExitCode, r.Failed, r.StartedAt, r.EndedAt, r.FilePath))
	}
	return out, nil
}

// ListFileToolCalls returns a session's recorded file reads and edits, newest
// first. A non-zero before keeps only calls that started earlier.
func (s *Store) ListFileToolCalls(ctx context.Context, sessionID domain.SessionID, before time.Time, limit int) ([]domain.ToolCall, error) {
	useBefore := int64(0)
	if !before.IsZero() {
		useBefore = 1
	}
	rows, err := s.qr.ListSessionFileCalls(ctx, gen.ListSessionFileCallsParams{
		SessionID: string(sessionID), UseBefore: useBefore, Before: before.UTC(), RowLimit: int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list file tool calls for %s: %w", sessionID, err)
	}
	out := make([]domain.ToolCall, 0, len(rows))
	for _, r := range rows {
		out = append(out, toolCallFromRow(r.ID, r.SessionID, r.ToolUseID, r.Kind, r.Name, r.McpServer, r.Summary, r.Command, r.OutputExcerpt,
			r.ExitCode, r.Failed, r.StartedAt, r.EndedAt, r.FilePath))
	}
	return out, nil
}

func toolCallFromRow(id int64, sessionID, toolUseID, kind, name, mcpServer, summary, command, output string,
	exit sql.NullInt64, failed int64, started time.Time, ended sql.NullTime, filePath string) domain.ToolCall {
	call := domain.ToolCall{
		ID: strconv.FormatInt(id, 10), SessionID: domain.SessionID(sessionID), ToolUseID: toolUseID, Kind: kind,
		Name: name, MCPServer: mcpServer, Summary: summary, Command: command, OutputExcerpt: output, FilePath: filePath,
		Failed: failed != 0, StartedAt: started.UTC(), EndedAt: timePtr(ended),
	}
	if exit.Valid {
		code := int(exit.Int64)
		call.ExitCode = &code
	}
	return call
}

// chatToolEvents is the registry whose chat adapters turn a chat session's
// activities into tool events, the same contract the terminal adapters write.
var chatToolEvents = toolevents.Default()

const (
	// chatActivityScanMin is how many activities a chat query reads at first;
	// most are not the kind the caller asked for (reads outnumber MCP calls), so
	// the scan widens until the page is full or the activities run out.
	chatActivityScanMin = 200
	chatActivityScanMax = 20000
)

// ListChatToolCalls returns a chat-mode session's command, MCP and skill calls,
// read-only, newest first. Each stored activity goes through the harness's chat
// adapter, so a call has the kind the protocol gave it: an ACP read, search or
// fetch is no longer an MCP call. kind "" lists commands, skills and MCP calls
// like ListToolCalls.
func (s *Store) ListChatToolCalls(ctx context.Context, sessionID domain.SessionID, kind string, before time.Time, limit int) ([]domain.ToolCall, error) {
	return s.listChatCalls(ctx, sessionID, false, before, limit, func(c domain.ToolCall) bool {
		if kind == "" {
			return c.Kind == domain.ToolCallCommand || c.Kind == domain.ToolCallSkill || c.Kind == domain.ToolCallMCP
		}
		return c.Kind == kind
	})
}

// ListChatFileToolCalls returns a chat-mode session's file reads and edits,
// newest first, the chat counterpart of ListFileToolCalls. Only paths leave the
// activities, never a patch or a file's text.
func (s *Store) ListChatFileToolCalls(ctx context.Context, sessionID domain.SessionID, before time.Time, limit int) ([]domain.ToolCall, error) {
	return s.listChatCalls(ctx, sessionID, true, before, limit, func(c domain.ToolCall) bool {
		return (c.Kind == domain.ToolCallRead || c.Kind == domain.ToolCallEdit) && c.FilePath != ""
	})
}

func (s *Store) listChatCalls(ctx context.Context, sessionID domain.SessionID, files bool, before time.Time, limit int, keep func(domain.ToolCall) bool) ([]domain.ToolCall, error) {
	if limit <= 0 {
		return []domain.ToolCall{}, nil
	}
	useBefore := int64(0)
	if !before.IsZero() {
		useBefore = 1
	}
	includeFiles := int64(0)
	if files {
		includeFiles = 1
	}
	out := []domain.ToolCall{}
	for scan := max(limit*4, chatActivityScanMin); ; scan *= 4 {
		rows, err := s.qr.ListChatToolCallActivities(ctx, gen.ListChatToolCallActivitiesParams{
			SessionID: sessionID, IncludeFiles: includeFiles, UseBefore: useBefore, Before: before.UTC(), RowLimit: int64(scan),
		})
		if err != nil {
			return nil, fmt.Errorf("list chat tool calls for %s: %w", sessionID, err)
		}
		out = out[:0]
		for _, r := range rows {
			for _, call := range chatToolCallsOfRow(sessionID, r) {
				if keep(call) {
					out = append(out, call)
				}
			}
			if len(out) >= limit {
				return out[:limit], nil
			}
		}
		if len(rows) < scan || scan >= chatActivityScanMax {
			return out, nil
		}
	}
}

// chatToolCallsOfRow turns one stored activity into its tool calls through the
// chat adapter of the session's harness. Only what the contract allows reaches
// the call: names, a command's text and output excerpt, paths, status, times
// and a response size. The summary the driver wrote is kept for commands and
// MCP calls, as the API always showed it.
func chatToolCallsOfRow(sessionID domain.SessionID, r gen.ListChatToolCallActivitiesRow) []domain.ToolCall {
	events := chatToolEvents.Extract(r.Harness, toolevents.ChatInput(toolevents.ChatActivity{
		ID: r.ID, Kind: string(r.Kind), Status: string(r.Status), Detail: json.RawMessage(r.DetailJson),
		CommandOutput: r.CommandOutput, StartedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}, r.WorkspacePath))
	out := make([]domain.ToolCall, 0, len(events))
	for _, e := range events {
		call := domain.ToolCall{
			ID: e.ID, SessionID: sessionID, ToolUseID: e.ID, Kind: e.Kind, Name: e.DisplayName(), MCPServer: e.MCPServer,
			Command: domain.CapToolCallCommand(e.Command), OutputExcerpt: domain.ExcerptHeadTail(e.OutputExcerpt, domain.MaxToolCallOutputBytes),
			ExitCode: e.ExitCode, Failed: e.Failed(), ResponseBytes: e.ResponseBytes, InSubagent: e.Subagent,
			FilePath: e.FilePath(), StartedAt: r.CreatedAt.UTC(),
			Harness: e.Harness, Source: string(e.Source), ToolName: e.ToolName, MCPTool: e.MCPTool,
			Status: string(e.Status), TimeOrigin: string(e.TimeOrigin),
		}
		if e.StartedAt != nil {
			call.StartedAt = e.StartedAt.UTC()
		}
		if e.EndedAt != nil {
			ended := e.EndedAt.UTC()
			call.EndedAt = &ended
		}
		if e.Kind == domain.ToolCallCommand || e.Kind == domain.ToolCallMCP {
			call.Summary = r.Summary
		}
		out = append(out, call)
	}
	return out
}
