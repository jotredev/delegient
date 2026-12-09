package domain

import (
	"encoding/json"
	"strings"
	"time"
)

// Tool call kinds. Only the first three are recorded; "tool" is reserved for a
// name-only record of any other tool.
const (
	ToolCallCommand = "command"
	ToolCallSkill   = "skill"
	ToolCallMCP     = "mcp"
	ToolCallTool    = "tool"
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
	// OutputExcerpt keeps the head and the tail of a command's output.
	OutputExcerpt string
	ExitCode      *int
	Failed        bool
	StartedAt     time.Time
	EndedAt       *time.Time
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
