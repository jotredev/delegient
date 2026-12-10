package toolevents

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Chat reads the structured tool activities a chat driver records (the ACP
// drivers of about nineteen harnesses, the Codex app-server and the Unreal
// agent). Delegient stores each tool call as a conversation activity: its kind
// (command, mcp_tool, file_change), its status and a provider-neutral detail
// payload. Chat turns that row into ToolEvents with the protocol's own fields:
//
//   - ACP states the kind of every tool call (toolKind: read, edit, delete,
//     move, search, execute, think, fetch, other). A tool is an MCP call only
//     when the protocol says so: Claude's ACP adapter names the tool
//     mcp__<server>__<tool>, and the Codex app-server sends the server and the
//     tool apart. A tool whose kind is "other" is never assumed to be MCP.
//   - The Codex app-server reports the server, tool, exit code and duration.
//
// One adapter instance serves one harness; the parsing is the same for all of
// them because it reads the driver's payload shape, not the harness.
type Chat struct {
	// For is the harness the adapter reports its events as.
	For domain.AgentHarness
}

// Harness implements domain.ToolEventAdapter.
func (c Chat) Harness() domain.AgentHarness { return c.For }

// Verified implements domain.ToolEventAdapter. The parser is tested against the
// payload shapes the drivers write (the ACP client's and the app-server
// normalizer's own tests), not against a captured session of every harness.
func (Chat) Verified() bool { return true }

// ChatEventActivity is the record type of a chat input: one conversation
// activity.
const ChatEventActivity = "activity"

// ChatActivity is the input of one chat tool call: the stored conversation
// activity, with its detail payload left as the driver wrote it.
type ChatActivity struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
	// Detail is the driver's detail JSON. Chat reads only the facts it names.
	Detail json.RawMessage `json:"detail,omitempty"`
	// CommandOutput is the command output column of the activity.
	CommandOutput string `json:"commandOutput,omitempty"`
	// StartedAt is when Delegient received the activity's first event;
	// UpdatedAt when it last changed.
	StartedAt time.Time `json:"startedAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ChatInput wraps an activity as the input of a chat adapter. cwd is the
// session's workspace, so file paths can be made relative.
func ChatInput(a ChatActivity, cwd string) domain.ToolEventInput {
	payload, _ := json.Marshal(a)
	return domain.ToolEventInput{Source: domain.ToolSourceChat, Event: ChatEventActivity, Payload: payload, Cwd: cwd}
}

// Conversation activity kinds a chat tool call is stored under (the values of
// domain.ActivityKind, spelled out so the payload stays plain JSON).
const (
	chatActivityCommand    = "command"
	chatActivityMCPTool    = "mcp_tool"
	chatActivityFileChange = "file_change"

	chatActivityRunning   = "running"
	chatActivityCompleted = "completed"
	chatActivityFailed    = "failed"
	chatActivityPending   = "pending"

	chatProtocolACP = "acp"

	chatWebSearchToolName  = "web_search"
	maxChatFilesPerItem    = 64
	codexSpawnProviderTool = "spawnAgent"
)

// chatDetail holds the facts of an activity's detail payload the adapter reads.
// Arguments, results, content, diffs and patches are deliberately not declared:
// they are never decoded.
type chatDetail struct {
	Protocol             string   `json:"protocol"`
	ToolKind             string   `json:"toolKind"`
	ProviderToolName     string   `json:"providerToolName"`
	Name                 string   `json:"name"`
	Command              string   `json:"command"`
	RawCommand           string   `json:"rawCommand"`
	Output               string   `json:"output"`
	OutputTruncated      bool     `json:"outputTruncated"`
	OutputBytes          *int64   `json:"outputBytes"`
	ResultBytes          *int64   `json:"resultBytes"`
	ExitCode             *float64 `json:"exitCode"`
	DurationMs           *float64 `json:"durationMs"`
	Server               string   `json:"server"`
	ToolName             string   `json:"toolName"`
	Query                string   `json:"query"`
	Error                string   `json:"error"`
	Success              *bool    `json:"success"`
	NestedAgent          bool     `json:"nestedAgent"`
	ParentProviderItemID string   `json:"parentProviderItemId"`
	Locations            []struct {
		Path string `json:"path"`
	} `json:"locations"`
	Files []struct {
		Path string `json:"path"`
	} `json:"files"`
	// Input is decoded only to read the name of a skill; see chatSkillName.
	Input json.RawMessage `json:"input"`
}

// Extract implements domain.ToolEventAdapter. It returns nothing for an
// activity that is not a tool call (reasoning, plans, approvals) and for the
// text of a subagent's reply, which Claude's ACP adapter streams as an activity.
func (c Chat) Extract(in domain.ToolEventInput) []domain.ToolEvent {
	if in.Source != domain.ToolSourceChat || in.Event != ChatEventActivity {
		return nil
	}
	var a ChatActivity
	if json.Unmarshal(in.Payload, &a) != nil || strings.TrimSpace(a.ID) == "" {
		return nil
	}
	switch a.Kind {
	case chatActivityCommand, chatActivityMCPTool, chatActivityFileChange:
	default:
		return nil
	}
	var d chatDetail
	if len(a.Detail) > 0 {
		if json.Unmarshal(a.Detail, &d) != nil {
			d = chatDetail{}
		}
	}
	ev := domain.ToolEvent{
		ID: a.ID, Harness: c.For, Source: domain.ToolSourceChat,
		// The protocols stamp no time: Delegient stamps the moment it received
		// the activity's first event and its last change.
		TimeOrigin: domain.ToolTimeReceived,
		Subagent:   d.NestedAgent || strings.TrimSpace(d.ParentProviderItemID) != "",
		Status:     chatStatus(a.Status),
	}
	if !a.StartedAt.IsZero() {
		started := a.StartedAt.UTC()
		ev.StartedAt = &started
		if ev.Status != domain.ToolStatusRunning {
			ended := a.UpdatedAt.UTC()
			if d.DurationMs != nil && *d.DurationMs >= 0 && !math.IsNaN(*d.DurationMs) && !math.IsInf(*d.DurationMs, 0) {
				// The Codex app-server reports how long the call ran.
				ended = started.Add(time.Duration(*d.DurationMs * float64(time.Millisecond)))
			}
			if ended.Before(started) {
				ended = started
			}
			ev.EndedAt = &ended
		}
	}
	if !chatClassify(&ev, a, d) {
		return nil
	}
	if (ev.Kind == domain.ToolCallMCP && (d.Error != "" || (d.Success != nil && !*d.Success))) && ev.Status != domain.ToolStatusRunning {
		ev.Status = domain.ToolStatusFailed
	}
	switch ev.Kind {
	case domain.ToolCallCommand:
		chatFillCommand(&ev, a, d)
	case domain.ToolCallMCP:
		// Only the size of the response leaves, never the response.
		ev.ResponseBytes = chatResponseBytes(d)
	case domain.ToolCallRead, domain.ToolCallEdit:
		return chatFileEvents(ev, d, in.Cwd)
	}
	return []domain.ToolEvent{ev}
}

// chatClassify decides the event's kind and names from the protocol's own
// fields. It reports false for an activity that is not a recorded tool call.
func chatClassify(ev *domain.ToolEvent, a ChatActivity, d chatDetail) bool {
	// A provider tool name states what the tool is (Claude's ACP adapter and the
	// Codex spawn tool name themselves).
	if name := strings.TrimSpace(d.ProviderToolName); name != "" {
		ev.ToolName = name
		switch kind, server, tool := domain.ClassifyTool(name, d.Input); {
		case kind == domain.ToolCallMCP:
			ev.Kind, ev.MCPServer, ev.MCPTool = kind, server, tool
			return true
		case kind == domain.ToolCallSkill:
			ev.Kind, ev.SkillName = kind, chatSkillName(d.Input)
			return true
		}
		if claudeNameOnlyKind(name) == domain.ToolCallSubagent || name == codexSpawnProviderTool {
			ev.Kind = domain.ToolCallSubagent
			return true
		}
	}
	switch a.Kind {
	case chatActivityCommand:
		if d.Protocol != chatProtocolACP && d.Command == "" && d.RawCommand == "" && strings.TrimSpace(d.Query) != "" {
			// The Codex app-server reports a web search as a command-kind
			// activity with a query and no command.
			ev.Kind = domain.ToolCallWeb
			ev.ToolName = firstChat(ev.ToolName, chatWebSearchToolName)
			return true
		}
		ev.Kind = domain.ToolCallCommand
		ev.ToolName = firstChat(ev.ToolName, "command")
		return true
	case chatActivityFileChange:
		ev.Kind = domain.ToolCallEdit
		ev.ToolName = firstChat(ev.ToolName, d.ToolKind, "file_change")
		return true
	}
	// mcp_tool: the activity kind is "a tool that is not a command or an edit",
	// not "an MCP call". The protocol decides.
	if server, tool := strings.TrimSpace(d.Server), strings.TrimSpace(d.ToolName); server != "" && tool != "" {
		ev.Kind, ev.MCPServer, ev.MCPTool = domain.ToolCallMCP, server, tool
		ev.ToolName = "mcp__" + server + "__" + tool
		return true
	}
	if d.Protocol == chatProtocolACP {
		if d.NestedAgent && d.ToolKind == "" {
			// A subagent's streamed reply, not a tool call.
			return false
		}
		switch d.ToolKind {
		case "read":
			ev.Kind = domain.ToolCallRead
		case "search":
			ev.Kind = domain.ToolCallSearch
		case "fetch":
			ev.Kind = domain.ToolCallWeb
		default:
			ev.Kind = domain.ToolCallOther
		}
		ev.ToolName = firstChat(ev.ToolName, d.ToolKind, "other")
		return true
	}
	// A driver of another shape (the Unreal agent's own tools): a tool of its
	// own, not claimed as MCP.
	ev.Kind = domain.ToolCallOther
	ev.ToolName = firstChat(ev.ToolName, d.ToolName, d.Name, "other")
	return true
}

func chatStatus(status string) domain.ToolStatus {
	switch status {
	case chatActivityCompleted:
		return domain.ToolStatusOK
	case chatActivityFailed:
		return domain.ToolStatusFailed
	case chatActivityRunning, chatActivityPending:
		return domain.ToolStatusRunning
	default:
		// Cancelled, recovered after a restart or resolved: the outcome of the
		// call itself is not known.
		return domain.ToolStatusUnknown
	}
}

// chatFillCommand adds a command's text, output excerpt and exit code.
func chatFillCommand(ev *domain.ToolEvent, a ChatActivity, d chatDetail) {
	ev.Command = domain.CapToolCallCommand(strings.ToValidUTF8(firstChat(d.Command, d.RawCommand), ""))
	output := a.CommandOutput
	if output == "" {
		output = d.Output
	}
	ev.OutputExcerpt = domain.ExcerptHeadTail(strings.ToValidUTF8(output, ""), domain.MaxToolCallOutputBytes)
	if d.ExitCode != nil && !math.IsNaN(*d.ExitCode) && !math.IsInf(*d.ExitCode, 0) && math.Trunc(*d.ExitCode) == *d.ExitCode {
		code := int(*d.ExitCode)
		ev.ExitCode = &code
		if code != 0 && ev.Status == domain.ToolStatusOK {
			ev.Status = domain.ToolStatusFailed
		}
	}
}

// chatResponseBytes is the size of an MCP call's response text. A driver that
// measured it says so (outputBytes for ACP, resultBytes for the app-server). An
// older row has only the stored output: when that was not cut it is the whole
// text, otherwise the size is unknown.
func chatResponseBytes(d chatDetail) *int64 {
	for _, n := range []*int64{d.ResultBytes, d.OutputBytes} {
		if n != nil && *n >= 0 {
			v := *n
			return &v
		}
	}
	if d.Output != "" && !d.OutputTruncated {
		n := int64(len(d.Output))
		return &n
	}
	return nil
}

// chatFileEvents reports a read or an edit as one event per file, by path only.
func chatFileEvents(ev domain.ToolEvent, d chatDetail, cwd string) []domain.ToolEvent {
	var paths []string
	seen := map[string]bool{}
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] || len(paths) >= maxChatFilesPerItem {
			return
		}
		seen[p] = true
		paths = append(paths, domain.RelativeToolPath(p, cwd))
	}
	for _, l := range d.Locations {
		add(l.Path)
	}
	if len(paths) == 0 {
		for _, f := range d.Files {
			add(f.Path)
		}
	}
	if len(paths) == 0 {
		return []domain.ToolEvent{ev}
	}
	id := ev.ID
	out := make([]domain.ToolEvent, 0, len(paths))
	for i, p := range paths {
		e := ev
		e.FilePaths = []string{p}
		if i > 0 {
			e.ID = id + "#" + strconv.Itoa(i+1)
		}
		out = append(out, e)
	}
	return out
}

// chatSkillName is the skill a Claude Skill call invoked; the rest of the input
// is not read.
func chatSkillName(input json.RawMessage) string {
	var in struct {
		Skill string `json:"skill"`
	}
	_ = json.Unmarshal(input, &in)
	if name := strings.TrimSpace(in.Skill); name != "" {
		return name
	}
	return "Skill"
}

func firstChat(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// TextResponseBytes is the size of the text blocks of a tool response, the
// number a driver records as the response size of an MCP call. Nil when there is
// no response. The text itself is never returned.
func TextResponseBytes(raw json.RawMessage) *int64 { return textResponseBytes(raw) }
