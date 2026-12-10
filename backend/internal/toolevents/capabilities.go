package toolevents

import "github.com/aoagents/agent-orchestrator/backend/internal/domain"

// Support says whether a harness provides something.
type Support string

const (
	// SupportProvided: a registered, verified adapter provides it today.
	SupportProvided Support = "provided"
	// SupportNotYet: the harness could provide it, but no verified adapter
	// exists yet. Reason says what is missing or planned.
	SupportNotYet Support = "not_yet"
	// SupportNotAvailable: the harness exposes no way to get it. Reason says why.
	SupportNotAvailable Support = "not_available"
)

// Field names a field of the tool-event contract.
type Field string

// Fields lists every field of domain.ToolEvent a harness can report, in the
// order they are declared.
const (
	FieldID            Field = "id"
	FieldKind          Field = "kind"
	FieldToolName      Field = "tool_name"
	FieldMCP           Field = "mcp"
	FieldCommand       Field = "command"
	FieldOutputExcerpt Field = "output_excerpt"
	FieldFilePaths     Field = "file_paths"
	FieldStartedAt     Field = "started_at"
	FieldEndedAt       Field = "ended_at"
	FieldStatus        Field = "status"
	FieldExitCode      Field = "exit_code"
	FieldResponseBytes Field = "response_bytes"
	FieldSubagent      Field = "subagent"
)

var allFields = []Field{
	FieldID, FieldKind, FieldToolName, FieldMCP, FieldCommand, FieldOutputExcerpt, FieldFilePaths,
	FieldStartedAt, FieldEndedAt, FieldStatus, FieldExitCode, FieldResponseBytes, FieldSubagent,
}

// SourceSupport is what one source (hook, transcript, chat) gives a harness.
type SourceSupport struct {
	Source domain.ToolSource
	Status Support
	// Reason is empty when provided; otherwise a short why or the plan.
	Reason string
}

// FieldSupport is whether, and from which source, a harness fills one field.
type FieldSupport struct {
	Field  Field
	Status Support
	// Source is where a provided field comes from; empty otherwise.
	Source domain.ToolSource
	// Reason is the caveat of a provided field or the why of an unavailable one.
	Reason string
}

// Capabilities declares what a harness reports about its tool calls, so the app
// can say "this agent does not report X" instead of showing nothing.
type Capabilities struct {
	Harness domain.AgentHarness
	// Group is the adapter family from the issue-51 plan (G1..G8).
	Group string
	// Status is provided when any source is, else not_yet when any could be,
	// else not_available.
	Status  Support
	Sources []SourceSupport
	Fields  []FieldSupport
}

// Group names, from the adapter families of issue #51.
const (
	GroupClaudeShape = "G1 Claude-shaped hooks"
	GroupCodex       = "G2 Codex"
	GroupCursor      = "G3 Cursor events"
	GroupSingleEvent = "G4 single-event hooks"
	GroupPlugin      = "G5 JS plugin or extension"
	GroupChatOnly    = "G6 ACP chat"
	GroupTranscript  = "G7 transcript only"
	GroupNoSource    = "G8 no source"
)

type src = SourceSupport

func hookNotYet(reason string) src { return src{domain.ToolSourceHook, SupportNotYet, reason} }
func hookNone(reason string) src   { return src{domain.ToolSourceHook, SupportNotAvailable, reason} }
func transcriptNotYet(reason string) src {
	return src{domain.ToolSourceTranscript, SupportNotYet, reason}
}
func transcriptNone(reason string) src {
	return src{domain.ToolSourceTranscript, SupportNotAvailable, reason}
}
func chatNotYet(reason string) src { return src{domain.ToolSourceChat, SupportNotYet, reason} }

const (
	reasonClaudeShape = "Claude-shaped hooks are installed, but no payload from this agent has been captured to verify a parser against"
	reasonChat        = "chat activities exist but are not yet mapped onto the contract (the ACP classifier is wrong for read, search and fetch tools)"
	reasonChatNone    = "chat sessions only through ACP; TUI sessions report no tool data"
)

