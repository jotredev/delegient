package store

import (
	"context"
	"fmt"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// ListMCPUsageCalls returns the calls a session recorded, oldest first, with
// only the facts the MCP usage estimate reads: timing, kind, server and the
// response size. No command, path or output leaves the table.
func (s *Store) ListMCPUsageCalls(ctx context.Context, sessionID domain.SessionID) ([]domain.MCPCall, error) {
	rows, err := s.qr.ListSessionCallsForMCPUsage(ctx, string(sessionID))
	if err != nil {
		return nil, fmt.Errorf("list mcp usage calls for %s: %w", sessionID, err)
	}
	out := make([]domain.MCPCall, 0, len(rows))
	for _, r := range rows {
		call := domain.MCPCall{
			Kind: r.Kind, Server: r.McpServer, Failed: r.Failed != 0, StartedAt: r.StartedAt.UTC(),
			EndedAt: timePtr(r.EndedAt), InSubagent: r.InSubagent != 0,
		}
		if r.ResponseBytes.Valid {
			n := r.ResponseBytes.Int64
			call.ResponseBytes = &n
		}
		out = append(out, call)
	}
	return out, nil
}

// ListMCPUsageEvents returns a session's main-agent model responses, oldest
// first, with the token counts and costs the MCP usage estimate reads.
func (s *Store) ListMCPUsageEvents(ctx context.Context, sessionID domain.SessionID) ([]domain.MCPUsageEvent, error) {
	rows, err := s.qr.ListSessionMainUsageEvents(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list mcp usage events for %s: %w", sessionID, err)
	}
	out := make([]domain.MCPUsageEvent, 0, len(rows))
	for _, r := range rows {
		if !r.CreatedAt.Valid {
			continue
		}
		e := domain.MCPUsageEvent{At: r.CreatedAt.Time.UTC(), CacheWrite: r.CacheWriteTokens, ReportedByAgent: r.Reported != 0}
		e.UncachedInput = nullInt64Ptr(r.UncachedInputTokens)
		e.CacheRead = nullInt64Ptr(r.CacheReadTokens)
		e.Output = nullInt64Ptr(r.OutputTokens)
		e.InputCostNanos = nullInt64Ptr(r.InputCostNanos)
		e.CachedCostNanos = nullInt64Ptr(r.CachedInputCostNanos)
		out = append(out, e)
	}
	return out, nil
}
