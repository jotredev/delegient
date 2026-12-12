package toolevents

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

var openCodeV2 = OpenCode{For: domain.HarnessOpenCodeV2}

// openCodeFixture reads the invented rows in testdata, which keep the key names,
// nesting, types and timestamp formats of the session_message rows written by
// opencode 2.5.0, and returns the events by call id.
func openCodeFixture(t *testing.T) map[string]domain.ToolEvent {
	t.Helper()
	f, err := os.Open("testdata/opencode_session_message_2_5.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]domain.ToolEvent{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		for _, e := range openCodeV2.Extract(domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: OpenCodeAssistantEvent, Payload: sc.Bytes(), Cwd: "/repo"}) {
			out[e.ID] = e
		}
	}
	return out
}

func TestOpenCodeCommandOkFailedAndRejected(t *testing.T) {
	got := openCodeFixture(t)
	ok := got["call_cmd_ok"]
	if ok.Harness != domain.HarnessOpenCodeV2 || ok.Source != domain.ToolSourceTranscript || ok.Kind != domain.ToolCallCommand ||
		ok.ToolName != "shell" || ok.Command != "go test ./..." || ok.Summary != "Run the tests" || ok.Status != domain.ToolStatusOK ||
		ok.ExitCode == nil || *ok.ExitCode != 0 || !strings.HasPrefix(ok.OutputExcerpt, "ok  ") || ok.TimeOrigin != domain.ToolTimeHarness {
		t.Fatalf("ok command = %+v", ok)
	}
	// The run starts when OpenCode ran the tool, not when the model wrote it.
	if ok.StartedAt == nil || ok.EndedAt == nil || ok.StartedAt.UnixMilli() != 1790000000300 || ok.EndedAt.UnixMilli() != 1790000001550 {
		t.Fatalf("times = %v %v", ok.StartedAt, ok.EndedAt)
	}
	bad := got["call_cmd_fail"]
	if bad.Status != domain.ToolStatusFailed || bad.ExitCode == nil || *bad.ExitCode != 2 || !bad.Failed() || bad.OutputExcerpt == "" {
		t.Fatalf("failed command = %+v", bad)
	}
	// A command the user refused never ran: failed, no exit code, and the
	// error text is not kept as output.
	no := got["call_cmd_rejected"]
	if no.Status != domain.ToolStatusFailed || no.ExitCode != nil || no.OutputExcerpt != "" || no.Command != "rm -rf build" {
		t.Fatalf("rejected command = %+v", no)
	}
}

func TestOpenCodeFileToolsKeepOnlyPaths(t *testing.T) {
	got := openCodeFixture(t)
	read := got["call_read_ok"]
	if read.Kind != domain.ToolCallRead || read.ToolName != "read" || read.FilePath() != "internal/app/main.go" ||
		read.Command != "" || read.OutputExcerpt != "" || read.ResponseBytes != nil {
		t.Fatalf("read = %+v", read)
	}
	if abort := got["call_read_abort"]; abort.Status != domain.ToolStatusFailed || abort.FilePath() != "/outside/notes.txt" {
		t.Fatalf("interrupted read = %+v", abort)
	}
	write := got["call_write_ok"]
	if write.Kind != domain.ToolCallEdit || write.FilePath() != "docs/new.md" || write.Command != "" || write.OutputExcerpt != "" || write.Summary != "" {
		t.Fatalf("write = %+v", write)
	}
}

func TestOpenCodeSearchCallsRecordNoQueryAndNoResult(t *testing.T) {
	got := openCodeFixture(t)
	for _, id := range []string{"call_glob_ok", "call_grep_ok", "call_grep_err"} {
		e := got[id]
		if e.Kind != domain.ToolCallSearch || e.Command != "" || e.OutputExcerpt != "" || len(e.FilePaths) != 0 || e.ResponseBytes != nil {
			t.Fatalf("%s = %+v", id, e)
		}
	}
	if got["call_grep_err"].Status != domain.ToolStatusFailed || got["call_glob_ok"].Status != domain.ToolStatusOK {
		t.Fatalf("search statuses = %v %v", got["call_grep_err"].Status, got["call_glob_ok"].Status)
	}
}

func TestOpenCodeMCPRecordsServerToolAndOnlyTheSizeOfTheResult(t *testing.T) {
	got := openCodeFixture(t)
	call := got["call_mcp_ok"]
	if call.Kind != domain.ToolCallMCP || call.MCPServer != "acme" || call.MCPTool != "lookup_item" ||
		call.ToolName != "mcp__acme__lookup_item" || call.DisplayName() != "lookup_item" || call.Status != domain.ToolStatusOK {
		t.Fatalf("mcp = %+v", call)
	}
	if call.ResponseBytes == nil || *call.ResponseBytes != 100 {
		t.Fatalf("response bytes = %v", call.ResponseBytes)
	}
	if call.Command != "" || call.OutputExcerpt != "" || len(call.FilePaths) != 0 {
		t.Fatalf("mcp kept more than names and a size: %+v", call)
	}
	if failed := got["call_mcp_err"]; failed.Status != domain.ToolStatusFailed || failed.ResponseBytes != nil {
		t.Fatalf("failed mcp = %+v", failed)
	}
}