// declared is every harness's declaration. A harness not listed here has none,
// which the test over domain.AllHarnesses forbids.
var declared = []Capabilities{
	claudeCodeCapabilities(),
	codexCapabilities(),
	cap(domain.HarnessGrok, GroupClaudeShape, hookNotYet(reasonClaudeShape), transcriptNotYet("usage parser reads the transcript; no tool extractor"), chatNotYet(reasonChat)),
	cap(domain.HarnessContinue, GroupClaudeShape, hookNotYet(reasonClaudeShape)),
	cap(domain.HarnessMiniMaxCode, GroupClaudeShape, hookNotYet(reasonClaudeShape+"; its wrapper also forwards agent_id for child tools")),
	cap(domain.HarnessKimchi, GroupClaudeShape, hookNotYet(reasonClaudeShape+"; the failure event is spelled PostToolUseFail"), transcriptNotYet("pi-family JSONL, no tool extractor"), chatNotYet(reasonChat)),
	cap(domain.HarnessKimi, GroupClaudeShape, hookNotYet(reasonClaudeShape), transcriptNotYet("wire.jsonl, no tool extractor"), chatNotYet(reasonChat)),
	cap(domain.HarnessCommandCode, GroupClaudeShape, hookNotYet(reasonClaudeShape), chatNotYet(reasonChat)),
	cap(domain.HarnessAuggie, GroupClaudeShape, hookNotYet(reasonClaudeShape)),
	cap(domain.HarnessOpenHands, GroupClaudeShape, hookNotYet("the agent supports tool hooks but Delegient installs only session and prompt hooks"), transcriptNotYet("session import exists, no tool extractor")),
	cap(domain.HarnessCursor, GroupCursor,
		hookNotYet("shell and MCP before/after hooks carry command and result under their own field names; needs its own adapter"),
		transcriptNotYet("cursor store is read for sessions, no tool extractor"), chatNotYet(reasonChat)),
	cap(domain.HarnessGemini, GroupSingleEvent, hookNotYet("only AfterTool is installed: no start time and no tool id"), transcriptNotYet("session import exists, no tool extractor"), chatNotYet(reasonChat)),
	agyCapabilities(),
	cap(domain.HarnessOpenInterpreter, GroupSingleEvent, hookNotYet("only post_tool_use is installed: no start time")),
	cap(domain.HarnessCline, GroupSingleEvent, hookNotYet("only PreToolUse is installed: no result, no end"), transcriptNotYet("task store holds the messages; no tool extractor")),
	cap(domain.HarnessKiro, GroupSingleEvent, hookNotYet("only preToolUse is installed: no result, no end")),
	cap(domain.HarnessMemcode, GroupSingleEvent, hookNotYet("only pre_tool_use is installed: no result, no end"), transcriptNotYet("import wire carries tool use ids; no tool extractor")),
	cap(domain.HarnessCopilot, GroupSingleEvent, hookNotYet("preToolUse is mapped to permission requests only: no result"), transcriptNotYet("events.jsonl carries tool calls and results; no tool extractor"), chatNotYet(reasonChat)),
	cap(domain.HarnessOpenCode, GroupPlugin, hookNotYet("the plugin forwards only a session activity ping, not the tool"), transcriptNotYet("OpenCode 1 keeps tool calls in the part table of opencode.db, which the usage reader already opens for token usage; no OpenCode 1 database was captured to verify a tool parser against"), chatNotYet(reasonChat)),
	openCodeV2Capabilities(),
	cap(domain.HarnessMiMoCode, GroupPlugin, hookNotYet("the plugin forwards only a session activity ping, not the tool")),
	cap(domain.HarnessKilocode, GroupPlugin, hookNotYet("the plugin does not use the tool events"), transcriptNotYet("global SQLite is read for sessions, no tool extractor")),
	cap(domain.HarnessOMP, GroupPlugin, hookNotYet("the extension forwards tool approvals only"), transcriptNotYet("pi-family JSONL, no tool extractor"), chatNotYet(reasonChat)),
	cap(domain.HarnessPi, GroupPlugin, hookNotYet("the extension installs no tool events"), transcriptNotYet("pi session JSONL, no tool extractor"), chatNotYet(reasonChat)),
	cap(domain.HarnessPrimeAgent, GroupPlugin, hookNotYet("the extension installs no tool events"), transcriptNotYet("pi-family JSONL, no tool extractor")),
	cap(domain.HarnessMastraCode, GroupPlugin, hookNotYet("the hook script forwards lifecycle events only; tool events are unverified")),
	cap(domain.HarnessTau, GroupPlugin, hookNotYet("the extension observes lifecycle only"), transcriptNotYet("history reader exists, no tool extractor")),
	cap(domain.HarnessDroid, GroupTranscript, hookNone("lifecycle hooks only"), transcriptNotYet("sessions/*.jsonl, no tool extractor"), chatNotYet(reasonChat)),
	cap(domain.HarnessQwen, GroupTranscript, hookNotYet("no tool hook installed; the agent is a Gemini fork whose hooks could be added"), transcriptNotYet("chat JSONL, no tool extractor"), chatNotYet(reasonChat)),
	cap(domain.HarnessAider, GroupTranscript, hookNone("no hooks"), transcriptNotYet("text history only; tool use is limited to shell commands")),
	cap(domain.HarnessCrush, GroupTranscript, hookNone("no tool hooks"), transcriptNotYet("SQLite store, no tool extractor")),
	cap(domain.HarnessFX, GroupTranscript, hookNone("no hooks"), transcriptNotYet("events log, no tool extractor")),
	cap(domain.HarnessGoose, GroupTranscript, hookNone("lifecycle hooks only"), transcriptNone("the usage ledger holds tokens only")),
	cap(domain.HarnessVibe, GroupTranscript, hookNone("session id capture only"), transcriptNotYet("interaction logs, unverified")),
	cap(domain.HarnessDeepSeek, GroupTranscript, hookNone("no hooks"), transcriptNotYet("history reader exists, no tool extractor"), chatNotYet(reasonChat)),
	cap(domain.HarnessCodewhale, GroupTranscript, hookNone("lifecycle outbox only"), transcriptNotYet("store and outbox exist; tool events unverified")),
	cap(domain.HarnessUnreal, GroupChatOnly, hookNone("compiled in; chat only"), chatNotYet(reasonChat)),
	cap(domain.HarnessStakpak, GroupNoSource, hookNone("the agent has no external hook surface")),
	cap(domain.HarnessHermes, GroupNoSource, hookNone("the TUI has no native hooks"), chatNotYet("ACP chat only; "+reasonChat)),
	cap(domain.HarnessDockerAgent, GroupNoSource, hookNone("TUI sessions expose no hooks"), chatNotYet(reasonChat)),
	cap(domain.HarnessMuse, GroupNoSource, hookNone("tool hooks are deliberately not installed: they would reactivate an idle session")),
	cap(domain.HarnessAmp, GroupNoSource, hookNone("system-prompt plugin only, no tool events")),
	cap(domain.HarnessAutohand, GroupNoSource, hookNone("session, prompt, permission and stop hooks only")),
	cap(domain.HarnessDevin, GroupNoSource, hookNone("session, prompt and stop hooks only")),
}

