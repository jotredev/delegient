package toolevents

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Copilot reads the event log of GitHub Copilot CLI
// (session-state/<id>/events.jsonl): one envelope per line, {type, id,
// timestamp, data}. A tool call is two events under one toolCallId:
// tool.execution_start (toolName, arguments, and for an MCP tool its server and
// tool name) and tool.execution_complete (success, result, error). The log, not
// the hooks, is the source: Delegient maps only preToolUse (to a permission
// request), which has no result, no id and no end.
//
// As with pi, the start carries what the call asked for and the complete event
// the outcome, so each yields its own event under the call id and the store
// merges them; CallPairs fills a read's or edit's path into its result.
//
// Privacy: only a command's text and output, paths, names and the size of an MCP
// result are read. The arguments of every other tool (an edit's text, a file's
// body) and the text a tool returned never leave this function.
type Copilot struct{}

// Harness implements domain.ToolEventAdapter.
func (Copilot) Harness() domain.AgentHarness { return domain.HarnessCopilot }

// Verified implements domain.ToolEventAdapter. The parser follows the event
// names and fields of Copilot CLI's documented session events; copilot is not
// installed on this machine and no events.jsonl was available to check against.
func (Copilot) Verified() bool { return false }

// CopilotRecordEvent is the record type of an events.jsonl line.
const CopilotRecordEvent = "event"

// Copilot event vocabulary.
const (
	copilotSessionStart     = "session.start"
	copilotToolStart        = "tool.execution_start"
	copilotToolComplete     = "tool.execution_complete"
	maxCopilotFilesPerEvent = 64
)

// copilotToolKinds maps Copilot CLI's documented built-in tool names.
var copilotToolKinds = map[string]string{
	"bash": domain.ToolCallCommand,
	"view": domain.ToolCallRead,
	"edit": domain.ToolCallEdit, "create": domain.ToolCallEdit, "str_replace_editor": domain.ToolCallEdit, "apply_patch": domain.ToolCallEdit,
	"glob": domain.ToolCallSearch, "grep": domain.ToolCallSearch,
	"web_fetch": domain.ToolCallWeb, "web_search": domain.ToolCallWeb,
	"task":  domain.ToolCallSubagent,
	"skill": domain.ToolCallSkill,
}

