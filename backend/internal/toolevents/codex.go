package toolevents

import (
	"bytes"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Codex reads the `event_msg` / `item_completed` records of a Codex rollout
// (~/.codex/sessions/**/rollout-*.jsonl). The rollout, not the hooks, is the
// source of Codex tool calls: it carries every tool the agent ran, with the
// harness's own start and end times, and needs no process per call.
//
// Codex 0.175 runs the model's shell work through a code-mode custom tool named
// `exec` whose input is JavaScript. That outer call is deliberately not read:
// the rollout reports each nested tool it makes as its own item (a
// CommandExecution with the real argv, an McpToolCall, a FileChange), and those
// are what is recorded. Code text never leaves the rollout.
type Codex struct{}

// Harness implements domain.ToolEventAdapter.
func (Codex) Harness() domain.AgentHarness { return domain.HarnessCodex }

// Verified implements domain.ToolEventAdapter. The parser is tested against
// fixtures that keep the key names, nesting and types of rollouts written by
// codex-cli 0.175.0 (content invented).
func (Codex) Verified() bool { return true }

// Codex rollout vocabulary.
const (
	codexRecordEventMsg      = "event_msg"
	codexEventItemCompleted  = "item_completed"
	codexItemCommand         = "CommandExecution"
	codexItemMCP             = "McpToolCall"
	codexItemFileChange      = "FileChange"
	codexItemCollab          = "CollabAgentToolCall"
	codexItemSubAgent        = "SubAgentActivity"
	codexItemExtension       = "Extension"
	codexItemImageView       = "ImageView"
	codexStatusFailed        = "failed"
	codexExtensionWebSearch  = "web.search"
	codexSubAgentStarted     = "started"
	codexCommandToolName     = "exec_command"
	codexFileChangeToolName  = "apply_patch"
	codexImageViewToolName   = "view_image"
	codexSubAgentStartedName = "subagent.started"
	maxCodexFilesPerItem     = 64
)

// Extract implements domain.ToolEventAdapter. A hook carries nothing here: the
// Codex hooks stay with the activity state (spawn_agent), tool calls come from
// the rollout. A rollout record carries at most one item; a FileChange item
// becomes one event per file.
func (c Codex) Extract(in domain.ToolEventInput) []domain.ToolEvent {
	if in.Source != domain.ToolSourceTranscript || in.Event != codexRecordEventMsg {
		return nil
	}
	var rec struct {
		Timestamp string `json:"timestamp"`
		Payload   struct {
			Type        string          `json:"type"`
			Item        json.RawMessage `json:"item"`
			StartedAtMs *int64          `json:"started_at_ms"`
			CompletedMs *int64          `json:"completed_at_ms"`
		} `json:"payload"`
	}
	if json.Unmarshal(bytes.TrimPrefix(in.Payload, []byte("\xef\xbb\xbf")), &rec) != nil ||
		rec.Payload.Type != codexEventItemCompleted || len(rec.Payload.Item) == 0 {
		return nil
	}
	var head struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	}
	if json.Unmarshal(rec.Payload.Item, &head) != nil || head.ID == "" {
		return nil
	}

	base := domain.ToolEvent{
		ID: head.ID, Harness: domain.HarnessCodex, Source: domain.ToolSourceTranscript,
		TimeOrigin: domain.ToolTimeHarness, Status: domain.ToolStatusOK,
	}
	base.StartedAt, base.EndedAt = codexTimes(rec.Timestamp, rec.Payload.StartedAtMs, rec.Payload.CompletedMs)

	switch head.Type {
	case codexItemCommand:
		return codexCommand(base, rec.Payload.Item)
	case codexItemMCP:
		return codexMCP(base, rec.Payload.Item)
	case codexItemFileChange:
		return codexFileChange(base, rec.Payload.Item, in.Cwd)
	case codexItemImageView:
		var item struct {
			Path string `json:"path"`
		}
		if json.Unmarshal(rec.Payload.Item, &item) != nil || strings.TrimSpace(item.Path) == "" {
			return nil
		}
		base.Kind, base.ToolName = domain.ToolCallRead, codexImageViewToolName
		base.FilePaths = []string{domain.RelativeToolPath(strings.TrimSpace(item.Path), in.Cwd)}
		return []domain.ToolEvent{base}
	case codexItemCollab:
		var item struct {
			Tool   string `json:"tool"`
			Status string `json:"status"`
		}
		if json.Unmarshal(rec.Payload.Item, &item) != nil || item.Tool == "" {
			return nil
		}
		base.Kind, base.ToolName = domain.ToolCallSubagent, item.Tool
		base.Status = codexStatus(item.Status)
		return []domain.ToolEvent{base}
	case codexItemSubAgent:
		var item struct {
			Kind string `json:"kind"`
		}
		// Only the start of a subagent is a call; its later activity is not.
		if json.Unmarshal(rec.Payload.Item, &item) != nil || item.Kind != codexSubAgentStarted {
			return nil
		}
		base.Kind, base.ToolName = domain.ToolCallSubagent, codexSubAgentStartedName
		return []domain.ToolEvent{base}
	case codexItemExtension:
		var item struct {
			Kind string `json:"kind"`
		}
		// The query and results of a web search are never kept: name only.
		if json.Unmarshal(rec.Payload.Item, &item) != nil || item.Kind != codexExtensionWebSearch {
			return nil
		}
		base.Kind, base.ToolName = domain.ToolCallWeb, item.Kind
		return []domain.ToolEvent{base}
	}
	return nil
}

