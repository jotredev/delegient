package domain

import (
	"encoding/json"
	"strings"
	"time"
)

// Tool call kinds. "tool" records a file tool call (Read, Edit, ...) by name
// and path; no other tool is recorded.
const (
	ToolCallCommand = "command"
	ToolCallSkill   = "skill"
	ToolCallMCP     = "mcp"
	ToolCallTool    = "tool"
)

// Tool call kinds added by the tool-event contract (see ToolEvent). A file
// read or edit used to be recorded as ToolCallTool; rows of that kind stay valid.
const (
	ToolCallRead     = "read"
	ToolCallEdit     = "edit"
	ToolCallSearch   = "search"
	ToolCallWeb      = "web"
	ToolCallSubagent = "subagent"
	ToolCallOther    = "other"
)

// Caps on what a tool call record keeps.
const (
	// MaxToolCallCommandBytes caps the stored command text.
	MaxToolCallCommandBytes = 4 << 10
	// MaxToolCallOutputBytes caps the stored output excerpt (head plus tail).
	MaxToolCallOutputBytes = 16 << 10
)

// ToolCall is one command, skill or MCP call an agent made in a session.
type ToolCall struct {
	// ID is the row id for a recorded TUI call, or the activity id for a chat one.
	ID        string
	SessionID SessionID
	ToolUseID string
	Kind      string
	Name      string
	MCPServer string
	// Summary is the tool's own description when the agent supplied one.
	Summary string
	Command string
	// FilePath is the path a file tool (kind "tool") touched, relative to the
	// session's workspace when it lies inside it. Never any file content.
	FilePath string
	// OutputExcerpt keeps the head and the tail of a command's output.
	OutputExcerpt string
	ExitCode      *int
	Failed        bool
	// ResponseBytes is the size of an MCP call's response text, never the text.
	// Nil when the agent gave no response.
	ResponseBytes *int64
	// InSubagent marks a call a subagent made.
	InSubagent bool
	StartedAt  time.Time
	EndedAt    *time.Time

	// The fields below are the rest of the tool-event contract. They are empty
	// on a row recorded before the contract and are not part of any list API.
	Harness AgentHarness
	// Source is hook, transcript or chat.
	Source string
	// ToolName is the tool as the harness named it; Name is the display name.
	ToolName string
	// MCPTool is the tool part of an MCP call; MCPServer is the server part.
	MCPTool string
	// Status is running, ok, failed or unknown.
	Status string
	// TimeOrigin is harness or received: whose clock StartedAt and EndedAt are.
	TimeOrigin string
}

// ClassifyTool maps a native tool name and its input onto a recorded kind.
// kind is empty for tools that are not recorded. Bash is a command, Skill is a
// skill named by input.skill, and mcp__<server>__<tool> is an MCP call.
func ClassifyTool(toolName string, input []byte) (kind, server, name string) {
	switch {
	case toolName == "Bash":
		return ToolCallCommand, "", "Bash"
	case toolName == "Skill":
		var in struct {
			Skill string `json:"skill"`
		}
		_ = json.Unmarshal(input, &in)
		name = strings.TrimSpace(in.Skill)
		if name == "" {
			name = "Skill"
		}
		return ToolCallSkill, "", name
	case strings.HasPrefix(toolName, "mcp__"):
		rest := strings.TrimPrefix(toolName, "mcp__")
		serverName, tool, ok := strings.Cut(rest, "__")
		if !ok || serverName == "" || tool == "" {
			return "", "", toolName
		}
		return ToolCallMCP, serverName, tool
	default:
		return "", "", toolName
	}
}

// File actions a file tool call records.
const (
	FileActionRead = "read"
	FileActionEdit = "edit"
)

// ClassifyFileTool maps a Claude Code file tool and its input onto a file
// action and the path it touches. ok is false for any other tool and for an
// input without a path. Only the path leaves the input; never its content.
func ClassifyFileTool(toolName string, input []byte) (action, path string, ok bool) {
	var key string
	switch toolName {
	case "Read":
		action, key = FileActionRead, "file_path"
	case "Edit", "MultiEdit", "Write":
		action, key = FileActionEdit, "file_path"
	case "NotebookEdit":
		action, key = FileActionEdit, "notebook_path"
	default:
		return "", "", false
	}
	var in map[string]json.RawMessage
	if json.Unmarshal(input, &in) != nil {
		return "", "", false
	}
	var p string
	if raw, found := in[key]; !found || json.Unmarshal(raw, &p) != nil || strings.TrimSpace(p) == "" {
		return "", "", false
	}
	return action, strings.TrimSpace(p), true
}

// RelativeToolPath makes path relative to cwd when it lies inside it; any other
// path is returned as given.
func RelativeToolPath(path, cwd string) string {
	cwd = strings.TrimRight(cwd, "/")
	if cwd == "" || !strings.HasPrefix(path, cwd+"/") {
		return path
	}
	return strings.TrimPrefix(path, cwd+"/")
}

// ExcerptHeadTail keeps at most limit bytes of s: the first half and the last
// half around an elision marker when s is longer. It never splits a UTF-8
// sequence.
func ExcerptHeadTail(s string, limit int) string {
	if limit <= 0 || len(s) <= limit {
		return s
	}
	const marker = "\n...[output truncated]...\n"
	keep := limit - len(marker)
	if keep < 2 {
		return strings.ToValidUTF8(s[:limit], "")
	}
	head := s[:keep/2]
	tail := s[len(s)-(keep-keep/2):]
	return strings.ToValidUTF8(head, "") + marker + strings.ToValidUTF8(tail, "")
}

// CapToolCallCommand trims a command to MaxToolCallCommandBytes.
func CapToolCallCommand(s string) string {
	if len(s) <= MaxToolCallCommandBytes {
		return s
	}
	return strings.ToValidUTF8(s[:MaxToolCallCommandBytes], "")
}

// ServerRun is one server the daemon started for a session.
type ServerRun struct {
	ID        int64
	SessionID SessionID
	Port      int
	URL       string
	Command   string
	StartedAt time.Time
	StoppedAt *time.Time
	// ExitReason is "stopped", "exited" or "daemon_restart" once stopped.
	ExitReason string
}