// Extract implements domain.ToolEventAdapter. A start event yields a running
// event; a complete event yields the event that ends the call.
func (c Copilot) Extract(in domain.ToolEventInput) []domain.ToolEvent {
	if in.Source != domain.ToolSourceTranscript || in.Event != CopilotRecordEvent {
		return nil
	}
	var rec struct {
		Type      string `json:"type"`
		Timestamp string `json:"timestamp"`
		Data      struct {
			ToolCallID       string          `json:"toolCallId"`
			ToolName         string          `json:"toolName"`
			Arguments        json.RawMessage `json:"arguments"`
			MCPServerName    string          `json:"mcpServerName"`
			MCPToolName      string          `json:"mcpToolName"`
			ParentToolCallID string          `json:"parentToolCallId"`
			Success          *bool           `json:"success"`
			Result           struct {
				Content string `json:"content"`
			} `json:"result"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		} `json:"data"`
	}
	if json.Unmarshal(bytes.TrimPrefix(in.Payload, []byte("\xef\xbb\xbf")), &rec) != nil ||
		(rec.Type != copilotToolStart && rec.Type != copilotToolComplete) || strings.TrimSpace(rec.Data.ToolCallID) == "" {
		return nil
	}
	d := rec.Data
	ev := domain.ToolEvent{
		ID: strings.TrimSpace(d.ToolCallID), Harness: domain.HarnessCopilot, Source: domain.ToolSourceTranscript,
		ToolName: d.ToolName, TimeOrigin: domain.ToolTimeHarness, Subagent: strings.TrimSpace(d.ParentToolCallID) != "",
	}
	at, err := time.Parse(time.RFC3339Nano, rec.Timestamp)
	if err != nil {
		ev.TimeOrigin = domain.ToolTimeReceived
	} else {
		at = at.UTC()
		if rec.Type == copilotToolStart {
			ev.StartedAt = &at
		} else {
			ev.StartedAt, ev.EndedAt = &at, &at
		}
	}

	if rec.Type == copilotToolStart {
		ev.Status = domain.ToolStatusRunning
		if strings.TrimSpace(d.ToolName) == "" {
			return nil
		}
		if !c.classify(&ev, d.MCPServerName, d.MCPToolName) {
			return nil
		}
		var args struct {
			Command     string   `json:"command"`
			Description string   `json:"description"`
			Path        string   `json:"path"`
			Paths       []string `json:"paths"`
			Name        string   `json:"name"`
			Skill       string   `json:"skill"`
		}
		_ = json.Unmarshal(d.Arguments, &args)
		switch ev.Kind {
		case domain.ToolCallCommand:
			if strings.TrimSpace(args.Command) == "" {
				return nil
			}
			ev.Command = domain.CapToolCallCommand(args.Command)
			ev.Summary = truncateRunes(strings.TrimSpace(args.Description), 512)
		case domain.ToolCallRead, domain.ToolCallEdit:
			paths := append([]string{args.Path}, args.Paths...)
			for _, p := range paths {
				if p = strings.TrimSpace(p); p != "" && len(ev.FilePaths) < maxCopilotFilesPerEvent {
					ev.FilePaths = append(ev.FilePaths, domain.RelativeToolPath(p, in.Cwd))
				}
			}
			if len(ev.FilePaths) == 0 {
				return nil
			}
		case domain.ToolCallSkill:
			ev.SkillName = truncateRunes(strings.TrimSpace(firstNonEmptyString(args.Skill, args.Name)), 256)
		}
		return []domain.ToolEvent{ev}
	}

	// A complete event names no tool: the pairing reads it again with the call
	// event it completes, and only then are an output or a size taken.
	ev.Status = domain.ToolStatusOK
	if (d.Success != nil && !*d.Success) || d.Error != nil {
		ev.Status = domain.ToolStatusFailed
	}
	ev.StartedAt, ev.EndedAt = nil, nil
	if err == nil {
		ev.StartedAt, ev.EndedAt = &at, &at
	}
	call := in.Call
	if call == nil || call.ID != ev.ID {
		return []domain.ToolEvent{ev}
	}
	ev.Kind, ev.ToolName, ev.MCPServer, ev.MCPTool, ev.Subagent = call.Kind, call.ToolName, call.MCPServer, call.MCPTool, call.Subagent || ev.Subagent
	ev.FilePaths = call.FilePaths
	switch ev.Kind {
	case domain.ToolCallCommand:
		ev.OutputExcerpt = domain.ExcerptHeadTail(d.Result.Content, domain.MaxToolCallOutputBytes)
	case domain.ToolCallMCP:
		if ev.Status == domain.ToolStatusOK {
			n := int64(len(d.Result.Content))
			ev.ResponseBytes = &n
		}
	}
	return []domain.ToolEvent{ev}
}

// classify sets the kind from the tool name, or the MCP split when the event
// names a server.
func (Copilot) classify(ev *domain.ToolEvent, server, tool string) bool {
	if server = strings.TrimSpace(server); server != "" {
		tool = strings.TrimSpace(tool)
		if tool == "" {
			tool = strings.TrimSpace(ev.ToolName)
		}
		ev.Kind, ev.MCPServer, ev.MCPTool = domain.ToolCallMCP, server, tool
		return true
	}
	kind, ok := copilotToolKinds[strings.ToLower(strings.TrimSpace(ev.ToolName))]
	ev.Kind = kind
	return ok
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// NewCopilotCalls returns the pairing of one events.jsonl file's records.
func NewCopilotCalls() *CallPairs {
	return NewCallPairs(Copilot{}, CopilotRecordEvent, func(record []byte) (string, bool) {
		var head struct {
			Type string `json:"type"`
			Data struct {
				Context struct {
					Cwd string `json:"cwd"`
				} `json:"context"`
			} `json:"data"`
		}
		if json.Unmarshal(record, &head) != nil || head.Type != copilotSessionStart {
			return "", false
		}
		return strings.TrimSpace(head.Data.Context.Cwd), true
	})
}
