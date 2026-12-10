package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// toolCallHookFacts mirrors the daemon's SessionToolCallFacts: what a tool-use
// hook reports about a command, skill or MCP call. Only a shell command's text
// and a head+tail excerpt of its response are carried; no other tool's input or
// output ever leaves the hook.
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
	// ResponseBytes is the size of an MCP response's text; the text never leaves.
	ResponseBytes *int64 `json:"responseBytes,omitempty"`
	Subagent      bool   `json:"subagent,omitempty"`
}

// hookToolCallFacts builds the tool-call facts of a Claude Code tool-use hook,
// or nil when the event or tool is not one that is recorded.
func hookToolCallFacts(event string, payload []byte) *toolCallHookFacts {
	switch event {
	case "pre-tool-use", "post-tool-use", "post-tool-use-failure":
	default:
		return nil
	}
	var p struct {
		ToolName     string          `json:"tool_name"`
		ToolInput    json.RawMessage `json:"tool_input"`
		ToolResponse json.RawMessage `json:"tool_response"`
		Error        string          `json:"error"`
		Cwd          string          `json:"cwd"`
		AgentID      string          `json:"agent_id"`
	}
	if json.Unmarshal(normalizeHookPayload(payload), &p) != nil || p.ToolName == "" {
		return nil
	}
	kind, server, name := domain.ClassifyTool(p.ToolName, p.ToolInput)
	if kind == "" {
		// A file tool records its name and path only, never its content.
		if _, path, ok := domain.ClassifyFileTool(p.ToolName, p.ToolInput); ok {
			return &toolCallHookFacts{
				Kind: domain.ToolCallTool, Name: p.ToolName, FilePath: domain.RelativeToolPath(path, p.Cwd),
				Failed: event == "post-tool-use-failure",
			}
		}
		return nil
	}
	facts := &toolCallHookFacts{Kind: kind, Name: name, MCPServer: server}
	if kind == domain.ToolCallMCP {
		facts.Subagent = strings.TrimSpace(p.AgentID) != ""
		if event == "post-tool-use" {
			facts.ResponseBytes = mcpResponseBytes(p.ToolResponse)
		}
	}
	if kind != domain.ToolCallCommand {
		facts.Failed = event == "post-tool-use-failure"
		return facts
	}
	var input struct {
		Command     json.RawMessage `json:"command"`
		Description string          `json:"description"`
	}
	_ = json.Unmarshal(p.ToolInput, &input)
	facts.Command = domain.CapToolCallCommand(commandText(input.Command))
	facts.Summary = truncateRunes(strings.TrimSpace(input.Description), 512)
	switch event {
	case "post-tool-use":
		out, code := bashResponse(p.ToolResponse)
		facts.OutputExcerpt = domain.ExcerptHeadTail(out, domain.MaxToolCallOutputBytes)
		facts.ExitCode = code
		facts.Failed = code != nil && *code != 0
	case "post-tool-use-failure":
		facts.Failed = true
		facts.OutputExcerpt = domain.ExcerptHeadTail(strings.TrimSpace(p.Error), domain.MaxToolCallOutputBytes)
	}
	return facts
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

// mcpResponseBytes measures an MCP tool response: the text of its content
// blocks, or the response itself when it is a plain string. Only the length
// leaves; nil when the agent sent no response. Images and other non-text blocks
// are not counted, since their bytes are not what the model reads.
func mcpResponseBytes(raw json.RawMessage) *int64 {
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
