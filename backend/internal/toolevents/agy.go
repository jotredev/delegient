package toolevents

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Agy reads the tool steps of an Antigravity (`agy`) conversation database. The
// per-conversation SQLite file the usage parser already opens for token counts
// has a `steps` table with one row per step; a tool call is the row of step
// type 132. Its `metadata` blob carries the call (agy's own id, the tool name,
// the arguments as JSON) and the times of every state it went through, its
// `step_payload` blob the result. The database, not the PostToolUse hook, is the
// source: it has real start and end times for every call, it needs no process
// per call, and the hook has neither a start nor a call id.
//
// DecodeAgyStep turns the two blobs into an AgyStep, the small record that
// crosses into the usage parser's chunk; Extract turns an AgyStep into a
// ToolEvent. A step is rewritten in place while it runs, so the same call can be
// extracted several times in different states; the call id makes that safe.
//
// Privacy: only a command's text and output, paths, names and the size of an MCP
// result are decoded. The arguments of every other tool, the text a tool
// returned and the model's own text never leave DecodeAgyStep.
type Agy struct{}

// Harness implements domain.ToolEventAdapter.
func (Agy) Harness() domain.AgentHarness { return domain.HarnessAgy }

// Verified implements domain.ToolEventAdapter. The parser is tested against
// fixtures that keep the table layout, protobuf field numbers, nesting, enum
// values and timestamp encoding of the conversation databases written by agy
// 1.5.27 (content invented).
func (Agy) Verified() bool { return true }

// AgyStepEvent is the record type of an AgyStep.
const AgyStepEvent = "step"

// AgyToolStepType is the `steps.step_type` of a tool call.
const AgyToolStepType = 132

// Protobuf layout of a tool step, as observed in agy 1.5.27 databases.
const (
	// metadata blob.
	agyMetaCreated  protowire.Number = 1  // Timestamp: the model finished writing the call
	agyMetaCall     protowire.Number = 4  // the call: id, name, arguments
	agyMetaEnded    protowire.Number = 8  // Timestamp: the step reached its final state
	agyMetaHistory  protowire.Number = 26 // one entry per state the step went through
	agyMetaStarted  protowire.Number = 32 // Timestamp: the step began to run
	agyCallID       protowire.Number = 1
	agyCallName     protowire.Number = 2
	agyCallArgs     protowire.Number = 3
	agyHistoryEntry protowire.Number = 1 // {1: state, 2: Timestamp}
	agyTimeSeconds  protowire.Number = 1
	agyTimeNanos    protowire.Number = 2

	// step_payload blob: .140 (tool result) .2.
	agyPayloadResult   protowire.Number = 140
	agyResultBody      protowire.Number = 2
	agyBodyText        protowire.Number = 1 // the text the model reads back
	agyBodyRender      protowire.Number = 3
	agyRenderTerminal  protowire.Number = 10
	agyTerminalRun     protowire.Number = 3
	agyTerminalExit    protowire.Number = 3
	agyTerminalOutput  protowire.Number = 4
	maxAgyOutputBytes                   = 64 << 10
	maxAgyCommandBytes                  = 1 << 20
)

// Step states in a step's history (CORTEX step status). Seen in agy 1.5.27:
// 1 generating, 2 running, 3 done, 4 invalid (never ran), 6 canceled,
// 7 error, 9 waiting for the user's permission. The `steps.status` column of a
// step whose result was later cleared reads 5 whatever happened, so the last
// history entry is the state.
const (
	agyStateGenerating = 1
	agyStateRunning    = 2
	agyStateDone       = 3
	agyStateError      = 7
	agyStateWaiting    = 9
)