func TestOpenCodeRunningCallAndReReadOfTheSameRow(t *testing.T) {
	got := openCodeFixture(t)
	run := got["call_cmd_running"]
	if run.Status != domain.ToolStatusRunning || run.EndedAt != nil || run.StartedAt == nil || run.Command != "sleep 600" {
		t.Fatalf("running = %+v", run)
	}
	// The same call, once its response is complete and the call never finished:
	// its outcome is unknown, not running forever.
	line := `{"id":"m","data":{"content":[{"type":"tool","id":"call_x","name":"shell","state":{"status":"running","input":{"command":"x"}},"time":{"created":1000,"ran":1100}}],"time":{"created":900,"completed":2000}}}`
	cut := openCodeV2.Extract(domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: OpenCodeAssistantEvent, Payload: []byte(line)})
	if len(cut) != 1 || cut[0].Status != domain.ToolStatusUnknown || cut[0].EndedAt == nil {
		t.Fatalf("cut off call = %+v", cut)
	}
}

func TestOpenCodeNamedToolsAndUnrecordedOnes(t *testing.T) {
	tool := func(name, input string) string {
		return `{"id":"m","data":{"content":[{"type":"tool","id":"c1","name":"` + name + `","state":{"status":"completed","input":` + input + `},"time":{"created":1,"ran":2,"completed":3}}]}}`
	}
	cases := []struct {
		name, input, kind string
	}{
		{"webfetch", `{"url":"https://example.invalid/a"}`, domain.ToolCallWeb},
		{"websearch", `{"query":"q"}`, domain.ToolCallWeb},
		{"task", `{"prompt":"p"}`, domain.ToolCallSubagent},
		{"edit", `{"filePath":"/repo/a.go","oldString":"a","newString":"b"}`, domain.ToolCallEdit},
		{"skill", `{"name":"review"}`, domain.ToolCallSkill},
		{"mcp__srv__do-it", `{}`, domain.ToolCallMCP},
	}
	for _, c := range cases {
		got := openCodeV2.Extract(domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: OpenCodeAssistantEvent, Payload: []byte(tool(c.name, c.input)), Cwd: "/repo"})
		if len(got) != 1 || got[0].Kind != c.kind {
			t.Fatalf("%s = %+v", c.name, got)
		}
		if got[0].Command != "" || got[0].Summary != "" {
			t.Fatalf("%s kept input: %+v", c.name, got[0])
		}
	}
	if e := openCodeV2.Extract(domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: OpenCodeAssistantEvent, Payload: []byte(tool("edit", `{"filePath":"/repo/a.go"}`)), Cwd: "/repo"}); e[0].FilePath() != "a.go" {
		t.Fatalf("edit path = %v", e[0].FilePaths)
	}
	for _, name := range []string{"todowrite", "question"} {
		if got := openCodeV2.Extract(domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: OpenCodeAssistantEvent, Payload: []byte(tool(name, `{}`))}); len(got) != 0 {
			t.Fatalf("%s recorded: %+v", name, got)
		}
	}
	// A patch that names no path, a call without an id and a non-assistant row.
	for _, line := range []string{
		tool("edit", `{"patch":"*** Begin Patch"}`),
		`{"id":"m","data":{"content":[{"type":"tool","name":"read","state":{"status":"completed","input":{"path":"/a"}}}]}}`,
		`not json`,
	} {
		if got := openCodeV2.Extract(domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: OpenCodeAssistantEvent, Payload: []byte(line)}); len(got) != 0 {
			t.Fatalf("%q recorded: %+v", line, got)
		}
	}
	if got := openCodeV2.Extract(domain.ToolEventInput{Source: domain.ToolSourceHook, Event: OpenCodeAssistantEvent, Payload: []byte(tool("read", `{"path":"/a"}`))}); len(got) != 0 {
		t.Fatalf("hook source recorded: %+v", got)
	}
}

func TestOpenCodeCommandCaps(t *testing.T) {
	long := strings.Repeat("x", domain.MaxToolCallCommandBytes*2)
	out := strings.Repeat("o", domain.MaxToolCallOutputBytes*2)
	line, _ := json.Marshal(map[string]any{"id": "m", "data": map[string]any{"content": []any{map[string]any{
		"type": "tool", "id": "c", "name": "shell",
		"state": map[string]any{"status": "completed", "input": map[string]any{"command": long}, "content": []any{map[string]any{"type": "text", "text": out}}, "metadata": map[string]any{"exit": 0}},
		"time":  map[string]any{"created": 1, "ran": 2, "completed": 3},
	}}}})
	got := openCodeV2.Extract(domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: OpenCodeAssistantEvent, Payload: line})
	if len(got) != 1 || len(got[0].Command) != domain.MaxToolCallCommandBytes || len(got[0].OutputExcerpt) > domain.MaxToolCallOutputBytes {
		t.Fatalf("caps not applied: %+v", got)
	}
}

func TestOpenCodeNeverKeepsArgumentsOrResultText(t *testing.T) {
	for id, e := range openCodeFixture(t) {
		if e.Kind == domain.ToolCallCommand {
			continue
		}
		encoded, _ := json.Marshal(e)
		for _, secret := range []string{"secret-argument", "invented file text", "invented new file body", "TODO", "**/*.go", "a.go"} {
			if strings.Contains(string(encoded), secret) {
				t.Fatalf("%s kept %q: %s", id, secret, encoded)
			}
		}
	}
}
