package domain

import "time"

// ToolSource says where a ToolEvent was read from.
type ToolSource string

const (
	// ToolSourceHook is a lifecycle hook the harness runs around a tool call.
	ToolSourceHook ToolSource = "hook"
	// ToolSourceTranscript is a session transcript or store the daemon reads.
	ToolSourceTranscript ToolSource = "transcript"
	// ToolSourceChat is a chat-mode structured event (ACP, app-server).
	ToolSourceChat ToolSource = "chat"
)

// ToolStatus is how far a tool call got, as far as the source tells.
type ToolStatus string

// Tool call statuses: still running, finished well, finished with a failure.
const (
	ToolStatusRunning ToolStatus = "running"
	ToolStatusOK      ToolStatus = "ok"
	ToolStatusFailed  ToolStatus = "failed"
	// ToolStatusUnknown is a call whose outcome the source does not report.
	ToolStatusUnknown ToolStatus = "unknown"
)

// ToolTimeOrigin says whose clock StartedAt and EndedAt come from.
type ToolTimeOrigin string

const (
	// ToolTimeHarness means the harness stamped the call itself.
	ToolTimeHarness ToolTimeOrigin = "harness"
	// ToolTimeReceived means the harness gave no time; the daemon stamps the moment
	// it received the event, so a duration is only as precise as hook latency.
	ToolTimeReceived ToolTimeOrigin = "received"
)

// ToolEvent is the one semantic shape every agent harness reports a tool call
// in, whatever its own hook, transcript or chat format looks like. A harness
// adapter turns its raw input into ToolEvents; nothing past the adapter knows
// which harness produced one. It is deliberately a contract of facts about a
// call, never of its content: the privacy rule of each field is stated on it.
//
// An adapter fills what its source really provides and leaves the rest empty;
// the harness's ToolCapabilities declare which fields those are.
type ToolEvent struct {
	// ID is the harness's own id for the call (Claude's tool_use_id, Codex's
	// call id) so a start and an end event of the same call merge, and a hook
	// and a transcript reporting the same call dedupe. Empty when the harness
	// gives none; such an event cannot be correlated and is not stored.
	// Privacy: an opaque id, safe to store.
	ID string
	// Harness is the agent that made the call.
	Harness AgentHarness
	// Source is where the event was read from.
	Source ToolSource
	// Kind is the normalized category (ToolCall* constants: command, mcp,
	// read, edit, search, web, subagent, skill, other).
	Kind string
	// ToolName is the tool as the harness named it ("Bash", "exec_command",
	// "mcp__github__create_issue"). Privacy: a name, safe to store.
	ToolName string
	// MCPServer and MCPTool split an MCP call into its server and the tool on
	// that server. Empty for every other kind. Privacy: names, safe to store.
	MCPServer string
	MCPTool   string
	// SkillName is the skill a skill call invoked. Privacy: a name only; the
	// skill's arguments are never kept.
	SkillName string
	// Summary is the description the agent gave a shell command, when it gave
	// one. Privacy: commands only.
	Summary string
	// Command is a shell command's text, capped at MaxToolCallCommandBytes.
	// Privacy: stored for commands, the one tool whose input is kept; always
	// empty for every other kind (an MCP call's arguments, a patch, a prompt
	// never leave the adapter).
	Command string
	// OutputExcerpt is the head and tail of a command's output, capped at
	// MaxToolCallOutputBytes. Privacy: commands only; every other tool's
	// output is reduced to ResponseBytes.
	OutputExcerpt string
	// FilePaths are the files a read or edit touched, relative to the
	// session's workspace when inside it. Privacy: paths only, never file
	// content, a diff or patch text. Empty for kinds other than read and edit.
	FilePaths []string
	// StartedAt and EndedAt are the harness's timestamps when it gives them.
	// When it does not they stay nil and the daemon stamps the time it received
	// the event; TimeOrigin records which.
	StartedAt  *time.Time
	EndedAt    *time.Time
	TimeOrigin ToolTimeOrigin
	// Status is how far the call got.
	Status ToolStatus
	// ExitCode is a command's exit code when the harness reports one.
	ExitCode *int
	// ResponseBytes is the byte length of the text the tool returned, never
	// the text. Nil when the harness gave no response. Privacy: a size only.
	ResponseBytes *int64
	// Subagent is true when a subagent made the call, not the session's main
	// agent. Privacy: a flag only.
	Subagent bool
}

// FilePath is the first file path of a read or edit, or "".
func (e ToolEvent) FilePath() string {
	if len(e.FilePaths) == 0 {
		return ""
	}
	return e.FilePaths[0]
}

// Failed reports whether the call ended in failure.
func (e ToolEvent) Failed() bool { return e.Status == ToolStatusFailed }

// DisplayName is the short name a recorded call shows: the shell tool's own
// name for a command, the skill's name, the MCP tool without its server, and
// the harness's tool name for anything else.
func (e ToolEvent) DisplayName() string {
	switch e.Kind {
	case ToolCallSkill:
		if e.SkillName != "" {
			return e.SkillName
		}
		return "Skill"
	case ToolCallMCP:
		return e.MCPTool
	default:
		return e.ToolName
	}
}

// ToolEventInput is the raw material an adapter turns into ToolEvents.
type ToolEventInput struct {
	Source ToolSource
	// Event is the lifecycle event in Delegient's normalized spelling
	// ("pre-tool-use", "post-tool-use", "post-tool-use-failure") for a hook,
	// and a record type for a transcript or chat event.
	Event string
	// Payload is the harness's own JSON for the hook payload, transcript
	// record or chat event.
	Payload []byte
	// Cwd is the workspace root the caller knows when the payload does not
	// carry one itself (a transcript record states it once, in its header), so
	// the adapter can make the paths it reports relative. Empty when unknown.
	Cwd string
	// Call is the event of the call this record completes, for a transcript
	// whose result record does not name the tool (Copilot): the adapter takes
	// the kind and what may be kept of the result from it. Nil on a first read.
	Call *ToolEvent
}

// ToolEventAdapter turns one harness's raw tool-call input into ToolEvents. One
// adapter per harness (or per family of harnesses sharing a format).
type ToolEventAdapter interface {
	// Harness is the harness this adapter reads.
	Harness() AgentHarness
	// Verified reports whether the adapter's parser was checked against
	// payloads captured from the real harness. An unverified adapter is never
	// used to record anything.
	Verified() bool
	// Extract returns the events one input carries: none when it carries no
	// tool call that is recorded. It never fails the caller on a payload it
	// cannot read; it returns none.
	Extract(in ToolEventInput) []ToolEvent
}