// AgyStep is what the usage reader keeps of one tool step: names, times,
// a command, a path, an exit code and sizes, never an argument or a result.
type AgyStep struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// State is the last state in the step's history; 0 when it has none.
	State int `json:"state"`
	// Created, Started and Ended are unix milliseconds; 0 when absent.
	Created int64 `json:"created,omitempty"`
	Started int64 `json:"started,omitempty"`
	Ended   int64 `json:"ended,omitempty"`
	// Command and Summary are the shell command and the description the agent
	// gave it (run_command only).
	Command string `json:"command,omitempty"`
	Summary string `json:"summary,omitempty"`
	// Path is the file a read or edit touched, absolute as agy wrote it.
	Path string `json:"path,omitempty"`
	// Server and Tool name an MCP call (call_mcp_tool only).
	Server string `json:"server,omitempty"`
	Tool   string `json:"tool,omitempty"`
	// Output is a command's output (run_command only).
	Output string `json:"output,omitempty"`
	// Exit is a command's exit code when agy reports one.
	Exit *int `json:"exit,omitempty"`
	// Response is the byte length of the text the tool handed back to the model.
	Response *int64 `json:"response,omitempty"`
	// Dir is the conversation's workspace, set by the reader.
	Dir string `json:"dir,omitempty"`
}

// agyToolKinds maps the tool names agy gives its tools to a kind. Every name
// was seen in real databases. Planning and messaging tools (manage_task,
// update_steps, schedule, send_message, manage_subagents, define_subagent,
// ask_question, finish) are not recorded.
var agyToolKinds = map[string]string{
	"run_command":          domain.ToolCallCommand,
	"read_file":            domain.ToolCallRead,
	"view_file":            domain.ToolCallRead,
	"edit_file":            domain.ToolCallEdit,
	"write_file":           domain.ToolCallEdit,
	"write_to_file":        domain.ToolCallEdit,
	"replace_file_content": domain.ToolCallEdit,
	"grep_search":          domain.ToolCallSearch,
	"find_by_name":         domain.ToolCallSearch,
	"list_dir":             domain.ToolCallSearch,
	"search_web":           domain.ToolCallWeb,
	"read_url_content":     domain.ToolCallWeb,
	"invoke_subagent":      domain.ToolCallSubagent,
	"call_mcp_tool":        domain.ToolCallMCP,
}

// AgyToolName reports whether name is a tool agy's adapter records.
func AgyToolName(name string) bool {
	_, ok := agyToolKinds[name]
	return ok
}

// DecodeAgyStep decodes one tool step from its two blobs. payload may be nil
// (a step whose result was cleared or never written): the call is still
// reported, without a result. It returns false when metadata is not a tool
// call or names a tool that is not recorded.
func DecodeAgyStep(metadata, payload []byte) (AgyStep, bool) {
	call, ok := agyBytes(metadata, agyMetaCall)
	if !ok {
		return AgyStep{}, false
	}
	step := AgyStep{
		ID:   strings.TrimSpace(string(agyFirstBytes(call, agyCallID))),
		Name: strings.TrimSpace(string(agyFirstBytes(call, agyCallName))),
	}
	if step.ID == "" || !AgyToolName(step.Name) {
		return AgyStep{}, false
	}
	step.Created = agyTime(metadata, agyMetaCreated)
	step.Ended = agyTime(metadata, agyMetaEnded)
	step.Started = agyTime(metadata, agyMetaStarted)
	var lastRun int64
	for _, hist := range agyAll(metadata, agyMetaHistory) {
		for _, entry := range agyAll(hist, agyHistoryEntry) {
			state, ok := agyVarint(entry, 1)
			if !ok {
				continue
			}
			step.State = int(state) //nolint:gosec // a small enum.
			at := agyTime(entry, 2)
			if state == agyStateRunning && at > 0 {
				lastRun = at
			}
			if at > 0 && state != agyStateRunning && state != agyStateGenerating && state != agyStateWaiting {
				step.Ended = at
			}
		}
	}
	if lastRun > 0 {
		// A call that waited for permission ran when the wait ended.
		step.Started = lastRun
	}

	// Only the fields each tool needs are read from the arguments.
	var args struct {
		CommandLine  string `json:"CommandLine"`
		ToolSummary  string `json:"toolSummary"`
		Path         string `json:"Path"`
		AbsolutePath string `json:"AbsolutePath"`
		TargetFile   string `json:"TargetFile"`
		ServerName   string `json:"ServerName"`
		ToolName     string `json:"ToolName"`
	}
	_ = json.Unmarshal(agyFirstBytes(call, agyCallArgs), &args)
	switch agyToolKinds[step.Name] {
	case domain.ToolCallCommand:
		step.Command = args.CommandLine
		if len(step.Command) > maxAgyCommandBytes {
			step.Command = strings.ToValidUTF8(step.Command[:maxAgyCommandBytes], "")
		}
		step.Summary = args.ToolSummary
	case domain.ToolCallRead, domain.ToolCallEdit:
		for _, p := range []string{args.Path, args.AbsolutePath, args.TargetFile} {
			if strings.TrimSpace(p) != "" {
				step.Path = strings.TrimSpace(p)
				break
			}
		}
	case domain.ToolCallMCP:
		step.Server, step.Tool = strings.TrimSpace(args.ServerName), strings.TrimSpace(args.ToolName)
	}

	if len(payload) > 0 {
		if result, ok := agyBytes(payload, agyPayloadResult); ok {
			if body, ok := agyBytes(result, agyResultBody); ok {
				decodeAgyResult(&step, body)
			}
		}
	}
	return step, true
}

