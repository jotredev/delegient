package toolevents

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Pi reads the session JSONL of the pi family (pi, oh-my-pi, prime-agent): one
// JSON record per line, a `session` header that states the working directory,
// then `message` records. A model response is an `assistant` message whose
// content holds `toolCall` blocks (id, name, arguments); each call is answered
// later by its own `toolResult` message (toolCallId, toolName, isError, text
// content, an optional durationMs). The transcript, not an extension, is the
// source: it names every tool call with its id and timestamps and needs no
// process per call, and the extensions the family ships forward no tool facts.
//
// A call and its result are two records, possibly in two reads of the file, so
// each yields its own event under the call id and the store merges them: the
// call event carries what the call asked for (a command, a path) and the start,
// the result event the outcome, the end, a command's output and an MCP result's
// size. A result names no path; PiCalls fills it from the call.
//
// Privacy: only a command's text and output, paths, names and the size of an
// MCP result are read. The arguments of every other tool (an edit's text, a
// write's content), the text a tool returned and the model's own text and
// reasoning never leave this function.
type Pi struct {
	// For is the harness whose transcript is read.
	For domain.AgentHarness
}

// Harness implements domain.ToolEventAdapter.
func (p Pi) Harness() domain.AgentHarness { return p.For }

// Verified implements domain.ToolEventAdapter. Only pi itself is verified: the
// parser is tested against fixtures that keep the key names, nesting, types and
// timestamp formats of the session files written by pi 0.x (content invented),
// read from this machine's real sessions. oh-my-pi and prime-agent write the
// same family of records but no session of theirs was available to check.
func (p Pi) Verified() bool { return p.For == domain.HarnessPi }

// PiRecordEvent is the record type of a pi session line.
const PiRecordEvent = "message"

// PiSessionEvent is the record type of the header that states the working
// directory.
const PiSessionEvent = "session"

const (
	piRoleAssistant  = "assistant"
	piRoleToolResult = "toolResult"
	piBlockToolCall  = "toolCall"
	maxPiCallsPerMsg = 256
)

// piToolKinds maps the built-in tool names pi gives its tools to a kind. Seen in
// real sessions: bash, read, edit, write. grep, find and ls are pi's other
// documented built-ins, mapped by name only.
var piToolKinds = map[string]string{
	"bash":  domain.ToolCallCommand,
	"read":  domain.ToolCallRead,
	"edit":  domain.ToolCallEdit,
	"write": domain.ToolCallEdit,
	"grep":  domain.ToolCallSearch,
	"find":  domain.ToolCallSearch,
	"ls":    domain.ToolCallSearch,
}

// piExitCode matches the line pi appends to the output of a command that
// failed. Seen in real sessions as "Command exited with code N".
var piExitCode = regexp.MustCompile(`Command exited with code (\d+)\s*$`)

// Extract implements domain.ToolEventAdapter. An assistant message yields one
// running event per tool call it makes; a toolResult message yields the event
// that ends one. A call that cannot be classified is not recorded.
func (p Pi) Extract(in domain.ToolEventInput) []domain.ToolEvent {
	if in.Source != domain.ToolSourceTranscript || in.Event != PiRecordEvent {
		return nil
	}
	var rec struct {
		Timestamp string `json:"timestamp"`
		Message   struct {
			Role       string          `json:"role"`
			Content    json.RawMessage `json:"content"`
			Timestamp  json.RawMessage `json:"timestamp"`
			ToolCallID string          `json:"toolCallId"`
			ToolName   string          `json:"toolName"`
			IsError    bool            `json:"isError"`
			DurationMs *int64          `json:"durationMs"`
		} `json:"message"`
	}
	if json.Unmarshal(bytes.TrimPrefix(in.Payload, []byte("\xef\xbb\xbf")), &rec) != nil {
		return nil
	}
	switch rec.Message.Role {
	case piRoleAssistant:
		return p.calls(rec.Message.Content, parsePiTime(rec.Timestamp), in.Cwd)
	case piRoleToolResult:
		if ev, ok := p.result(rec.Message.ToolCallID, rec.Message.ToolName, rec.Message.IsError, rec.Message.DurationMs,
			rec.Message.Timestamp, rec.Timestamp, rec.Message.Content); ok {
			return []domain.ToolEvent{ev}
		}
	}
	return nil
}

