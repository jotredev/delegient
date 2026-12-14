package toolevents

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// OpenCodeV1 reads the `tool` parts of OpenCode 1.x's opencode.db (and of its
// fork Kilo Code's database, which keeps the same schema): the `part` table holds
// one row per piece of a response, and a part of type "tool" carries the call
// (callID, tool name, state). The state moves pending, running, completed or
// error in place, with the harness's own start and end times, so a part read
// again later yields the same call in a later state; the call id makes that safe.
//
// The input is the part's own JSON (the row's `data`).
//
// Privacy: only a command's text and output, paths, names and the size of an MCP
// result are read. The arguments of every other tool, the text a tool returned
// and the model's own text never leave this function.
type OpenCodeV1 struct {
	// For is the harness whose database is read: OpenCode or Kilo Code.
	For domain.AgentHarness
}

// Harness implements domain.ToolEventAdapter.
func (o OpenCodeV1) Harness() domain.AgentHarness { return o.For }

// Verified implements domain.ToolEventAdapter. No OpenCode 1 or Kilo Code
// database was available: the parser follows OpenCode's documented ToolPart
// schema and the tool names its 2.x sibling adapter already knows.
func (OpenCodeV1) Verified() bool { return false }

// OpenCodePartEvent is the record type of a row of the part table.
const OpenCodePartEvent = "part"

// Extract implements domain.ToolEventAdapter.
func (o OpenCodeV1) Extract(in domain.ToolEventInput) []domain.ToolEvent {
	if in.Source != domain.ToolSourceTranscript || in.Event != OpenCodePartEvent {
		return nil
	}
	var p struct {
		Type   string `json:"type"`
		CallID string `json:"callID"`
		Tool   string `json:"tool"`
		State  struct {
			Status   string          `json:"status"`
			Input    json.RawMessage `json:"input"`
			Output   string          `json:"output"`
			Metadata struct {
				Exit *int `json:"exit"`
			} `json:"metadata"`
			Time struct {
				Start int64 `json:"start"`
				End   int64 `json:"end"`
			} `json:"time"`
		} `json:"state"`
	}
	if json.Unmarshal(bytes.TrimPrefix(in.Payload, []byte("\xef\xbb\xbf")), &p) != nil || p.Type != "tool" ||
		strings.TrimSpace(p.CallID) == "" || strings.TrimSpace(p.Tool) == "" {
		return nil
	}
	ev := domain.ToolEvent{
		ID: strings.TrimSpace(p.CallID), Harness: o.For, Source: domain.ToolSourceTranscript, ToolName: p.Tool,
		TimeOrigin: domain.ToolTimeHarness,
	}
	at := func(ms int64) *time.Time { t := time.UnixMilli(ms).UTC(); return &t }
	if p.State.Time.Start > 0 {
		ev.StartedAt = at(p.State.Time.Start)
	} else {
		ev.TimeOrigin = domain.ToolTimeReceived
	}
	if p.State.Time.End > 0 {
		ev.EndedAt = at(p.State.Time.End)
	}
	switch p.State.Status {
	case "completed":
		ev.Status = domain.ToolStatusOK
	case "error":
		ev.Status = domain.ToolStatusFailed
	case "pending", "running":
		ev.Status = domain.ToolStatusRunning
	default:
		ev.Status = domain.ToolStatusUnknown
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
	_ = json.Unmarshal(p.State.Input, &input)

	kind, known := openCodeToolKinds[strings.ToLower(strings.TrimSpace(p.Tool))]
	if !known {
		server, tool, ok := openCodeMCPName(p.Tool)
		if !ok {
			return nil
		}
		ev.Kind, ev.MCPServer, ev.MCPTool = domain.ToolCallMCP, server, tool
		ev.ToolName = "mcp__" + server + "__" + tool
		if ev.Status == domain.ToolStatusOK {
			n := int64(len(p.State.Output))
			ev.ResponseBytes = &n
		}
		return []domain.ToolEvent{ev}
	}
	ev.Kind = kind
	switch kind {
	case domain.ToolCallCommand:
		if strings.TrimSpace(input.Command) == "" {
			return nil
		}
		ev.Command = domain.CapToolCallCommand(input.Command)
		ev.Summary = truncateRunes(strings.TrimSpace(input.Description), 512)
		ev.OutputExcerpt = domain.ExcerptHeadTail(p.State.Output, domain.MaxToolCallOutputBytes)
		ev.ExitCode = p.State.Metadata.Exit
		if ev.ExitCode != nil && *ev.ExitCode != 0 {
			ev.Status = domain.ToolStatusFailed
		}
	case domain.ToolCallRead, domain.ToolCallEdit:
		path := strings.TrimSpace(input.FilePath)
		if path == "" {
			path = strings.TrimSpace(input.Path)
		}
		if path == "" {
			return nil
		}
		ev.FilePaths = []string{domain.RelativeToolPath(path, in.Cwd)}
	case domain.ToolCallSkill:
		ev.SkillName = truncateRunes(strings.TrimSpace(input.Name), 256)
	}
	return []domain.ToolEvent{ev}
}