// decodeAgyResult reads the result of a step: the size of what the model read
// back, and for a command its exit code and output.
func decodeAgyResult(step *AgyStep, body []byte) {
	kind := agyToolKinds[step.Name]
	if text, ok := agyBytes(body, agyBodyText); ok {
		n := int64(len(text))
		step.Response = &n
	}
	if kind != domain.ToolCallCommand {
		return
	}
	render, ok := agyBytes(body, agyBodyRender)
	if !ok {
		return
	}
	terminal, ok := agyBytes(render, agyRenderTerminal)
	if !ok {
		return
	}
	run, ok := agyBytes(terminal, agyTerminalRun)
	if !ok {
		return
	}
	if code, ok := agyVarint(run, agyTerminalExit); ok && code < 256 {
		exit := int(code) //nolint:gosec // bounded above.
		step.Exit = &exit
	}
	if out, ok := agyBytes(run, agyTerminalOutput); ok {
		text := strings.ToValidUTF8(string(out), "")
		step.Output = domain.ExcerptHeadTail(text, maxAgyOutputBytes)
	}
}

// Extract implements domain.ToolEventAdapter. The payload is an AgyStep as the
// usage reader encodes it; a step that is not a recorded tool call yields none.
func (Agy) Extract(in domain.ToolEventInput) []domain.ToolEvent {
	if in.Source != domain.ToolSourceTranscript || in.Event != AgyStepEvent {
		return nil
	}
	var s AgyStep
	if json.Unmarshal(bytes.TrimPrefix(in.Payload, []byte("\xef\xbb\xbf")), &s) != nil {
		return nil
	}
	s.ID = strings.TrimSpace(s.ID)
	kind, known := agyToolKinds[s.Name]
	if s.ID == "" || !known {
		return nil
	}
	ev := domain.ToolEvent{
		ID: s.ID, Harness: domain.HarnessAgy, Source: domain.ToolSourceTranscript,
		Kind: kind, ToolName: s.Name, TimeOrigin: domain.ToolTimeHarness,
	}
	switch s.State {
	case agyStateDone:
		ev.Status = domain.ToolStatusOK
	case agyStateError:
		ev.Status = domain.ToolStatusFailed
	case agyStateGenerating, agyStateRunning, agyStateWaiting:
		ev.Status = domain.ToolStatusRunning
	default:
		// Canceled by the user, never run as it was invalid, or no state at
		// all: the call did not report an outcome.
		ev.Status = domain.ToolStatusUnknown
	}
	ev.StartedAt, ev.EndedAt = agyTimes(s)
	if ev.StartedAt == nil {
		ev.TimeOrigin = domain.ToolTimeReceived
	}
	if ev.Status == domain.ToolStatusRunning {
		ev.EndedAt = nil
	} else if ev.EndedAt == nil {
		ev.EndedAt = ev.StartedAt
	}
	cwd := in.Cwd
	if cwd == "" {
		cwd = s.Dir
	}

	switch kind {
	case domain.ToolCallCommand:
		if strings.TrimSpace(s.Command) == "" {
			return nil
		}
		ev.Command = domain.CapToolCallCommand(s.Command)
		ev.Summary = truncateRunes(strings.TrimSpace(s.Summary), 512)
		ev.OutputExcerpt = domain.ExcerptHeadTail(s.Output, domain.MaxToolCallOutputBytes)
		ev.ExitCode = s.Exit
		if ev.ExitCode != nil && *ev.ExitCode != 0 && ev.Status == domain.ToolStatusOK {
			ev.Status = domain.ToolStatusFailed
		}
	case domain.ToolCallRead, domain.ToolCallEdit:
		if s.Path == "" {
			return nil
		}
		ev.FilePaths = []string{domain.RelativeToolPath(s.Path, cwd)}
	case domain.ToolCallMCP:
		if s.Server == "" || s.Tool == "" {
			return nil
		}
		ev.MCPServer, ev.MCPTool = s.Server, s.Tool
		ev.ToolName = "mcp__" + s.Server + "__" + s.Tool
		if ev.Status == domain.ToolStatusOK && s.Response != nil && *s.Response >= 0 {
			n := *s.Response
			ev.ResponseBytes = &n
		}
	}
	return []domain.ToolEvent{ev}
}