// cap builds the declaration of a harness that provides nothing yet: every
// field takes the status of the harness as a whole and the reason of its best
// source.
func cap(h domain.AgentHarness, group string, sources ...src) Capabilities {
	c := Capabilities{Harness: h, Group: group, Sources: sources, Status: SupportNotAvailable}
	reason := ""
	for _, s := range sources {
		if s.Status == SupportNotYet && c.Status != SupportNotYet {
			c.Status, reason = SupportNotYet, s.Reason
		}
		if c.Status == SupportNotAvailable && reason == "" {
			reason = s.Reason
		}
	}
	for _, f := range allFields {
		c.Fields = append(c.Fields, FieldSupport{Field: f, Status: c.Status, Reason: reason})
	}
	return c
}

func claudeCodeCapabilities() Capabilities {
	hook := func(f Field, reason string) FieldSupport {
		return FieldSupport{Field: f, Status: SupportProvided, Source: domain.ToolSourceHook, Reason: reason}
	}
	return Capabilities{
		Harness: domain.HarnessClaudeCode, Group: GroupClaudeShape, Status: SupportProvided,
		Sources: []SourceSupport{
			{Source: domain.ToolSourceHook, Status: SupportProvided},
			{Source: domain.ToolSourceTranscript, Status: SupportNotYet, Reason: "the session transcript is read for usage, not for tool calls"},
			{Source: domain.ToolSourceChat, Status: SupportNotYet, Reason: reasonChat},
		},
		Fields: []FieldSupport{
			hook(FieldID, ""),
			hook(FieldKind, "command, mcp, skill, read, edit, search, web and subagent; other tools such as TodoWrite are not recorded"),
			hook(FieldToolName, ""),
			hook(FieldMCP, ""),
			hook(FieldCommand, ""),
			hook(FieldOutputExcerpt, "commands only"),
			hook(FieldFilePaths, "one path per read or edit"),
			hook(FieldStartedAt, "the time Delegient received the hook; Claude Code sends none"),
			hook(FieldEndedAt, "the time Delegient received the hook; Claude Code sends none"),
			hook(FieldStatus, ""),
			hook(FieldExitCode, "when the Bash response reports one"),
			hook(FieldResponseBytes, "MCP calls only"),
			hook(FieldSubagent, "known from the hook; recorded for MCP calls only"),
		},
	}
}

