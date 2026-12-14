package controllers

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apispec"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/envelope"
)

// MCPUsageSource estimates the per-MCP use of a session.
type MCPUsageSource interface {
	MCPUsage(ctx context.Context, id domain.SessionID, mode domain.SessionMode) ([]domain.MCPServerUsage, error)
}

// MCPTokensResponse splits the tokens an MCP server's responses cost by how the
// model billed them.
type MCPTokensResponse struct {
	UncachedInput *int64 `json:"uncachedInput,omitempty" minimum:"0" description:"Tokens of the responses the next model response billed as plain input."`
	CacheWrite    *int64 `json:"cacheWrite,omitempty" minimum:"0" description:"Tokens of the responses the next model response wrote to the cache."`
	CacheRead     *int64 `json:"cacheRead,omitempty" minimum:"0" description:"Tokens the later model responses re-read from the cache, until the context was compacted."`
}

// MCPServerUsageResponse is the approximate use of one MCP server in a session.
// Every figure is an estimate; a field is absent when it could not be worked out.
type MCPServerUsageResponse struct {
	Server         string             `json:"server"`
	Uses           int                `json:"uses" minimum:"0" description:"Calls recorded for the server."`
	SizedCalls     int                `json:"sizedCalls,omitempty" minimum:"0" description:"Calls whose response size was recorded; only these feed the figures below."`
	Bytes          *int64             `json:"bytes,omitempty" minimum:"0" description:"Summed response size of the sized calls. Only the size is kept, never the response."`
	InjectedTokens *int64             `json:"injectedTokens,omitempty" minimum:"0" description:"Tokens the responses added to the context."`
	Tokens         *MCPTokensResponse `json:"tokens,omitempty"`
	CostNanos      *int64             `json:"costNanos,omitempty" minimum:"0" description:"Approximate cost in nano-USD, priced with the usage rates of the model responses that carried the tokens. Absent when any of those has no price."`
	CostKind       string             `json:"costKind,omitempty" enum:",reported,calculated" description:"reported when every priced response carried provider-reported usage, calculated otherwise."`
	Basis          string             `json:"basis,omitempty" enum:",measured_delta,size_estimate,mixed" description:"measured_delta: the growth of the model's reported input around the call. size_estimate: response bytes divided by 4. mixed: both across the server's calls."`
	Approximate    bool               `json:"approximate" description:"Always true: no agent reports per-tool use, these are Delegient's estimates."`
}

// SessionMCPUsageResponse lists a session's MCP servers, busiest first.
type SessionMCPUsageResponse struct {
	MCPUsage []MCPServerUsageResponse `json:"mcpUsage"`
}

func (c *SessionActivityController) mcpUsage(w http.ResponseWriter, r *http.Request) {
	if c.Log == nil || c.MCPUsage == nil {
		apispec.NotImplemented(w, r, "GET", "/api/v1/sessions/{sessionId}/mcp-usage")
		return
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
	servers, err := c.MCPUsage.MCPUsage(r.Context(), id, mode)
	if err != nil {
		envelope.WriteError(w, r, err)
		return
	}
	envelope.WriteJSON(w, http.StatusOK, SessionMCPUsageResponse{MCPUsage: mcpUsageResponse(servers)})
}

func mcpUsageResponse(servers []domain.MCPServerUsage) []MCPServerUsageResponse {
	out := make([]MCPServerUsageResponse, 0, len(servers))
	for _, s := range servers {
		resp := MCPServerUsageResponse{Server: s.Server, Uses: s.Uses, Approximate: true}
		if s.SizedCalls > 0 {
			bytes, injected := s.ResponseBytes, s.InjectedTokens
			resp.SizedCalls, resp.Bytes, resp.InjectedTokens, resp.Basis = s.SizedCalls, &bytes, &injected, s.Basis
			if s.UncachedInput != nil || s.CacheRead != nil {
				resp.Tokens = &MCPTokensResponse{UncachedInput: s.UncachedInput, CacheWrite: s.CacheWrite, CacheRead: s.CacheRead}
			}
			resp.CostNanos, resp.CostKind = s.CostNanos, s.CostKind
		}
		out = append(out, resp)
	}
	return out
}
