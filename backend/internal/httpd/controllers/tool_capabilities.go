package controllers

import (
	"net/http"

	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/envelope"
	"github.com/aoagents/agent-orchestrator/backend/internal/toolevents"
)

// ToolSourceCapability is what one source gives an agent's tool-call reporting.
type ToolSourceCapability struct {
	Source string   `json:"source" enum:"hook,transcript,chat"`
	Status string   `json:"status" enum:"provided,not_yet,not_available"`
	Reason string   `json:"reason,omitempty" description:"Why it is not provided, or the plan. Empty when provided."`
	Kinds  []string `json:"kinds" description:"The tool-call kinds this source records. Empty unless the source is provided."`
}

// ToolFieldCapability says whether an agent reports one field of a tool call.
type ToolFieldCapability struct {
	Field  string `json:"field" enum:"id,kind,tool_name,mcp,command,output_excerpt,file_paths,started_at,ended_at,status,exit_code,response_bytes,subagent"`
	Status string `json:"status" enum:"provided,not_yet,not_available"`
	Source string `json:"source,omitempty" enum:",hook,transcript,chat" description:"Where a provided field comes from."`
	Reason string `json:"reason,omitempty" description:"A caveat on a provided field, or why it is not provided."`
}

// AgentToolCapabilities declares what one agent reports about its tool calls.
type AgentToolCapabilities struct {
	Agent   string                 `json:"agent"`
	Group   string                 `json:"group" description:"The adapter family this agent belongs to."`
	Status  string                 `json:"status" enum:"provided,not_yet,not_available" description:"provided when any source reports tool calls today."`
	Kinds   []string               `json:"kinds" description:"The tool-call kinds recorded through any provided source (command, mcp, read, edit, search, web, subagent, skill, other). Empty when no source is provided."`
	Sources []ToolSourceCapability `json:"sources"`
	Fields  []ToolFieldCapability  `json:"fields"`
}

// ListToolCapabilitiesResponse lists every agent's tool-call capabilities.
type ListToolCapabilitiesResponse struct {
	Agents []AgentToolCapabilities `json:"agents"`
}

// toolCapabilities serves GET /agents/tool-capabilities: a static declaration of
// which tool-event fields each agent reports and from which source.
func (c *SessionActivityController) toolCapabilities(w http.ResponseWriter, r *http.Request) {
	all := toolevents.All()
	out := ListToolCapabilitiesResponse{Agents: make([]AgentToolCapabilities, 0, len(all))}
	for _, caps := range all {
		a := AgentToolCapabilities{
			Agent: string(caps.Harness), Group: caps.Group, Status: string(caps.Status), Kinds: caps.Kinds(),
			Sources: make([]ToolSourceCapability, 0, len(caps.Sources)), Fields: make([]ToolFieldCapability, 0, len(caps.Fields)),
		}
		for _, s := range caps.Sources {
			a.Sources = append(a.Sources, ToolSourceCapability{Source: string(s.Source), Status: string(s.Status), Reason: s.Reason, Kinds: nonNilKinds(s.Kinds)})
		}
		for _, f := range caps.Fields {
			a.Fields = append(a.Fields, ToolFieldCapability{Field: string(f.Field), Status: string(f.Status), Source: string(f.Source), Reason: f.Reason})
		}
		out.Agents = append(out.Agents, a)
	}
	envelope.WriteJSON(w, http.StatusOK, out)
}

func nonNilKinds(k []string) []string {
	if k == nil {
		return []string{}
	}
	return k
}