func codexCapabilities() Capabilities {
	rollout := func(f Field, reason string) FieldSupport {
		return FieldSupport{Field: f, Status: SupportProvided, Source: domain.ToolSourceTranscript, Reason: reason}
	}
	return Capabilities{
		Harness: domain.HarnessCodex, Group: GroupCodex, Status: SupportProvided,
		Sources: []SourceSupport{
			{Source: domain.ToolSourceHook, Status: SupportNotYet, Reason: "the hooks match spawn_agent only and drive the activity state; tool calls come from the rollout, which carries every tool with real times"},
			{Source: domain.ToolSourceTranscript, Status: SupportProvided},
			{Source: domain.ToolSourceChat, Status: SupportNotYet, Reason: "app-server items map commands, MCP calls and file changes, but web search is classified as a command"},
		},
		Fields: []FieldSupport{
			rollout(FieldID, "the item id Codex wrote; a repeated read of the rollout does not duplicate a call"),
			rollout(FieldKind, "command, mcp, edit, read (view_image), web (web search) and subagent; reasoning, messages and sleeps are not recorded"),
			rollout(FieldToolName, "exec_command for a shell command and apply_patch for a patch: the rollout item does not name the tool, so Delegient does"),
			rollout(FieldMCP, ""),
			rollout(FieldCommand, "the real command, also when the agent ran it from Codex code mode (the code itself is never kept)"),
			rollout(FieldOutputExcerpt, "commands only"),
			rollout(FieldFilePaths, "one row per file of a patch; image views are recorded as reads"),
			rollout(FieldStartedAt, "the time Codex stamped; only finished calls are written, so a running call is not visible"),
			rollout(FieldEndedAt, "the time Codex stamped"),
			rollout(FieldStatus, "ok or failed; a call interrupted before it finished writes no record"),
			rollout(FieldExitCode, "commands only; absent when Codex gave none"),
			rollout(FieldResponseBytes, "MCP calls only, the text blocks of the result"),
			rollout(FieldSubagent, "true for calls read from a subagent's own rollout"),
		},
	}
}

