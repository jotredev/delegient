package mcpusage

import (
	"context"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Source reads the recorded facts the estimate is built from.
type Source interface {
	ListMCPUsageCalls(ctx context.Context, id domain.SessionID) ([]domain.MCPCall, error)
	ListMCPUsageEvents(ctx context.Context, id domain.SessionID) ([]domain.MCPUsageEvent, error)
	ListChatToolCalls(ctx context.Context, id domain.SessionID, kind string, before time.Time, limit int) ([]domain.ToolCall, error)
}

// Service serves the approximate per-MCP use of a session.
type Service struct{ Source Source }

// chatCallLimit bounds how many chat-mode MCP activities are counted.
const chatCallLimit = 10000

// MCPUsage returns the approximate use of every MCP server a session called.
// A chat-mode session is read through the chat adapter, so only calls the
// protocol names as MCP count. Its response sizes are the driver's own (Claude's
// ACP adapter and the Codex app-server measure them); a call without one counts
// as a use but not as tokens. A chat session has no per-response usage here, so
// the sizes are converted to tokens by size alone: an estimate, never measured.
func (s *Service) MCPUsage(ctx context.Context, id domain.SessionID, mode domain.SessionMode) ([]domain.MCPServerUsage, error) {
	if mode == domain.SessionModeChat {
		chat, err := s.Source.ListChatToolCalls(ctx, id, domain.ToolCallMCP, time.Time{}, chatCallLimit)
		if err != nil {
			return nil, err
		}
		calls := make([]domain.MCPCall, 0, len(chat))
		for _, c := range chat {
			calls = append(calls, domain.MCPCall{
				Kind: domain.ToolCallMCP, Server: c.MCPServer, Failed: c.Failed, StartedAt: c.StartedAt, EndedAt: c.EndedAt,
				ResponseBytes: c.ResponseBytes, InSubagent: c.InSubagent,
			})
		}
		// Estimate wants the calls oldest first; the chat list is newest first.
		for i, j := 0, len(calls)-1; i < j; i, j = i+1, j-1 {
			calls[i], calls[j] = calls[j], calls[i]
		}
		return Estimate(calls, nil), nil
	}
	calls, err := s.Source.ListMCPUsageCalls(ctx, id)
	if err != nil {
		return nil, err
	}
	hasMCP := false
	for _, c := range calls {
		if c.Kind == domain.ToolCallMCP {
			hasMCP = true
			break
		}
	}
	if !hasMCP {
		return []domain.MCPServerUsage{}, nil
	}
	events, err := s.Source.ListMCPUsageEvents(ctx, id)
	if err != nil {
		return nil, err
	}
	return Estimate(calls, events), nil
}
