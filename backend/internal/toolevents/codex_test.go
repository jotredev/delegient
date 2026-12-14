package toolevents

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// codexFixture reads the invented rollout in testdata, which keeps the key names,
// nesting, types and timestamp formats of a codex-cli 0.175.0 rollout, and
// returns the events of every record by item id.
func codexFixture(t *testing.T) map[string][]domain.ToolEvent {
	t.Helper()
	f, err := os.Open("testdata/codex_rollout_0_175.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string][]domain.ToolEvent{}
	var all []domain.ToolEvent
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Bytes()
		var env struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(line, &env); err != nil {
			t.Fatal(err)
		}
		for _, e := range (Codex{}).Extract(domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: env.Type, Payload: line, Cwd: "/repo"}) {
			out[e.ID] = append(out[e.ID], e)
			all = append(all, e)
		}
	}
	out[""] = all
	return out
}

func codexOne(t *testing.T, got map[string][]domain.ToolEvent, id string) domain.ToolEvent {
	t.Helper()
	if len(got[id]) != 1 {
		t.Fatalf("%s: %d events", id, len(got[id]))
	}
	return got[id][0]
}

func TestCodexCommandOkAndFailed(t *testing.T) {
	got := codexFixture(t)
	ok := codexOne(t, got, "cmd-0001")
	if ok.Harness != domain.HarnessCodex || ok.Source != domain.ToolSourceTranscript || ok.Kind != domain.ToolCallCommand ||
		ok.ToolName != "exec_command" || ok.Command != "go test ./..." || ok.Status != domain.ToolStatusOK ||
		ok.ExitCode == nil || *ok.ExitCode != 0 || !strings.HasPrefix(ok.OutputExcerpt, "ok  ") || ok.TimeOrigin != domain.ToolTimeHarness {
		t.Fatalf("ok command = %+v", ok)
	}
	if ok.StartedAt == nil || ok.EndedAt == nil || ok.StartedAt.UnixMilli() != 1790000000000 || ok.EndedAt.Sub(*ok.StartedAt) != 1250*time.Millisecond {
		t.Fatalf("times = %v %v", ok.StartedAt, ok.EndedAt)
	}
	bad := codexOne(t, got, "cmd-0002")
	if bad.Status != domain.ToolStatusFailed || bad.ExitCode == nil || *bad.ExitCode != 1 || bad.Command != "go build ./cmd/app" || !bad.Failed() {
		t.Fatalf("failed command = %+v", bad)
	}
	// A command that never got an exit code (interrupted) still fails, with none.
	cut := codexOne(t, got, "cmd-0003")
	if cut.Status != domain.ToolStatusFailed || cut.ExitCode != nil || cut.OutputExcerpt != "" {
		t.Fatalf("interrupted command = %+v", cut)
	}
}

func TestCodexCommandKeepsTheRealCommandOnlyWithinTheCaps(t *testing.T) {
	long := strings.Repeat("x", domain.MaxToolCallCommandBytes*2)
	out := strings.Repeat("o", domain.MaxToolCallOutputBytes*2)
	line, _ := json.Marshal(map[string]any{"type": "event_msg", "payload": map[string]any{
		"type": "item_completed", "started_at_ms": 1, "completed_at_ms": 2,
		"item": map[string]any{"type": "CommandExecution", "id": "c", "command": []string{"bash", "-c", long}, "status": "completed", "exit_code": 0, "aggregated_output": out},
	}})
	got := Codex{}.Extract(domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: "event_msg", Payload: line})
	if len(got) != 1 || len(got[0].Command) != domain.MaxToolCallCommandBytes || len(got[0].OutputExcerpt) > domain.MaxToolCallOutputBytes {
		t.Fatalf("caps not applied: %d events, command %d, output %d", len(got), len(got[0].Command), len(got[0].OutputExcerpt))
	}
	// An argv that is not a shell wrapper is joined as is.
	if text := codexCommandText([]string{"git", "status", "--short"}); text != "git status --short" {
		t.Fatalf("argv = %q", text)
	}
}

func TestCodexMCPRecordsServerToolAndOnlyTheSizeOfTheResult(t *testing.T) {
	got := codexFixture(t)
	call := codexOne(t, got, "mcp-0001")
	if call.Kind != domain.ToolCallMCP || call.MCPServer != "context7" || call.MCPTool != "query-docs" ||
		call.ToolName != "mcp__context7__query-docs" || call.DisplayName() != "query-docs" || call.Status != domain.ToolStatusOK {
		t.Fatalf("mcp = %+v", call)
	}
	// "ABCDEFGHIJ" + "KLMNO": the text blocks only, the image is not counted.
	if call.ResponseBytes == nil || *call.ResponseBytes != 15 {
		t.Fatalf("response bytes = %v", call.ResponseBytes)
	}
	if call.Command != "" || call.OutputExcerpt != "" || len(call.FilePaths) != 0 {
		t.Fatalf("mcp kept more than names and a size: %+v", call)
	}
	// isError in the result fails the call even though the size is still known.
	isErr := codexOne(t, got, "mcp-0002")
	if isErr.Status != domain.ToolStatusFailed || isErr.ResponseBytes == nil || *isErr.ResponseBytes != 4 {
		t.Fatalf("isError mcp = %+v", isErr)
	}
	// A transport error carries no result: failed, no size.
	noResult := codexOne(t, got, "mcp-0003")
	if noResult.Status != domain.ToolStatusFailed || noResult.ResponseBytes != nil {
		t.Fatalf("no-result mcp = %+v", noResult)
	}
}

