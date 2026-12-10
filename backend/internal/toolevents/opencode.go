package toolevents

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// OpenCode reads the assistant rows of OpenCode's `session_message` table
// (opencode.db, OpenCode 2.x). One row is one model response; its `content`
// holds the text, reasoning and the tool calls of that response, each tool call
// with the harness's own `created`, `ran` and `completed` times and the state it
// reached. The database, not the plugin, is the source of OpenCode tool calls:
// it carries every tool with real times and needs no process per call.
//
// The input is the row wrapped in an envelope: {"id", "session_id", "data"}
// where data is the row's JSON. A row is rewritten in place while a response is
// still being produced, so the same call can be extracted several times in
// different states; the call id makes that safe.
//
// Privacy: only a command's text and output, paths, names and the size of an MCP
// result are read. The arguments of every other tool, the text a tool returned
// and the model's own text never leave this function.
type OpenCode struct {
	// For is the harness whose rows are read.
	For domain.AgentHarness
}

// Harness implements domain.ToolEventAdapter.
func (o OpenCode) Harness() domain.AgentHarness { return o.For }

// Verified implements domain.ToolEventAdapter. The parser is tested against
// fixtures that keep the key names, nesting, types and timestamp formats of the
// rows written by opencode 2.5.0 (content invented).
func (OpenCode) Verified() bool { return true }

// OpenCodeAssistantEvent is the record type of an assistant row.
const OpenCodeAssistantEvent = "assistant"

// OpenCode vocabulary.
const (
	openCodeStatusCompleted = "completed"
	openCodeStatusError     = "error"
	openCodeContentTool     = "tool"
	maxOpenCodeToolsPerRow  = 256
)

// openCodeToolKinds maps the tool names OpenCode 2 gives its built-in tools to a
// kind. Seen in a real database: shell, read, write, glob, grep. The others are
// OpenCode's documented built-in names and are mapped by name only.
var openCodeToolKinds = map[string]string{
	"shell": domain.ToolCallCommand, "bash": domain.ToolCallCommand,
	"read":  domain.ToolCallRead,
	"write": domain.ToolCallEdit, "edit": domain.ToolCallEdit, "multiedit": domain.ToolCallEdit, "patch": domain.ToolCallEdit,
	"glob": domain.ToolCallSearch, "grep": domain.ToolCallSearch, "list": domain.ToolCallSearch, "codesearch": domain.ToolCallSearch,
	"webfetch": domain.ToolCallWeb, "websearch": domain.ToolCallWeb,
	"task":  domain.ToolCallSubagent,
	"skill": domain.ToolCallSkill,
}

// Extract implements domain.ToolEventAdapter. Only assistant rows carry tool
// calls; a call that cannot be classified is not recorded.
func (o OpenCode) Extract(in domain.ToolEventInput) []domain.ToolEvent {
	if in.Source != domain.ToolSourceTranscript || in.Event != OpenCodeAssistantEvent {
		return nil
	}
	var row struct {
		Data struct {
			Content []json.RawMessage `json:"content"`
			Time    struct {
				Completed int64 `json:"completed"`
			} `json:"time"`
		} `json:"data"`
	}
	if json.Unmarshal(bytes.TrimPrefix(in.Payload, []byte("\xef\xbb\xbf")), &row) != nil {
		return nil
	}
	var out []domain.ToolEvent
	for i, raw := range row.Data.Content {
		if i >= maxOpenCodeToolsPerRow {
			break
		}
		var head struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &head) != nil || head.Type != openCodeContentTool {
			continue
		}
		if ev, ok := o.tool(raw, row.Data.Time.Completed > 0, in.Cwd); ok {
			out = append(out, ev)
		}
	}
	return out
}

type openCodeTool struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State struct {
		Status string          `json:"status"`
		Input  json.RawMessage `json:"input"`
		// Content is only measured (MCP) or excerpted (commands).
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Metadata struct {
			Exit *int `json:"exit"`
		} `json:"metadata"`
		Error *struct {
			Type string `json:"type"`
		} `json:"error"`
	} `json:"state"`
	Time struct {
		Created   int64 `json:"created"`
		Ran       int64 `json:"ran"`
		Completed int64 `json:"completed"`
	} `json:"time"`
}