// agyTimes returns the call's own start and end: the moment it ran (the moment
// the model finished writing it when it never ran) and the moment it reached its
// final state.
func agyTimes(s AgyStep) (started, ended *time.Time) {
	at := func(ms int64) *time.Time { t := time.UnixMilli(ms).UTC(); return &t }
	switch {
	case s.Started > 0:
		started = at(s.Started)
	case s.Created > 0:
		started = at(s.Created)
	}
	if s.Ended > 0 {
		ended = at(s.Ended)
		if started == nil || ended.Before(*started) {
			started = ended
		}
	}
	return started, ended
}

// agyAll returns every length-delimited field number of data.
func agyAll(data []byte, number protowire.Number) [][]byte {
	var out [][]byte
	for len(data) > 0 {
		n, kind, size := protowire.ConsumeTag(data)
		if size < 0 {
			return out
		}
		data = data[size:]
		if kind == protowire.BytesType {
			value, size := protowire.ConsumeBytes(data)
			if size < 0 {
				return out
			}
			if n == number {
				out = append(out, value)
			}
			data = data[size:]
			continue
		}
		size = protowire.ConsumeFieldValue(n, kind, data)
		if size < 0 {
			return out
		}
		data = data[size:]
	}
	return out
}

func agyBytes(data []byte, number protowire.Number) ([]byte, bool) {
	for len(data) > 0 {
		n, kind, size := protowire.ConsumeTag(data)
		if size < 0 {
			return nil, false
		}
		data = data[size:]
		if kind == protowire.BytesType {
			value, size := protowire.ConsumeBytes(data)
			if size < 0 {
				return nil, false
			}
			if n == number {
				return value, true
			}
			data = data[size:]
			continue
		}
		size = protowire.ConsumeFieldValue(n, kind, data)
		if size < 0 {
			return nil, false
		}
		data = data[size:]
	}
	return nil, false
}

func agyFirstBytes(data []byte, number protowire.Number) []byte {
	value, _ := agyBytes(data, number)
	return value
}

func agyVarint(data []byte, number protowire.Number) (uint64, bool) {
	for len(data) > 0 {
		n, kind, size := protowire.ConsumeTag(data)
		if size < 0 {
			return 0, false
		}
		data = data[size:]
		if kind == protowire.VarintType && n == number {
			value, size := protowire.ConsumeVarint(data)
			if size < 0 {
				return 0, false
			}
			return value, true
		}
		size = protowire.ConsumeFieldValue(n, kind, data)
		if size < 0 {
			return 0, false
		}
		data = data[size:]
	}
	return 0, false
}

// agyTime reads the google.protobuf.Timestamp in field number of message, as
// unix milliseconds; 0 when it is absent or implausible.
func agyTime(message []byte, number protowire.Number) int64 {
	raw, ok := agyBytes(message, number)
	if !ok {
		return 0
	}
	seconds, _ := agyVarint(raw, agyTimeSeconds)
	nanos, _ := agyVarint(raw, agyTimeNanos)
	if seconds == 0 || seconds > 1<<40 || nanos >= 1e9 {
		return 0
	}
	return int64(seconds)*1000 + int64(nanos)/1e6 //nolint:gosec // bounded above.
}