// codexTimes reads the harness's own start and end of an item, falling back to
// the record's timestamp when an item carries neither.
func codexTimes(recordTime string, startedMs, completedMs *int64) (started, ended *time.Time) {
	at := func(ms int64) *time.Time { t := time.UnixMilli(ms).UTC(); return &t }
	if startedMs != nil && *startedMs > 0 {
		started = at(*startedMs)
	}
	if completedMs != nil && *completedMs > 0 {
		ended = at(*completedMs)
	}
	if started == nil && ended == nil {
		if t, err := time.Parse(time.RFC3339Nano, recordTime); err == nil {
			t = t.UTC()
			started, ended = &t, &t
		}
	}
	if started == nil {
		started = ended
	}
	if ended == nil {
		ended = started
	}
	return started, ended
}

func codexStatus(status string) domain.ToolStatus {
	if status == codexStatusFailed {
		return domain.ToolStatusFailed
	}
	return domain.ToolStatusOK
}

func codexCommand(ev domain.ToolEvent, raw json.RawMessage) []domain.ToolEvent {
	var item struct {
		Command          []string `json:"command"`
		Status           string   `json:"status"`
		ExitCode         *int     `json:"exit_code"`
		AggregatedOutput string   `json:"aggregated_output"`
	}
	if json.Unmarshal(raw, &item) != nil || len(item.Command) == 0 {
		return nil
	}
	ev.Kind, ev.ToolName = domain.ToolCallCommand, codexCommandToolName
	ev.Command = domain.CapToolCallCommand(codexCommandText(item.Command))
	ev.OutputExcerpt = domain.ExcerptHeadTail(item.AggregatedOutput, domain.MaxToolCallOutputBytes)
	ev.ExitCode = item.ExitCode
	ev.Status = codexStatus(item.Status)
	if item.ExitCode != nil && *item.ExitCode != 0 {
		ev.Status = domain.ToolStatusFailed
	}
	return []domain.ToolEvent{ev}
}

// codexCommandText renders the argv Codex ran. Codex wraps the command line in
// a login shell (`zsh -lc <script>`); the script is the command the agent wrote,
// so that is what is kept. Any other argv is joined.
func codexCommandText(argv []string) string {
	if len(argv) == 3 && strings.HasPrefix(argv[1], "-") && strings.HasSuffix(argv[1], "c") {
		return argv[2]
	}
	return strings.Join(argv, " ")
}

func codexMCP(ev domain.ToolEvent, raw json.RawMessage) []domain.ToolEvent {
	var item struct {
		Server string          `json:"server"`
		Tool   string          `json:"tool"`
		Status string          `json:"status"`
		Result json.RawMessage `json:"result"`
	}
	if json.Unmarshal(raw, &item) != nil || item.Server == "" || item.Tool == "" {
		return nil
	}
	ev.Kind, ev.MCPServer, ev.MCPTool = domain.ToolCallMCP, item.Server, item.Tool
	ev.ToolName = "mcp__" + item.Server + "__" + item.Tool
	ev.Status = codexStatus(item.Status)
	var result struct {
		IsError bool `json:"isError"`
	}
	if json.Unmarshal(item.Result, &result) == nil && result.IsError {
		ev.Status = domain.ToolStatusFailed
	}
	// Only the size of the text blocks of the result leaves; the arguments and
	// the result itself are never read into the event.
	ev.ResponseBytes = textResponseBytes(item.Result)
	return []domain.ToolEvent{ev}
}

// codexFileChange reports a patch as one edit per file, by path only: the
// changes' diffs and contents are never decoded.
func codexFileChange(ev domain.ToolEvent, raw json.RawMessage, cwd string) []domain.ToolEvent {
	var item struct {
		Changes map[string]json.RawMessage `json:"changes"`
		Status  string                     `json:"status"`
	}
	if json.Unmarshal(raw, &item) != nil || len(item.Changes) == 0 {
		return nil
	}
	paths := make([]string, 0, len(item.Changes))
	for path := range item.Changes {
		if strings.TrimSpace(path) != "" {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	if len(paths) > maxCodexFilesPerItem {
		paths = paths[:maxCodexFilesPerItem]
	}
	ev.Kind, ev.ToolName = domain.ToolCallEdit, codexFileChangeToolName
	ev.Status = codexStatus(item.Status)
	id := ev.ID
	out := make([]domain.ToolEvent, 0, len(paths))
	for i, path := range paths {
		e := ev
		e.FilePaths = []string{domain.RelativeToolPath(strings.TrimSpace(path), cwd)}
		if i > 0 {
			// One row per file: later files of the same patch get a stable suffix.
			e.ID = id + "#" + strconv.Itoa(i+1)
		}
		out = append(out, e)
	}
	return out
}