func (o OpenCode) tool(raw json.RawMessage, messageDone bool, cwd string) (domain.ToolEvent, bool) {
	var t openCodeTool
	if json.Unmarshal(raw, &t) != nil || strings.TrimSpace(t.ID) == "" || strings.TrimSpace(t.Name) == "" {
		return domain.ToolEvent{}, false
	}
	ev := domain.ToolEvent{
		ID: strings.TrimSpace(t.ID), Harness: o.For, Source: domain.ToolSourceTranscript,
		ToolName: t.Name, TimeOrigin: domain.ToolTimeHarness,
	}
	ev.StartedAt, ev.EndedAt = openCodeTimes(t.Time.Created, t.Time.Ran, t.Time.Completed)
	if ev.StartedAt == nil {
		ev.TimeOrigin = domain.ToolTimeReceived
	}
	switch t.State.Status {
	case openCodeStatusCompleted:
		ev.Status = domain.ToolStatusOK
	case openCodeStatusError:
		ev.Status = domain.ToolStatusFailed
	case "":
		ev.Status = domain.ToolStatusUnknown
	default:
		// Pending or running. A call still unfinished once its response is
		// complete was cut off (the session was interrupted): its outcome is
		// not known.
		ev.Status = domain.ToolStatusRunning
		if messageDone {
			ev.Status = domain.ToolStatusUnknown
		}
	}
	if ev.Status != domain.ToolStatusRunning && ev.EndedAt == nil {
		ev.EndedAt = ev.StartedAt
	}

	var input struct {
		Command     string `json:"command"`
		Description string `json:"description"`
		Path        string `json:"path"`
		FilePath    string `json:"filePath"`
		Name        string `json:"name"`
	}
	_ = json.Unmarshal(t.State.Input, &input)

	name := strings.ToLower(strings.TrimSpace(t.Name))
	kind, known := openCodeToolKinds[name]
	if !known {
		server, tool, ok := openCodeMCPName(t.Name)
		if !ok {
			return domain.ToolEvent{}, false
		}
		ev.Kind, ev.MCPServer, ev.MCPTool = domain.ToolCallMCP, server, tool
		ev.ToolName = "mcp__" + server + "__" + tool
		if ev.Status == domain.ToolStatusOK {
			// Only the size of the text blocks leaves; the arguments and the
			// result are never kept.
			var n int64
			for _, c := range t.State.Content {
				n += int64(len(c.Text))
			}
			ev.ResponseBytes = &n
		}
		return ev, true
	}
	ev.Kind = kind

	switch kind {
	case domain.ToolCallCommand:
		if strings.TrimSpace(input.Command) == "" {
			return domain.ToolEvent{}, false
		}
		ev.Command = domain.CapToolCallCommand(input.Command)
		ev.Summary = truncateRunes(strings.TrimSpace(input.Description), 512)
		var out strings.Builder
		for _, c := range t.State.Content {
			out.WriteString(c.Text)
		}
		ev.OutputExcerpt = domain.ExcerptHeadTail(out.String(), domain.MaxToolCallOutputBytes)
		ev.ExitCode = t.State.Metadata.Exit
		if ev.ExitCode != nil && *ev.ExitCode != 0 {
			ev.Status = domain.ToolStatusFailed
		}
	case domain.ToolCallRead, domain.ToolCallEdit:
		path := strings.TrimSpace(input.Path)
		if path == "" {
			path = strings.TrimSpace(input.FilePath)
		}
		if path == "" {
			// A patch that names its files only inside its text: nothing to record.
			return domain.ToolEvent{}, false
		}
		ev.FilePaths = []string{domain.RelativeToolPath(path, cwd)}
	case domain.ToolCallSkill:
		ev.SkillName = truncateRunes(strings.TrimSpace(input.Name), 256)
	}
	return ev, true
}

// openCodeMCPName splits the name OpenCode exposes an MCP tool under. OpenCode
// prefixes the tool with its server, `<server>_<tool>`, after replacing every
// character outside [a-zA-Z0-9_-] with an underscore, so the split is ambiguous
// when the server name itself holds an underscore: the first one is taken as the
// boundary. The Claude-style `mcp__<server>__<tool>` is understood too. A name
// with no underscore is not an MCP tool.
func openCodeMCPName(name string) (server, tool string, ok bool) {
	name = strings.TrimSpace(name)
	if rest, found := strings.CutPrefix(name, "mcp__"); found {
		server, tool, ok = strings.Cut(rest, "__")
	} else {
		server, tool, ok = strings.Cut(name, "_")
	}
	if !ok || server == "" || tool == "" {
		return "", "", false
	}
	return server, tool, true
}

// openCodeTimes returns the harness's own start and end of a call: the moment
// it ran (the moment the model finished writing it when it never ran) and the
// moment it completed. A call still in flight has no end.
func openCodeTimes(created, ran, completed int64) (started, ended *time.Time) {
	at := func(ms int64) *time.Time { t := time.UnixMilli(ms).UTC(); return &t }
	switch {
	case ran > 0:
		started = at(ran)
	case created > 0:
		started = at(created)
	}
	if completed > 0 {
		ended = at(completed)
		if started == nil || ended.Before(*started) {
			started = ended
		}
	}
	return started, ended
}
