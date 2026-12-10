package toolevents

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Gemini reads the AfterTool hook payload of Gemini CLI (session_id, cwd,
// timestamp, tool_name, tool_input, tool_response, mcp_context). It is the only
// tool hook Delegient installs for Gemini: there is no BeforeTool, so a call has
// no start of its own, and the payload carries no call id.
//
// The id is therefore synthesized from the session id, the hook's timestamp, the
// tool name and a hash of the tool input, so the same hook delivered twice
// merges. Two identical calls in the same millisecond of the same session would
// collapse into one row, which the hook's own timestamp makes practically
// impossible.
//
// Privacy: only a shell command's text and output, paths, names and the size of
// an MCP result are read. A tool's other arguments (a write's content, a
// replace's text) and results never leave this function.
type Gemini struct{}

// Harness implements domain.ToolEventAdapter.
func (Gemini) Harness() domain.AgentHarness { return domain.HarnessGemini }

// Verified implements domain.ToolEventAdapter. The parser follows Gemini CLI's
// documented hook payload and tool names, but no payload from the installed
// gemini 0.66.0 was captured: its local chat recordings hold no tool call and
// its hooks were not run.
func (Gemini) Verified() bool { return false }

// GeminiAfterToolEvent is the hook event Delegient names Gemini's AfterTool.
const GeminiAfterToolEvent = "after-tool"

// geminiToolKinds maps Gemini CLI's documented built-in tool names.
var geminiToolKinds = map[string]string{
	"run_shell_command": domain.ToolCallCommand,
	"read_file":         domain.ToolCallRead, "read_many_files": domain.ToolCallRead,
	"write_file": domain.ToolCallEdit, "replace": domain.ToolCallEdit,
	"glob": domain.ToolCallSearch, "search_file_content": domain.ToolCallSearch, "grep_search": domain.ToolCallSearch,
	"list_directory": domain.ToolCallSearch,
	"web_fetch":      domain.ToolCallWeb, "google_web_search": domain.ToolCallWeb,
	"activate_skill":        domain.ToolCallSkill,
	"codebase_investigator": domain.ToolCallSubagent, "delegate_to_agent": domain.ToolCallSubagent,
}

var geminiExitCode = regexp.MustCompile(`(?m)^Exit Code: (-?\d+)\s*$`)

const maxGeminiFiles = 64

// Extract implements domain.ToolEventAdapter.
func (Gemini) Extract(in domain.ToolEventInput) []domain.ToolEvent {
	if in.Source != domain.ToolSourceHook || in.Event != GeminiAfterToolEvent {
		return nil
	}
	var p struct {
		SessionID  string          `json:"session_id"`
		Cwd        string          `json:"cwd"`
		Timestamp  string          `json:"timestamp"`
		ToolName   string          `json:"tool_name"`
		ToolInput  json.RawMessage `json:"tool_input"`
		ToolResp   json.RawMessage `json:"tool_response"`
		MCPContext *struct {
			ServerName string `json:"server_name"`
			ToolName   string `json:"tool_name"`
		} `json:"mcp_context"`
	}
	if json.Unmarshal(bytes.TrimPrefix(in.Payload, []byte("\xef\xbb\xbf")), &p) != nil || strings.TrimSpace(p.ToolName) == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(p.SessionID + "\x00" + p.Timestamp + "\x00" + p.ToolName + "\x00" + string(p.ToolInput)))
	ev := domain.ToolEvent{
		ID: "gemini-" + hex.EncodeToString(sum[:8]), Harness: domain.HarnessGemini, Source: domain.ToolSourceHook,
		ToolName: p.ToolName, Status: domain.ToolStatusOK, TimeOrigin: domain.ToolTimeReceived,
	}
	// The hook's own timestamp is when the tool finished; with no BeforeTool the
	// call has no start, so it is recorded as an instant.
	if t, err := time.Parse(time.RFC3339Nano, p.Timestamp); err == nil {
		t = t.UTC()
		ev.StartedAt, ev.EndedAt, ev.TimeOrigin = &t, &t, domain.ToolTimeHarness
	}
	var resp struct {
		LLMContent    json.RawMessage `json:"llmContent"`
		ReturnDisplay json.RawMessage `json:"returnDisplay"`
		Error         json.RawMessage `json:"error"`
	}
	_ = json.Unmarshal(p.ToolResp, &resp)
	if len(resp.Error) > 0 && string(resp.Error) != "null" {
		ev.Status = domain.ToolStatusFailed
	}
	input := cursorObject(p.ToolInput)

	if p.MCPContext != nil && strings.TrimSpace(p.MCPContext.ServerName) != "" {
		tool := strings.TrimSpace(p.MCPContext.ToolName)
		if tool == "" {
			tool = strings.TrimPrefix(strings.TrimSpace(p.ToolName), strings.TrimSpace(p.MCPContext.ServerName)+"_")
		}
		ev.Kind, ev.MCPServer, ev.MCPTool = domain.ToolCallMCP, strings.TrimSpace(p.MCPContext.ServerName), tool
		ev.ResponseBytes = textResponseBytes(resp.LLMContent)
		return []domain.ToolEvent{ev}
	}
	kind, ok := geminiToolKinds[strings.ToLower(strings.TrimSpace(p.ToolName))]
	if !ok {
		return nil
	}
	ev.Kind = kind
	str := func(keys ...string) string {
		for _, key := range keys {
			var s string
			if json.Unmarshal(input[key], &s) == nil && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
		return ""
	}
	switch kind {
	case domain.ToolCallCommand:
		cmd := str("command")
		if cmd == "" {
			return nil
		}
		ev.Command = domain.CapToolCallCommand(cmd)
		ev.Summary = truncateRunes(str("description"), 512)
		var display, llm string
		_ = json.Unmarshal(resp.ReturnDisplay, &display)
		_ = json.Unmarshal(resp.LLMContent, &llm)
		out := display
		if out == "" {
			out = llm
		}
		ev.OutputExcerpt = domain.ExcerptHeadTail(out, domain.MaxToolCallOutputBytes)
		if m := geminiExitCode.FindStringSubmatch(llm); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil {
				ev.ExitCode = &n
				if n != 0 {
					ev.Status = domain.ToolStatusFailed
				}
			}
		}
	case domain.ToolCallRead, domain.ToolCallEdit:
		var paths []string
		if p := str("file_path", "absolute_path", "path"); p != "" {
			paths = append(paths, p)
		}
		var many []string
		if json.Unmarshal(input["paths"], &many) == nil {
			paths = append(paths, many...)
		}
		for _, path := range paths {
			if len(ev.FilePaths) >= maxGeminiFiles {
				break
			}
			if path = strings.TrimSpace(path); path != "" {
				ev.FilePaths = append(ev.FilePaths, domain.RelativeToolPath(path, p.Cwd))
			}
		}
		if len(ev.FilePaths) == 0 {
			return nil
		}
	case domain.ToolCallSkill:
		ev.SkillName = truncateRunes(str("name"), 256)
	}
	return []domain.ToolEvent{ev}
}
