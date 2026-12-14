package cli

import (
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/toolevents"
)

// toolCallHookFacts mirrors the daemon's SessionToolCallFacts: one domain.ToolEvent
// as a tool-use hook reports it. Only a shell command's text and a head+tail
// excerpt of its response are carried; no other tool's input or output ever
// leaves the hook (the adapter that built the event enforces it).
type toolCallHookFacts struct {
	Kind          string `json:"kind"`
	Name          string `json:"name"`
	MCPServer     string `json:"mcpServer,omitempty"`
	Summary       string `json:"summary,omitempty"`
	Command       string `json:"command,omitempty"`
	FilePath      string `json:"filePath,omitempty"`
	OutputExcerpt string `json:"outputExcerpt,omitempty"`
	ExitCode      *int   `json:"exitCode,omitempty"`
	Failed        bool   `json:"failed,omitempty"`
	// ResponseBytes is the size of a tool response's text; the text never leaves.
	ResponseBytes *int64 `json:"responseBytes,omitempty"`
	Subagent      bool   `json:"subagent,omitempty"`
	// The fields below carry the rest of the tool-event contract.
	ToolUseID  string     `json:"toolUseId,omitempty"`
	Harness    string     `json:"harness,omitempty"`
	Source     string     `json:"source,omitempty"`
	ToolName   string     `json:"toolName,omitempty"`
	MCPTool    string     `json:"mcpTool,omitempty"`
	Status     string     `json:"status,omitempty"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	EndedAt    *time.Time `json:"endedAt,omitempty"`
	TimeOrigin string     `json:"timeOrigin,omitempty"`
}

// toolEventRegistry holds the harness adapters hooks use to record tool calls.
var toolEventRegistry = toolevents.Default()

// hookToolCallFacts turns a tool-use hook into the tool-call facts to report,
// through the harness's tool-event adapter. A harness with no registered,
// verified adapter records nothing.
func hookToolCallFacts(harness domain.AgentHarness, event string, payload []byte) []toolCallHookFacts {
	events := toolEventRegistry.Extract(harness, domain.ToolEventInput{Source: domain.ToolSourceHook, Event: event, Payload: payload})
	if len(events) == 0 {
		return nil
	}
	out := make([]toolCallHookFacts, 0, len(events))
	for _, e := range events {
		out = append(out, toolCallFactsOf(e))
	}
	return out
}

func toolCallFactsOf(e domain.ToolEvent) toolCallHookFacts {
	return toolCallHookFacts{
		Kind: e.Kind, Name: e.DisplayName(), MCPServer: e.MCPServer, Summary: e.Summary, Command: e.Command,
		FilePath: e.FilePath(), OutputExcerpt: e.OutputExcerpt, ExitCode: e.ExitCode, Failed: e.Failed(),
		ResponseBytes: e.ResponseBytes, Subagent: e.Subagent,
		ToolUseID: e.ID, Harness: string(e.Harness), Source: string(e.Source), ToolName: e.ToolName, MCPTool: e.MCPTool,
		Status: string(e.Status), StartedAt: e.StartedAt, EndedAt: e.EndedAt, TimeOrigin: string(e.TimeOrigin),
	}
}
