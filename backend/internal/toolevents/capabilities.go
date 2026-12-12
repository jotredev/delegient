package toolevents

import (
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Support says whether a harness provides something.
type Support string

const (
	// SupportProvided means a registered, verified adapter provides it today.
	SupportProvided Support = "provided"
	// SupportNotYet means the harness could provide it, but no verified adapter
	// exists yet. Reason says what is missing or planned.
	SupportNotYet Support = "not_yet"
	// SupportNotAvailable means the harness exposes no way to get it. Reason says why.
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
	// Kinds are the ToolEvent kinds (domain.ToolCall*) this source records for
	// the harness. Empty unless the source is provided: a source that is not
	// yet verified records nothing.
	Kinds []string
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

func hookNotYet(reason string) src { return src{domain.ToolSourceHook, SupportNotYet, reason, nil} }
func hookNone(reason string) src   { return src{domain.ToolSourceHook, SupportNotAvailable, reason, nil} }
func transcriptNotYet(reason string) src {
	return src{domain.ToolSourceTranscript, SupportNotYet, reason, nil}
}
func transcriptNone(reason string) src {
	return src{domain.ToolSourceTranscript, SupportNotAvailable, reason, nil}
}
func chatNone(reason string) src { return src{domain.ToolSourceChat, SupportNotAvailable, reason, nil} }
func chatProvided(kinds []string, caveat ...string) src {
	return src{Source: domain.ToolSourceChat, Status: SupportProvided, Reason: strings.Join(caveat, ""), Kinds: kinds}
}

// Kind sets, as each adapter records them. Only the kinds an adapter really
// emits are listed.
var (
	kindsClaudeHook = []string{domain.ToolCallCommand, domain.ToolCallMCP, domain.ToolCallRead, domain.ToolCallEdit, domain.ToolCallSearch, domain.ToolCallWeb, domain.ToolCallSubagent, domain.ToolCallSkill}
	kindsCodexRoll  = []string{domain.ToolCallCommand, domain.ToolCallMCP, domain.ToolCallRead, domain.ToolCallEdit, domain.ToolCallWeb, domain.ToolCallSubagent}
	kindsOpenCodeV2 = []string{domain.ToolCallCommand, domain.ToolCallMCP, domain.ToolCallRead, domain.ToolCallEdit, domain.ToolCallSearch, domain.ToolCallWeb, domain.ToolCallSubagent, domain.ToolCallSkill}
	kindsAgy        = []string{domain.ToolCallCommand, domain.ToolCallMCP, domain.ToolCallRead, domain.ToolCallEdit, domain.ToolCallSearch, domain.ToolCallWeb, domain.ToolCallSubagent}
	kindsPi         = []string{domain.ToolCallCommand, domain.ToolCallRead, domain.ToolCallEdit, domain.ToolCallSearch}
	kindsChatClaude = []string{domain.ToolCallCommand, domain.ToolCallMCP, domain.ToolCallRead, domain.ToolCallEdit, domain.ToolCallSearch, domain.ToolCallWeb, domain.ToolCallSubagent, domain.ToolCallSkill, domain.ToolCallOther}
	kindsChatCodex  = []string{domain.ToolCallCommand, domain.ToolCallMCP, domain.ToolCallEdit, domain.ToolCallWeb, domain.ToolCallSubagent, domain.ToolCallOther}
	kindsChatACP    = []string{domain.ToolCallCommand, domain.ToolCallRead, domain.ToolCallEdit, domain.ToolCallSearch, domain.ToolCallWeb, domain.ToolCallOther}
	kindsChatUnreal = []string{domain.ToolCallCommand, domain.ToolCallOther}
)

// allKinds is the canonical order of the kinds.
var allKinds = []string{
	domain.ToolCallCommand, domain.ToolCallMCP, domain.ToolCallRead, domain.ToolCallEdit, domain.ToolCallSearch,
	domain.ToolCallWeb, domain.ToolCallSubagent, domain.ToolCallSkill, domain.ToolCallOther,
}

// Kinds returns the kinds the harness records through any provided source, in
// canonical order, derived from the sources' declarations.
func (c Capabilities) Kinds() []string {
	have := map[string]bool{}
	for _, s := range c.Sources {
		if s.Status == SupportProvided {
			for _, k := range s.Kinds {
				have[k] = true
			}
		}
	}
	out := []string{}
	for _, k := range allKinds {
		if have[k] {
			out = append(out, k)
		}
	}
	return out
}

const (
	// reasonAdapterReady is the reason of a harness whose adapter is written and
	// registered but not verified: it records nothing until a real sample of the
	// harness's own data has been checked against it.
	reasonAdapterReady = "adapter ready, waiting for a real sample to verify"
	reasonClaudeShape  = "Claude-shaped hooks are installed, but no payload from this agent has been captured to verify a parser against"
	reasonNoChatDriver = "the harness has no chat driver"
	// The chat source of a harness that also has a terminal source: the field
	// list shows the terminal source, which is richer; these are the chat caveats.
	reasonChatClaude = "ACP: the kind comes from the ACP tool kind; MCP, skill and subagent calls from Claude's own tool name (mcp__server__tool, Skill, Task); the subagent flag from its parent marker; an exit code only when the terminal reports one; times are when Delegient received the update"
	reasonChatCodex  = "app-server: server, tool, exit code and duration as Codex reports them, plus the size of an MCP result; web search is recorded as web; times are when Delegient received the item, the end is the start plus Codex's duration"
	reasonChatACP    = "ACP: kinds from the ACP tool kind (command, read, edit, search, web, other); an MCP tool, skill or subagent is not told apart; an exit code only when the agent reports one; times are when Delegient received the update"
	reasonChatNone   = "chat sessions only through ACP; TUI sessions report no tool data"
)

// declared is every harness's declaration. A harness not listed here has none,
// which the test over domain.AllHarnesses forbids.
var declared = []Capabilities{
	claudeCodeCapabilities(),
	codexCapabilities(),
	capChat(domain.HarnessGrok, GroupClaudeShape, hookNotYet(reasonClaudeShape), transcriptNotYet("usage parser reads the transcript; no tool extractor")),
	capsOf(domain.HarnessContinue, GroupClaudeShape, hookNotYet(reasonClaudeShape)),
	capsOf(domain.HarnessMiniMaxCode, GroupClaudeShape, hookNotYet(reasonClaudeShape+"; its wrapper also forwards agent_id for child tools")),
	capChat(domain.HarnessKimchi, GroupClaudeShape, hookNotYet(reasonClaudeShape+"; the failure event is spelled PostToolUseFail"), transcriptNotYet("pi-family JSONL, no tool extractor")),
	capChat(domain.HarnessKimi, GroupClaudeShape, hookNotYet(reasonClaudeShape), transcriptNotYet("wire.jsonl, no tool extractor")),
	capChat(domain.HarnessCommandCode, GroupClaudeShape, hookNotYet(reasonClaudeShape)),
	capsOf(domain.HarnessAuggie, GroupClaudeShape, hookNotYet(reasonClaudeShape)),
	capsOf(domain.HarnessOpenHands, GroupClaudeShape, hookNotYet("the agent supports tool hooks but Delegient installs only session and prompt hooks"), transcriptNotYet("session import exists, no tool extractor")),
	capChat(domain.HarnessCursor, GroupCursor,
		hookNotYet(reasonAdapterReady+": reads postToolUse and postToolUseFailure (call id, tool, command, result, duration); the shell and MCP before/after hooks are skipped because they carry no call id and would record each call twice; an MCP call's server is not named by Cursor"),
		transcriptNotYet("the agent transcripts name each tool and its input keys but carry no call id, time or result")),
	capsOf(domain.HarnessGemini, GroupSingleEvent, hookNotYet(reasonAdapterReady+": reads AfterTool, the only tool hook installed; it has no start time (a call is an instant at the hook's timestamp) and no call id (Delegient derives one from the session, timestamp and tool)"), transcriptNotYet("the chat recording is read for sessions; the local ones hold no tool call, so no tool extractor was written"), chatNone(reasonNoChatDriver)),
	agyCapabilities(),
	capsOf(domain.HarnessOpenInterpreter, GroupSingleEvent, hookNotYet("only post_tool_use is installed: no start time")),
	capsOf(domain.HarnessCline, GroupSingleEvent, hookNotYet("only PreToolUse is installed: no result, no end"), transcriptNotYet("task store holds the messages; no tool extractor")),
	capsOf(domain.HarnessKiro, GroupSingleEvent, hookNotYet("only preToolUse is installed: no result, no end")),
	capsOf(domain.HarnessMemcode, GroupSingleEvent, hookNotYet("only pre_tool_use is installed: no result, no end"), transcriptNotYet("import wire carries tool use ids; no tool extractor")),
	capChat(domain.HarnessCopilot, GroupSingleEvent, transcriptNotYet(reasonAdapterReady+": reads tool.execution_start and tool.execution_complete from events.jsonl, but no usage source tails that file yet"), hookNotYet("preToolUse is mapped to permission requests only: no result, no call id")),
	capChat(domain.HarnessOpenCode, GroupPlugin, transcriptNotYet(reasonAdapterReady+": reads the tool parts of the part table of opencode.db; the usage reader would also need a cursor on the part's update time, since a tool part is rewritten in place"), hookNotYet("the plugin forwards only a session activity ping, not the tool")),
	openCodeV2Capabilities(),
	capsOf(domain.HarnessMiMoCode, GroupPlugin, hookNotYet("the plugin forwards only a session activity ping, not the tool; its tool.execute hooks could forward the name, call id, a command and a result size, but no MiMo Code payload was available to write or verify that against")),
	capsOf(domain.HarnessKilocode, GroupPlugin, transcriptNotYet(reasonAdapterReady+": reads the tool parts of Kilo Code's global SQLite, which keeps OpenCode's part schema; the usage reader would also need a cursor on the part's update time"), hookNotYet("the plugin does not use the tool events")),
	capChat(domain.HarnessOMP, GroupPlugin, hookNotYet("the extension forwards tool approvals only"), transcriptNotYet(reasonAdapterReady+": the pi-family reader is wired but only pi's own sessions were available")),
	piCapabilities(),
	capsOf(domain.HarnessPrimeAgent, GroupPlugin, hookNotYet("the extension installs no tool events"), transcriptNotYet(reasonAdapterReady+": the pi-family reader is wired but only pi's own sessions were available")),
	capsOf(domain.HarnessMastraCode, GroupPlugin, hookNotYet("the hook script forwards lifecycle events only; Mastra Code's own tool hooks could be added, but no payload from it was available to write or verify an adapter against")),
	capsOf(domain.HarnessTau, GroupPlugin, hookNotYet("the extension observes lifecycle only; its tool events were not inspected and no Tau session was available to write or verify an adapter against"), transcriptNotYet("history reader exists, no tool extractor")),
	capChat(domain.HarnessDroid, GroupTranscript, hookNone("lifecycle hooks only"), transcriptNotYet("sessions/*.jsonl, no tool extractor")),
	capChat(domain.HarnessQwen, GroupTranscript, hookNotYet("no tool hook installed; the agent is a Gemini fork whose hooks could be added"), transcriptNotYet("chat JSONL, no tool extractor")),
	capsOf(domain.HarnessAider, GroupTranscript, hookNone("no hooks"), transcriptNotYet("text history only; tool use is limited to shell commands")),
	capsOf(domain.HarnessCrush, GroupTranscript, hookNone("no tool hooks"), transcriptNotYet("SQLite store, no tool extractor")),
	capsOf(domain.HarnessFX, GroupTranscript, hookNone("no hooks"), transcriptNotYet("events log, no tool extractor")),
	capsOf(domain.HarnessGoose, GroupTranscript, hookNone("lifecycle hooks only"), transcriptNone("the usage ledger holds tokens only")),
	capsOf(domain.HarnessVibe, GroupTranscript, hookNone("session id capture only"), transcriptNotYet("interaction logs, unverified")),
	capChat(domain.HarnessDeepSeek, GroupTranscript, hookNone("no hooks"), transcriptNotYet("history reader exists, no tool extractor")),
	capsOf(domain.HarnessCodewhale, GroupTranscript, hookNone("lifecycle outbox only"), transcriptNotYet("store and outbox exist; tool events unverified")),
	capUnrealChat(domain.HarnessUnreal, GroupChatOnly, hookNone("compiled in; chat only")),
	capsOf(domain.HarnessStakpak, GroupNoSource, hookNone("the agent has no external hook surface")),
	capChat(domain.HarnessHermes, GroupNoSource, hookNone("the TUI has no native hooks")),
	capChat(domain.HarnessDockerAgent, GroupNoSource, hookNone("TUI sessions expose no hooks")),
	capsOf(domain.HarnessMuse, GroupNoSource, hookNone("tool hooks are deliberately not installed: they would reactivate an idle session")),
	capsOf(domain.HarnessAmp, GroupNoSource, hookNone("system-prompt plugin only, no tool events")),
	capsOf(domain.HarnessAutohand, GroupNoSource, hookNone("session, prompt, permission and stop hooks only")),
	capsOf(domain.HarnessDevin, GroupNoSource, hookNone("session, prompt and stop hooks only")),
}

// capsOf builds the declaration of a harness that provides nothing yet: every
// field takes the status of the harness as a whole and the reason of its best
// source.
func capsOf(h domain.AgentHarness, group string, sources ...src) Capabilities {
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
			{Source: domain.ToolSourceHook, Status: SupportProvided, Kinds: kindsClaudeHook},
			{Source: domain.ToolSourceTranscript, Status: SupportNotYet, Reason: "the session transcript is read for usage, not for tool calls"},
			chatProvided(kindsChatClaude, reasonChatClaude),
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

func codexCapabilities() Capabilities { //nolint:dupl // per-harness field tables share one shape by design; each line is a distinct field
	rollout := func(f Field, reason string) FieldSupport {
		return FieldSupport{Field: f, Status: SupportProvided, Source: domain.ToolSourceTranscript, Reason: reason}
	}
	return Capabilities{
		Harness: domain.HarnessCodex, Group: GroupCodex, Status: SupportProvided,
		Sources: []SourceSupport{
			{Source: domain.ToolSourceHook, Status: SupportNotYet, Reason: "the hooks match spawn_agent only and drive the activity state; tool calls come from the rollout, which carries every tool with real times"},
			{Source: domain.ToolSourceTranscript, Status: SupportProvided, Kinds: kindsCodexRoll},
			chatProvided(kindsChatCodex, reasonChatCodex),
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

func openCodeV2Capabilities() Capabilities { //nolint:dupl // per-harness field tables share one shape by design; each line is a distinct field
	db := func(f Field, reason string) FieldSupport {
		return FieldSupport{Field: f, Status: SupportProvided, Source: domain.ToolSourceTranscript, Reason: reason}
	}
	return Capabilities{
		Harness: domain.HarnessOpenCodeV2, Group: GroupPlugin, Status: SupportProvided,
		Sources: []SourceSupport{
			{Source: domain.ToolSourceHook, Status: SupportNotYet, Reason: "the plugin forwards the tool name and id only; the database carries every tool with real times"},
			{Source: domain.ToolSourceTranscript, Status: SupportProvided, Kinds: kindsOpenCodeV2},
			chatProvided(kindsChatACP, reasonChatACP),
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

func piCapabilities() Capabilities {
	file := func(f Field, reason string) FieldSupport {
		return FieldSupport{Field: f, Status: SupportProvided, Source: domain.ToolSourceTranscript, Reason: reason}
	}
	return Capabilities{
		Harness: domain.HarnessPi, Group: GroupPlugin, Status: SupportProvided,
		Sources: []SourceSupport{
			{Source: domain.ToolSourceHook, Status: SupportNotYet, Reason: "the extension installs no tool events; the session file carries every tool call with its id and times"},
			{Source: domain.ToolSourceTranscript, Status: SupportProvided, Kinds: kindsPi},
			chatProvided(kindsChatACP, reasonChatACP),
		},
		Fields: []FieldSupport{
			file(FieldID, "the call id pi wrote, which its result names too; a repeated read of the file does not duplicate a call"),
			file(FieldKind, "command (bash), read, edit (edit, write) and search (grep, find, ls); the last three are pi's documented built-ins, not yet seen in a real session; other tools are not recorded"),
			file(FieldToolName, ""),
			{Field: FieldMCP, Status: SupportNotYet, Reason: "pi has no built-in MCP client; a tool named mcp__server__tool would be split, but none was seen in a real session"},
			file(FieldCommand, ""),
			file(FieldOutputExcerpt, "commands only"),
			file(FieldFilePaths, "one path per read or edit, taken from the call because the result names none; a result whose call was not seen (the daemon restarted between the two) is not recorded"),
			file(FieldStartedAt, "the time pi stamped when it saved the model's response that made the call; the tool itself is not stamped when it starts"),
			file(FieldEndedAt, "the time pi stamped on the tool's result"),
			file(FieldStatus, "ok or failed from the result's error flag; running until the result is written"),
			file(FieldExitCode, "commands only, and only for a failed command: pi writes it as the last line of the output, a successful command reports none"),
			{Field: FieldResponseBytes, Status: SupportNotYet, Reason: "MCP calls only, and pi has no built-in MCP client"},
			{Field: FieldSubagent, Status: SupportNotAvailable, Reason: "pi runs no subagents and its records mark none"},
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
			{Source: domain.ToolSourceTranscript, Status: SupportProvided, Kinds: kindsAgy},
			chatProvided(kindsChatACP, reasonChatACP),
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

// chatField builds a field the chat source provides.
func chatField(f Field, reason string) FieldSupport {
	return FieldSupport{Field: f, Status: SupportProvided, Source: domain.ToolSourceChat, Reason: reason}
}

// chatFieldNone builds a field the chat source cannot provide.
func chatFieldNone(f Field, reason string) FieldSupport {
	return FieldSupport{Field: f, Status: SupportNotAvailable, Reason: reason}
}

// acpChatFields declares what an ACP chat driver gives, for an agent that is not
// Claude's: the protocol's tool kind, locations, status and the raw input and
// output the driver reduces to a command, an excerpt and a size.
func acpChatFields() []FieldSupport {
	return []FieldSupport{
		chatField(FieldID, "the id Delegient gave the activity, stable across updates of one call"),
		chatField(FieldKind, "command (execute), read, edit (edit, delete, move), search, web (fetch) and other, from the ACP tool kind; reasoning (think) is not a call. An MCP tool, a skill or a subagent is not told apart: this agent's ACP updates carry no marker for them, so they are recorded as other and never guessed"),
		chatField(FieldToolName, "the ACP tool kind (execute, read, search...); the agent's own tool name is not sent"),
		chatFieldNone(FieldMCP, "ACP does not say that a tool belongs to an MCP server; only Claude's ACP adapter names its tools mcp__server__tool"),
		chatField(FieldCommand, "the command the agent sent in the tool input (command or cmd); empty when the agent sends it in another shape"),
		chatField(FieldOutputExcerpt, "commands only; the output the agent sent, head and tail"),
		chatField(FieldFilePaths, "the locations the agent reports for a read or an edit, one row per path; an agent that sends none records the call without a path"),
		chatField(FieldStartedAt, "the time Delegient received the call's first update; ACP carries no timestamps"),
		chatField(FieldEndedAt, "the time Delegient received the call's last update; a running call has none"),
		chatField(FieldStatus, "ok or failed from the ACP status; running while in flight; unknown when the call was cancelled or recovered after a restart"),
		chatField(FieldExitCode, "commands only, and only when the agent reports one (a terminal exit or OpenCode's shell metadata); many agents send none"),
		chatFieldNone(FieldResponseBytes, "MCP calls are not identified for this agent, and the size is recorded for MCP calls only"),
		chatFieldNone(FieldSubagent, "this agent's ACP updates carry no subagent marker"),
	}
}

// capChat declares a harness whose only provided source is its chat driver. The
// other sources are as declared; every field comes from chat.
func capChat(h domain.AgentHarness, group string, others ...src) Capabilities {
	return Capabilities{
		Harness: h, Group: group, Status: SupportProvided,
		Sources: append(append([]src{}, others...), chatProvided(kindsChatACP)),
		Fields:  acpChatFields(),
	}
}

// capUnrealChat declares the Unreal agent, whose chat driver is compiled in and
// reports its own tools: a shell command and the rest by name.
func capUnrealChat(h domain.AgentHarness, group string, others ...src) Capabilities {
	none := func(f Field) FieldSupport {
		return chatFieldNone(f, "the Unreal agent's tool events do not carry it")
	}
	return Capabilities{
		Harness: h, Group: group, Status: SupportProvided,
		Sources: append(append([]src{}, others...), chatProvided(kindsChatUnreal)),
		Fields: []FieldSupport{
			chatField(FieldID, "the id Delegient gave the activity"),
			chatField(FieldKind, "command for its shell tool and other for every other tool; none is recorded as MCP"),
			chatField(FieldToolName, "the agent's own tool name"),
			none(FieldMCP),
			{Field: FieldCommand, Status: SupportNotYet, Reason: "the tool arguments arrive as a JSON string that is not read yet"},
			none(FieldOutputExcerpt),
			none(FieldFilePaths),
			chatField(FieldStartedAt, "the time Delegient received the call"),
			chatField(FieldEndedAt, "the time Delegient received the call's result"),
			chatField(FieldStatus, "ok or failed from the tool's own error"),
			none(FieldExitCode),
			none(FieldResponseBytes),
			none(FieldSubagent),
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
