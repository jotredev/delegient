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

// ListChatToolCalls maps a chat-mode session's command and MCP activities onto
// tool calls, read-only, newest first. Skills are not observable in chat mode.
func (s *Store) ListChatToolCalls(ctx context.Context, sessionID domain.SessionID, kind string, before time.Time, limit int) ([]domain.ToolCall, error) {
	if kind == domain.ToolCallSkill {
		return []domain.ToolCall{}, nil
	}
	useBefore := int64(0)
	if !before.IsZero() {
		useBefore = 1
	}
	id := sessionID
	rows, err := s.qr.ListChatToolCallActivities(ctx, gen.ListChatToolCallActivitiesParams{
		SessionID: &id, UseBefore: useBefore, Before: before.UTC(), RowLimit: int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list chat tool calls for %s: %w", sessionID, err)
	}
	out := make([]domain.ToolCall, 0, len(rows))
	for _, r := range rows {
		call := domain.ToolCall{
			ID: r.ID, SessionID: sessionID, ToolUseID: r.ID, Summary: r.Summary, StartedAt: r.CreatedAt.UTC(),
			Failed: r.Status == domain.ActivityStatusFailed,
		}
		if r.Status != domain.ActivityStatusRunning {
			ended := r.UpdatedAt.UTC()
			call.EndedAt = &ended
		}
		var detail struct {
			Command  string `json:"command"`
			Output   string `json:"output"`
			ExitCode *int   `json:"exitCode"`
			Server   string `json:"server"`
			ToolName string `json:"toolName"`
		}
		if r.DetailJson != "" {
			_ = json.Unmarshal([]byte(r.DetailJson), &detail)
		}
		switch r.Kind {
		case domain.ActivityKindCommand:
			call.Kind, call.Name, call.Command, call.ExitCode = domain.ToolCallCommand, "command", detail.Command, detail.ExitCode
			output := r.CommandOutput
			if output == "" {
				output = detail.Output
			}
			call.OutputExcerpt = output
		case domain.ActivityKindMCPTool:
			call.Kind, call.Name, call.MCPServer = domain.ToolCallMCP, detail.ToolName, detail.Server
		}
		if kind != "" && call.Kind != kind {
			continue
		}
		call.Command = domain.CapToolCallCommand(call.Command)
		call.OutputExcerpt = domain.ExcerptHeadTail(call.OutputExcerpt, domain.MaxToolCallOutputBytes)
		out = append(out, call)
	}
	return out, nil
}