// calls reads the toolCall blocks of one assistant message.
func (p Pi) calls(content json.RawMessage, started *time.Time, cwd string) []domain.ToolEvent {
	var blocks []json.RawMessage
	if json.Unmarshal(content, &blocks) != nil {
		return nil
	}
	var out []domain.ToolEvent
	for i, raw := range blocks {
		if i >= maxPiCallsPerMsg {
			break
		}
		var b struct {
			Type      string          `json:"type"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(raw, &b) != nil || b.Type != piBlockToolCall || strings.TrimSpace(b.ID) == "" || strings.TrimSpace(b.Name) == "" {
			continue
		}
		ev := domain.ToolEvent{
			ID: strings.TrimSpace(b.ID), Harness: p.For, Source: domain.ToolSourceTranscript, ToolName: b.Name,
			Status: domain.ToolStatusRunning, StartedAt: started, TimeOrigin: domain.ToolTimeHarness,
		}
		if started == nil {
			ev.TimeOrigin = domain.ToolTimeReceived
		}
		if !p.classify(&ev, b.Name) {
			continue
		}
		var args struct {
			Command string `json:"command"`
			Path    string `json:"path"`
		}
		_ = json.Unmarshal(b.Arguments, &args)
		switch ev.Kind {
		case domain.ToolCallCommand:
			if strings.TrimSpace(args.Command) == "" {
				continue
			}
			ev.Command = domain.CapToolCallCommand(args.Command)
		case domain.ToolCallRead, domain.ToolCallEdit:
			if strings.TrimSpace(args.Path) == "" {
				continue
			}
			ev.FilePaths = []string{domain.RelativeToolPath(strings.TrimSpace(args.Path), cwd)}
		}
		out = append(out, ev)
	}
	return out
}

// classify sets the kind (and the MCP split) from the tool name.
func (p Pi) classify(ev *domain.ToolEvent, name string) bool {
	if kind, ok := piToolKinds[strings.ToLower(strings.TrimSpace(name))]; ok {
		ev.Kind = kind
		return true
	}
	if rest, ok := strings.CutPrefix(strings.TrimSpace(name), "mcp__"); ok {
		if server, tool, ok := strings.Cut(rest, "__"); ok && server != "" && tool != "" {
			ev.Kind, ev.MCPServer, ev.MCPTool = domain.ToolCallMCP, server, tool
			return true
		}
	}
	return false
}

// result builds the event that ends a call. It carries no command and no path:
// the call event did.
func (p Pi) result(id, name string, isError bool, durationMs *int64, msgTime json.RawMessage, recTime string, content json.RawMessage) (domain.ToolEvent, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return domain.ToolEvent{}, false
	}
	ev := domain.ToolEvent{
		ID: id, Harness: p.For, Source: domain.ToolSourceTranscript, ToolName: name,
		Status: domain.ToolStatusOK, TimeOrigin: domain.ToolTimeHarness,
	}
	if !p.classify(&ev, name) {
		return domain.ToolEvent{}, false
	}
	if isError {
		ev.Status = domain.ToolStatusFailed
	}
	var ms int64
	if json.Unmarshal(msgTime, &ms) == nil && ms > 0 {
		end := time.UnixMilli(ms).UTC()
		ev.EndedAt = &end
	} else if t := parsePiTime(recTime); t != nil {
		ev.EndedAt = t
	}
	if ev.EndedAt == nil {
		ev.TimeOrigin = domain.ToolTimeReceived
	} else {
		// The call event gives the real start; this one only keeps the start from
		// being later than the end if it arrives first.
		start := *ev.EndedAt
		if durationMs != nil && *durationMs > 0 {
			start = start.Add(-time.Duration(*durationMs) * time.Millisecond)
		}
		ev.StartedAt = &start
	}

	var texts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	_ = json.Unmarshal(content, &texts)
	var text strings.Builder
	for _, c := range texts {
		text.WriteString(c.Text)
	}
	switch ev.Kind {
	case domain.ToolCallCommand:
		out := text.String()
		ev.OutputExcerpt = domain.ExcerptHeadTail(out, domain.MaxToolCallOutputBytes)
		if m := piExitCode.FindStringSubmatch(out); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil {
				ev.ExitCode = &n
				if n != 0 {
					ev.Status = domain.ToolStatusFailed
				}
			}
		}
	case domain.ToolCallMCP:
		if !isError {
			n := int64(text.Len())
			ev.ResponseBytes = &n
		}
	}
	return ev, true
}

func parsePiTime(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return nil
	}
	t = t.UTC()
	return &t
}

// PiCalls pairs the two records of a pi tool call across reads of one session
// file. A result names neither the file a read or edit touched nor the working
// directory, so the call's own event is remembered by id, bounded and in memory
// only. A result whose call was not seen (the daemon started in the middle of
// the file, or restarted between the two records) is dropped for read and edit,
// where a row without a path would be meaningless, and kept for the rest.
type PiCalls struct {
	mu      sync.Mutex
	cwd     string
	paths   map[string][]string
	order   []string
	adapter Pi
}

const maxPiPendingCalls = 512

// NewPiCalls returns an empty pairing for one session file.
func NewPiCalls(adapter Pi) *PiCalls {
	return &PiCalls{adapter: adapter, paths: map[string][]string{}}
}

// Events reads one JSONL record of the session file.
func (c *PiCalls) Events(record []byte) []domain.ToolEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	var head struct {
		Type string `json:"type"`
		Cwd  string `json:"cwd"`
	}
	if json.Unmarshal(bytes.TrimPrefix(record, []byte("\xef\xbb\xbf")), &head) != nil {
		return nil
	}
	switch head.Type {
	case PiSessionEvent:
		if cwd := strings.TrimSpace(head.Cwd); cwd != "" {
			c.cwd = cwd
		}
		return nil
	case PiRecordEvent:
	default:
		return nil
	}
	events := c.adapter.Extract(domain.ToolEventInput{
		Source: domain.ToolSourceTranscript, Event: PiRecordEvent, Payload: record, Cwd: c.cwd,
	})
	out := events[:0]
	for _, ev := range events {
		switch {
		case ev.Status == domain.ToolStatusRunning:
			if ev.Kind == domain.ToolCallRead || ev.Kind == domain.ToolCallEdit {
				if _, seen := c.paths[ev.ID]; !seen {
					if len(c.order) >= maxPiPendingCalls {
						delete(c.paths, c.order[0])
						c.order = c.order[1:]
					}
					c.order = append(c.order, ev.ID)
				}
				c.paths[ev.ID] = ev.FilePaths
			}
		case ev.Kind == domain.ToolCallRead || ev.Kind == domain.ToolCallEdit:
			paths, ok := c.paths[ev.ID]
			if !ok {
				continue
			}
			ev.FilePaths = paths
		}
		out = append(out, ev)
	}
	return out
}