func TestCodexFileChangeIsOneEditPerFileByPathOnly(t *testing.T) {
	got := append(append(codexFixture(t)["fc-0001"], codexFixture(t)["fc-0001#2"]...), codexFixture(t)["fc-0001#3"]...)
	if len(got) != 3 {
		t.Fatalf("file change events = %+v", got)
	}
	var paths, ids []string
	for _, e := range got {
		if e.Kind != domain.ToolCallEdit || e.ToolName != "apply_patch" || len(e.FilePaths) != 1 || e.Command != "" || e.OutputExcerpt != "" || e.ResponseBytes != nil {
			t.Fatalf("edit = %+v", e)
		}
		paths = append(paths, e.FilePaths[0])
		ids = append(ids, e.ID)
	}
	// Inside the workspace the path is relative, outside it stays absolute.
	if strings.Join(paths, ",") != "/elsewhere/notes.txt,internal/util.go,main.go" {
		t.Fatalf("paths = %v", paths)
	}
	if strings.Join(ids, ",") != "fc-0001,fc-0001#2,fc-0001#3" {
		t.Fatalf("ids = %v", ids)
	}
}

func TestCodexSubagentWebAndImageItems(t *testing.T) {
	got := codexFixture(t)
	if w := codexOne(t, got, "call-wait-1"); w.Kind != domain.ToolCallSubagent || w.ToolName != "wait" || w.Status != domain.ToolStatusOK {
		t.Fatalf("collab = %+v", w)
	}
	if s := codexOne(t, got, "sub-0001"); s.Kind != domain.ToolCallSubagent || s.ToolName != "subagent.started" {
		t.Fatalf("subagent start = %+v", s)
	}
	if len(got["sub-0002"]) != 0 {
		t.Fatal("a subagent's later activity is not a call")
	}
	if w := codexOne(t, got, "ext-0001"); w.Kind != domain.ToolCallWeb || w.ToolName != "web.search" {
		t.Fatalf("web search = %+v", w)
	}
	if len(got["ext-0002"]) != 0 {
		t.Fatal("a sleep is not recorded")
	}
	if v := codexOne(t, got, "img-0001"); v.Kind != domain.ToolCallRead || v.FilePath() != "docs/shot.png" {
		t.Fatalf("image view = %+v", v)
	}
}

func TestCodexRecordsNothingElseAndNeverCodeOrContent(t *testing.T) {
	got := codexFixture(t)
	// 3 commands, 3 mcp, 3 edits (one per file), collab, subagent start, web, image view.
	if n := len(got[""]); n != 13 {
		t.Fatalf("%d events recorded", n)
	}
	// The outer code-mode `exec` call, reasoning, the abort, the session header
	// and the sleep produce nothing; the nested calls are what is recorded.
	raw, _ := json.Marshal(got[""])
	for _, leak := range []string{"CODE BODY", "SECRET", "secret search", "how to configure routing", "boom", "transport closed", "/org/project", "ABCDEFGHIJ"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("event data leaks %q", leak)
		}
	}
}

func TestCodexIgnoresHooksAndUnreadableInput(t *testing.T) {
	a := Codex{}
	if got := a.Extract(domain.ToolEventInput{Source: domain.ToolSourceHook, Event: "post-tool-use", Payload: []byte(`{"tool_name":"spawn_agent","tool_use_id":"x"}`)}); got != nil {
		t.Fatalf("a hook recorded %+v", got)
	}
	for _, payload := range []string{``, `not json`, `{"type":"event_msg"}`, `{"type":"event_msg","payload":{"type":"token_count"}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution"}}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","id":"x","command":[]}}}`} {
		if got := a.Extract(domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: "event_msg", Payload: []byte(payload)}); got != nil {
			t.Errorf("%q recorded %+v", payload, got)
		}
	}
}

func TestCodexTimesFallBackToTheRecordTimestamp(t *testing.T) {
	line := `{"timestamp":"2026-10-01T10:00:00.500Z","type":"event_msg","payload":{"type":"item_completed","item":{"type":"ImageView","id":"i","path":"/a.png"}}}`
	got := Codex{}.Extract(domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: "event_msg", Payload: []byte(line)})
	if len(got) != 1 || got[0].StartedAt == nil || got[0].EndedAt == nil || got[0].StartedAt.Format(time.RFC3339Nano) != "2026-10-01T10:00:00.5Z" || !got[0].StartedAt.Equal(*got[0].EndedAt) {
		t.Fatalf("times = %+v", got)
	}
}