func openCodeV2Capabilities() Capabilities {
	db := func(f Field, reason string) FieldSupport {
		return FieldSupport{Field: f, Status: SupportProvided, Source: domain.ToolSourceTranscript, Reason: reason}
	}
	return Capabilities{
		Harness: domain.HarnessOpenCodeV2, Group: GroupPlugin, Status: SupportProvided,
		Sources: []SourceSupport{
			{Source: domain.ToolSourceHook, Status: SupportNotYet, Reason: "the plugin forwards the tool name and id only; the database carries every tool with real times"},
			{Source: domain.ToolSourceTranscript, Status: SupportProvided},
			{Source: domain.ToolSourceChat, Status: SupportNotYet, Reason: reasonChat},
		},
		Fields: []FieldSupport{
			db(FieldID, "the call id OpenCode wrote; a repeated read of the same row does not duplicate a call"),
			db(FieldKind, "command, mcp, read, edit, search, web, skill and subagent; names other than shell, read, write, glob and grep are mapped from OpenCode's documented tool names, not yet seen in a captured database; other tools (todo list, questions) are not recorded"),
			db(FieldToolName, ""),
			db(FieldMCP, "OpenCode names an MCP tool <server>_<tool>; the first underscore is taken as the boundary, so a server name with an underscore splits wrongly"),
			db(FieldCommand, ""),
			db(FieldOutputExcerpt, "commands only"),
			db(FieldFilePaths, "one path per read or edit; a patch that names its files only inside its text is not recorded"),
			db(FieldStartedAt, "the time OpenCode ran the call"),
			db(FieldEndedAt, "the time OpenCode stamped; a call still running has none"),
			db(FieldStatus, "ok or failed; running while the call is in flight; unknown when the response ended with the call unfinished"),
			db(FieldExitCode, "commands only; absent when the call never ran"),
			db(FieldResponseBytes, "MCP calls only, the text blocks of the result"),
			db(FieldSubagent, "true for calls read from a child session of the session"),
		},
	}
}

func agyCapabilities() Capabilities {
	db := func(f Field, reason string) FieldSupport {
		return FieldSupport{Field: f, Status: SupportProvided, Source: domain.ToolSourceTranscript, Reason: reason}
	}
	return Capabilities{
		Harness: domain.HarnessAgy, Group: GroupSingleEvent, Status: SupportProvided,
		Sources: []SourceSupport{
			{Source: domain.ToolSourceHook, Status: SupportNotYet, Reason: "only PostToolUse is installed and it has no start time; the conversation database carries every tool with real times"},
			{Source: domain.ToolSourceTranscript, Status: SupportProvided},
			{Source: domain.ToolSourceChat, Status: SupportNotYet, Reason: reasonChat},
		},
		Fields: []FieldSupport{
			db(FieldID, "the call id agy wrote; a repeated read of the same step does not duplicate a call. Two steps of one conversation can reuse an id, then the later one wins"),
			db(FieldKind, "command, mcp, read, edit, search, web and subagent; planning and messaging tools (tasks, steps, timers, messages, questions) are not recorded"),
			db(FieldToolName, ""),
			db(FieldMCP, "agy's call_mcp_tool names the server and the tool in its arguments"),
			db(FieldCommand, ""),
			db(FieldOutputExcerpt, "commands only; absent for a command run in the background and for a result agy later cleared"),
			db(FieldFilePaths, "one path per read or edit"),
			db(FieldStartedAt, "the time agy began to run the call (after any permission wait)"),
			db(FieldEndedAt, "the time the call reached its final state; a call still running has none"),
			db(FieldStatus, "ok or failed; running while the call is in flight; unknown when the user cancelled it or agy rejected it as invalid"),
			db(FieldExitCode, "commands only; absent for a command run in the background, cancelled or failed before it ran"),
			db(FieldResponseBytes, "MCP calls only, the text agy handed back to the model"),
			{Field: FieldSubagent, Status: SupportNotYet, Reason: "a step carries no subagent mark; agy appears to run a subagent as its own conversation (its subagent tools take conversation ids), which is not bound to the session, so its calls are not read"},
		},
	}
}

// All returns every harness's declaration, in the order of domain.AllHarnesses.
func All() []Capabilities {
	by := make(map[domain.AgentHarness]Capabilities, len(declared))
	for _, c := range declared {
		by[c.Harness] = c
	}
	out := make([]Capabilities, 0, len(domain.AllHarnesses))
	for _, h := range domain.AllHarnesses {
		if c, ok := by[h]; ok {
			out = append(out, c)
		}
	}
	return out
}
