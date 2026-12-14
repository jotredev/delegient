package toolevents

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Cursor reads the postToolUse and postToolUseFailure hook payloads of Cursor's
// agent (tool_name, tool_input, tool_output, tool_use_id, cwd, duration,
// error_message, failure_type). They are the one Cursor hook pair that names
// every tool and carries a call id.
//
// The specific hooks (beforeShellExecution, afterShellExecution,
// beforeMCPExecution, afterMCPExecution) are deliberately not read: they carry
// no call id, so a call they report could not be merged with the postToolUse of
// the same call and would be recorded twice; the before hooks also decide
// permissions and have no result.
//
// Cursor names an MCP tool `MCP:<tool>` and never says which server it belongs
// to, so the server stays empty.
//
// Privacy: only a command's text and output, paths, names and the size of an
// MCP result are read; every other tool's arguments (a write's contents, a
// replace's text) and results never leave this function.
type Cursor struct{}

// Harness implements domain.ToolEventAdapter.
func (Cursor) Harness() domain.AgentHarness { return domain.HarnessCursor }

// Verified implements domain.ToolEventAdapter. The parser follows Cursor's
// documented hook payloads and the tool names and input keys seen in its real
// agent transcripts, but no hook payload from the agent was captured: the
// installed `cursor` is the IDE launcher and `cursor-agent` is not installed.
func (Cursor) Verified() bool { return false }

// cursorToolKinds maps the tool names Cursor's agent gives its tools. Seen in
// real agent transcripts: Shell, Read, Write, StrReplace, Glob. The rest are
// Cursor's documented names.
var cursorToolKinds = map[string]string{
	"shell": domain.ToolCallCommand,
	"read":  domain.ToolCallRead,
	"write": domain.ToolCallEdit, "strreplace": domain.ToolCallEdit, "delete": domain.ToolCallEdit,
	"editnotebook": domain.ToolCallEdit, "applypatch": domain.ToolCallEdit,
	"glob": domain.ToolCallSearch, "grep": domain.ToolCallSearch, "semanticsearch": domain.ToolCallSearch,
	"webfetch": domain.ToolCallWeb, "websearch": domain.ToolCallWeb,
	"task": domain.ToolCallSubagent,
}

// Extract implements domain.ToolEventAdapter. A Cursor hook carries at most one
// tool call; a hook that is not a post-tool one carries none.
func (Cursor) Extract(in domain.ToolEventInput) []domain.ToolEvent {
	if in.Source != domain.ToolSourceHook || (in.Event != eventPostToolUse && in.Event != eventPostToolUseFailure) {
		return nil
	}
	var p struct {
		ToolName     string          `json:"tool_name"`
		ToolUseID    string          `json:"tool_use_id"`
		ToolInput    json.RawMessage `json:"tool_input"`
		ToolOutput   json.RawMessage `json:"tool_output"`
		Cwd          string          `json:"cwd"`
		ErrorMessage string          `json:"error_message"`
	}
	if json.Unmarshal(bytes.TrimPrefix(in.Payload, []byte("\xef\xbb\xbf")), &p) != nil ||
		strings.TrimSpace(p.ToolName) == "" || strings.TrimSpace(p.ToolUseID) == "" {
		return nil
	}
	ev := domain.ToolEvent{
		ID: strings.TrimSpace(p.ToolUseID), Harness: domain.HarnessCursor, Source: domain.ToolSourceHook, ToolName: p.ToolName,
		// The hook carries no timestamps, only a duration.
		TimeOrigin: domain.ToolTimeReceived, Status: claudeStatus(in.Event),
	}
	input := cursorObject(p.ToolInput)

	if rest, ok := strings.CutPrefix(p.ToolName, "MCP:"); ok {
		if strings.TrimSpace(rest) == "" {
			return nil
		}
		ev.Kind, ev.MCPTool = domain.ToolCallMCP, strings.TrimSpace(rest)
		if in.Event == eventPostToolUse {
			ev.ResponseBytes = textResponseBytes(p.ToolOutput)
		}
		return []domain.ToolEvent{ev}
	}
	kind, ok := cursorToolKinds[strings.ToLower(strings.TrimSpace(p.ToolName))]
	if !ok {
		return nil
	}
	ev.Kind = kind
	switch kind {
	case domain.ToolCallCommand:
		var cmd string
		_ = json.Unmarshal(input["command"], &cmd)
		if strings.TrimSpace(cmd) == "" {
			return nil
		}
		ev.Command = domain.CapToolCallCommand(cmd)
		var desc string
		_ = json.Unmarshal(input["description"], &desc)
		ev.Summary = truncateRunes(strings.TrimSpace(desc), 512)
		if in.Event == eventPostToolUse {
			out, code := cursorShellResponse(p.ToolOutput)
			ev.OutputExcerpt = domain.ExcerptHeadTail(out, domain.MaxToolCallOutputBytes)
			ev.ExitCode = code
			if code != nil && *code != 0 {
				ev.Status = domain.ToolStatusFailed
			}
		} else {
			ev.OutputExcerpt = domain.ExcerptHeadTail(strings.TrimSpace(p.ErrorMessage), domain.MaxToolCallOutputBytes)
		}
	case domain.ToolCallRead, domain.ToolCallEdit:
		var path string
		for _, key := range []string{"path", "file_path", "target_notebook"} {
			if json.Unmarshal(input[key], &path) == nil && strings.TrimSpace(path) != "" {
				break
			}
		}
		if strings.TrimSpace(path) == "" {
			return nil
		}
		ev.FilePaths = []string{domain.RelativeToolPath(strings.TrimSpace(path), p.Cwd)}
	}
	return []domain.ToolEvent{ev}
}

// cursorObject reads a tool input that Cursor sends as an object or, for some
// hooks, as a JSON string holding one.
func cursorObject(raw json.RawMessage) map[string]json.RawMessage {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) == nil {
		return obj
	}
	var text string
	if json.Unmarshal(raw, &text) == nil && json.Unmarshal([]byte(text), &obj) == nil {
		return obj
	}
	return nil
}

// cursorShellResponse reads a shell tool's output, which Cursor sends as a
// string that itself holds a JSON object ({"output", "exitCode"}), or as plain
// text.
func cursorShellResponse(raw json.RawMessage) (string, *int) {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		var obj struct {
			Output   *string `json:"output"`
			Stdout   string  `json:"stdout"`
			Stderr   string  `json:"stderr"`
			ExitCode *int    `json:"exitCode"`
		}
		if strings.HasPrefix(strings.TrimSpace(text), "{") && json.Unmarshal([]byte(text), &obj) == nil {
			out := obj.Stdout
			if obj.Output != nil {
				out = *obj.Output
			}
			if obj.Stderr != "" {
				out += obj.Stderr
			}
			return out, obj.ExitCode
		}
		return text, nil
	}
	return bashResponse(raw)
}
