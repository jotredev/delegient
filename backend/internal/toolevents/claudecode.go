package toolevents

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// ClaudeCode reads Claude Code's PreToolUse, PostToolUse and PostToolUseFailure
// hook payloads. It is the reference adapter: its output is exactly what the
// daemon recorded before adapters existed, plus the kinds the old path dropped
// (search, web, subagent).
type ClaudeCode struct{}

// Harness implements domain.ToolEventAdapter.
func (ClaudeCode) Harness() domain.AgentHarness { return domain.HarnessClaudeCode }

// Verified implements domain.ToolEventAdapter. Claude Code's payloads are the
// ones the parser was written and tested against.
func (ClaudeCode) Verified() bool { return true }

// Hook events, in Delegient's normalized spelling.
const (
	eventPreToolUse         = "pre-tool-use"
	eventPostToolUse        = "post-tool-use"
	eventPostToolUseFailure = "post-tool-use-failure"
)

// Extract implements domain.ToolEventAdapter. A Claude hook carries at most one
// tool call.
func (ClaudeCode) Extract(in domain.ToolEventInput) []domain.ToolEvent {
	if in.Source != domain.ToolSourceHook {
		return nil
	}
	switch in.Event {
	case eventPreToolUse, eventPostToolUse, eventPostToolUseFailure:
	default:
		return nil
	}
	var p struct {
		ToolName     string          `json:"tool_name"`
		ToolUseID    string          `json:"tool_use_id"`
		ToolInput    json.RawMessage `json:"tool_input"`
		ToolResponse json.RawMessage `json:"tool_response"`
		Error        string          `json:"error"`
		Cwd          string          `json:"cwd"`
		AgentID      string          `json:"agent_id"`
	}
	if json.Unmarshal(bytes.TrimPrefix(in.Payload, []byte("\xef\xbb\xbf")), &p) != nil || p.ToolName == "" {
		return nil
	}
	ev := domain.ToolEvent{
		ID: p.ToolUseID, Harness: domain.HarnessClaudeCode, Source: domain.ToolSourceHook, ToolName: p.ToolName,
		// Claude's hooks carry no timestamps: the daemon stamps the receive time.
		TimeOrigin: domain.ToolTimeReceived,
		Subagent:   strings.TrimSpace(p.AgentID) != "",
		Status:     claudeStatus(in.Event),
	}

	kind, server, name := domain.ClassifyTool(p.ToolName, p.ToolInput)
	switch kind {
	case domain.ToolCallCommand, domain.ToolCallSkill, domain.ToolCallMCP:
		ev.Kind = kind
		switch kind {
		case domain.ToolCallSkill:
			ev.SkillName = name
		case domain.ToolCallMCP:
			ev.MCPServer, ev.MCPTool = server, name
			if in.Event == eventPostToolUse {
				ev.ResponseBytes = textResponseBytes(p.ToolResponse)
			}
		case domain.ToolCallCommand:
			fillCommand(&ev, in.Event, p.ToolInput, p.ToolResponse, p.Error)
		}
		return []domain.ToolEvent{ev}
	}

	// A file tool records its name and path only, never its content.
	if action, path, ok := domain.ClassifyFileTool(p.ToolName, p.ToolInput); ok {
		ev.Kind = action
		ev.FilePaths = []string{domain.RelativeToolPath(path, p.Cwd)}
		return []domain.ToolEvent{ev}
	}
	// Tools with no input worth keeping: the kind and the name are the record.
	if kind := claudeNameOnlyKind(p.ToolName); kind != "" {
		ev.Kind = kind
		return []domain.ToolEvent{ev}
	}
	return nil
}

// claudeNameOnlyKind maps the Claude tools recorded by name alone.
func claudeNameOnlyKind(toolName string) string {
	switch toolName {
	case "Grep", "Glob":
		return domain.ToolCallSearch
	case "WebFetch", "WebSearch":
		return domain.ToolCallWeb
	case "Task", "Agent":
		return domain.ToolCallSubagent
	default:
		return ""
	}
}

func claudeStatus(event string) domain.ToolStatus {
	switch event {
	case eventPreToolUse:
		return domain.ToolStatusRunning
	case eventPostToolUseFailure:
		return domain.ToolStatusFailed
	default:
		return domain.ToolStatusOK
	}
}

// fillCommand adds a shell command's text, description, output excerpt and exit
// code: the one tool whose input and output are kept.
func fillCommand(ev *domain.ToolEvent, event string, toolInput, toolResponse json.RawMessage, errText string) {
	var input struct {
		Command     json.RawMessage `json:"command"`
		Description string          `json:"description"`
	}
	_ = json.Unmarshal(toolInput, &input)
	ev.Command = domain.CapToolCallCommand(commandText(input.Command))
	ev.Summary = truncateRunes(strings.TrimSpace(input.Description), 512)
	switch event {
	case eventPostToolUse:
		out, code := bashResponse(toolResponse)
		ev.OutputExcerpt = domain.ExcerptHeadTail(out, domain.MaxToolCallOutputBytes)
		ev.ExitCode = code
		if code != nil && *code != 0 {
			ev.Status = domain.ToolStatusFailed
		}
	case eventPostToolUseFailure:
		ev.OutputExcerpt = domain.ExcerptHeadTail(strings.TrimSpace(errText), domain.MaxToolCallOutputBytes)
	}
}

// commandText renders a command given as a string or an argv array.
func commandText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var argv []string
	if json.Unmarshal(raw, &argv) == nil {
		return strings.Join(argv, " ")
	}
	return ""
}

// bashResponse reads a Bash tool response: a plain string, or an object with
// stdout and stderr and, when the agent reports one, an exit code.
func bashResponse(raw json.RawMessage) (string, *int) {
	if len(raw) == 0 {
		return "", nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, nil
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return "", nil
	}
	str := func(key string) string {
		var s string
		_ = json.Unmarshal(obj[key], &s)
		return s
	}
	out := str("stdout")
	if errText := str("stderr"); errText != "" {
		if out != "" {
			out += "\n"
		}
		out += errText
	}
	var code *int
	for _, key := range []string{"exit_code", "exitCode", "return_code", "returnCode"} {
		var n int
		if raw, ok := obj[key]; ok && json.Unmarshal(raw, &n) == nil {
			code = &n
			break
		}
	}
	return out, code
}

func truncateRunes(s string, limit int) string {
	if len([]rune(s)) <= limit {
		return s
	}
	return fmt.Sprintf("%s…", string([]rune(s)[:limit]))
}

// textResponseBytes measures a tool response: the text of its content blocks,
// or the response itself when it is a plain string. Only the length leaves; nil
// when the agent sent no response. Images and other non-text blocks are not
// counted, since their bytes are not what the model reads.
func textResponseBytes(raw json.RawMessage) *int64 {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		n := int64(len(text))
		return &n
	}
	type block struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	var blocks []block
	var obj struct {
		Content []block `json:"content"`
	}
	switch {
	case json.Unmarshal(raw, &blocks) == nil:
	case json.Unmarshal(raw, &obj) == nil && obj.Content != nil:
		blocks = obj.Content
	default:
		n := int64(len(raw))
		return &n
	}
	var n int64
	for _, b := range blocks {
		n += int64(len(b.Text))
	}
	return &n
}
