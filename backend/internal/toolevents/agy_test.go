package toolevents

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protowire"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// The helpers build the blobs of a `steps` row the way agy 1.5.27 writes them:
// same field numbers, nesting, enum values and Timestamp encoding, content
// invented.

func pbVarint(number protowire.Number, v uint64) []byte {
	return protowire.AppendVarint(protowire.AppendTag(nil, number, protowire.VarintType), v)
}

func pbBytes(number protowire.Number, v []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(nil, number, protowire.BytesType), v)
}

func pbCat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

var agyBase = time.Date(2026, 11, 4, 11, 0, 0, 0, time.UTC)

// pbTime is a google.protobuf.Timestamp offset ms after agyBase.
func pbTime(number protowire.Number, offsetMS int64) []byte {
	at := agyBase.Add(time.Duration(offsetMS) * time.Millisecond)
	return pbBytes(number, pbCat(pbVarint(1, uint64(at.Unix())), pbVarint(2, uint64(at.Nanosecond()))))
}

type agyState struct {
	state uint64
	at    int64
}

// agyMetadata is a tool step's metadata blob. started is the `.32` time; the
// history lists every state with its time.
func agyMetadata(id, name, args string, created, started, ended int64, history ...agyState) []byte {
	var hist []byte
	for _, h := range history {
		hist = append(hist, pbBytes(1, pbCat(pbVarint(1, h.state), pbTime(2, h.at)))...)
	}
	out := pbCat(
		pbTime(1, created),
		pbVarint(3, 2),
		pbBytes(4, pbCat(pbBytes(1, []byte(id)), pbBytes(2, []byte(name)), pbBytes(3, []byte(args)))),
		pbTime(6, created), pbTime(7, created), pbTime(8, ended),
		pbBytes(12, []byte("5b0b6d8e-0000-4000-8000-000000000001")),
		pbBytes(26, hist),
	)
	if started > 0 {
		out = append(out, pbTime(32, started)...)
	}
	return out
}

// agyPayload is a tool step's step_payload blob: the result at .140.2. text is
// the text handed to the model (.1); a command's terminal result sits at
// .3.10.3 with its exit code (.3) and output (.4).
func agyPayload(text string, terminal []byte) []byte {
	body := pbBytes(1, []byte(text))
	if terminal != nil {
		body = append(body, pbBytes(3, pbBytes(10, pbBytes(3, terminal)))...)
	}
	return pbCat(pbVarint(1, 132), pbVarint(4, 3), pbBytes(140, pbBytes(2, body)))
}

func agyTerminal(command string, exit uint64, output string) []byte {
	return pbCat(pbBytes(1, []byte(command)), pbBytes(2, []byte("zsh")), pbVarint(3, exit), pbBytes(4, []byte(output)))
}

func ms(offset int64) int64 { return agyBase.Add(time.Duration(offset) * time.Millisecond).UnixMilli() }

// extractAgy decodes a step and extracts its event.
func extractAgy(t *testing.T, metadata, payload []byte, dir string) []domain.ToolEvent {
	t.Helper()
	step, ok := DecodeAgyStep(metadata, payload)
	if !ok {
		return nil
	}
	step.Dir = dir
	raw, err := json.Marshal(step)
	if err != nil {
		t.Fatal(err)
	}
	return Agy{}.Extract(domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: AgyStepEvent, Payload: raw})
}

func oneAgy(t *testing.T, metadata, payload []byte) domain.ToolEvent {
	t.Helper()
	got := extractAgy(t, metadata, payload, "/work/app")
	if len(got) != 1 {
		t.Fatalf("events = %+v, want one", got)
	}
	return got[0]
}

func TestAgyCommandOkFailedBackgroundAndCancelled(t *testing.T) {
	args := `{"CommandLine":"go test ./...","WaitMsBeforeAsync":5000,"toolSummary":"Run the tests","Cwd":"/work/app"}`
	done := []agyState{{1, 100}, {2, 120}, {3, 1500}}
	ok := oneAgy(t,
		agyMetadata("ab12_cdef01", "run_command", args, 100, 120, 1500, done...),
		agyPayload("Ran command. Output: ok", agyTerminal("go test ./...", 0, "ok  \tapp\t0.2s\n")))
	if ok.ID != "ab12_cdef01" || ok.Harness != domain.HarnessAgy || ok.Source != domain.ToolSourceTranscript || ok.Kind != domain.ToolCallCommand ||
		ok.ToolName != "run_command" || ok.Command != "go test ./..." || ok.Summary != "Run the tests" || ok.Status != domain.ToolStatusOK ||
		ok.ExitCode == nil || *ok.ExitCode != 0 || !strings.HasPrefix(ok.OutputExcerpt, "ok  ") || ok.TimeOrigin != domain.ToolTimeHarness || ok.Subagent {
		t.Fatalf("ok command = %+v", ok)
	}
	// The call starts when agy began to run it, not when the model wrote it.
	if ok.StartedAt == nil || ok.EndedAt == nil || ok.StartedAt.UnixMilli() != ms(120) || ok.EndedAt.UnixMilli() != ms(1500) {
		t.Fatalf("times = %v %v", ok.StartedAt, ok.EndedAt)
	}
	if ok.ResponseBytes != nil {
		t.Fatalf("a command reports no response size: %d", *ok.ResponseBytes)
	}

	bad := oneAgy(t,
		agyMetadata("ab12_cdef02", "run_command", args, 100, 120, 900, done...),
		agyPayload("x", agyTerminal("go test ./...", 2, "FAIL\n")))
	if bad.Status != domain.ToolStatusFailed || bad.ExitCode == nil || *bad.ExitCode != 2 || !bad.Failed() || bad.OutputExcerpt != "FAIL\n" {
		t.Fatalf("failed command = %+v", bad)
	}

	// agy's own error state: the command never produced an exit code.
	errored := oneAgy(t,
		agyMetadata("ab12_cdef03", "run_command", args, 100, 120, 200, agyState{1, 100}, agyState{2, 120}, agyState{7, 200}),
		agyPayload("rejected", nil))
	if errored.Status != domain.ToolStatusFailed || errored.ExitCode != nil || errored.OutputExcerpt != "" {
		t.Fatalf("errored command = %+v", errored)
	}

	// A command left running in the background reports no terminal result.
	background := oneAgy(t,
		agyMetadata("ab12_cdef04", "run_command", args, 100, 120, 300, done...),
		agyPayload("Started in the background", nil))
	if background.Status != domain.ToolStatusOK || background.ExitCode != nil || background.OutputExcerpt != "" {
		t.Fatalf("background command = %+v", background)
	}

	// The user cancelled it: the outcome is not known, whatever the output.
	cancelled := oneAgy(t,
		agyMetadata("ab12_cdef05", "run_command", args, 100, 120, 5000, agyState{1, 100}, agyState{2, 120}, agyState{6, 5000}),
		agyPayload("x", agyTerminal("sleep 60", 130, "")))
	if cancelled.Status != domain.ToolStatusUnknown || cancelled.EndedAt == nil {
		t.Fatalf("cancelled command = %+v", cancelled)
	}
}

func TestAgyInFlightWaitingAndClearedCalls(t *testing.T) {
	args := `{"CommandLine":"make build","toolSummary":"Build"}`
	running := oneAgy(t, agyMetadata("ab12_run001", "run_command", args, 100, 120, 120, agyState{1, 100}, agyState{2, 120}), nil)
	if running.Status != domain.ToolStatusRunning || running.EndedAt != nil || running.StartedAt == nil || running.StartedAt.UnixMilli() != ms(120) {
		t.Fatalf("running = %+v", running)
	}

	// The user was asked for permission: the call ran when the wait ended.
	waited := oneAgy(t,
		agyMetadata("ab12_wait01", "run_command", args, 100, 100, 9000,
			agyState{1, 100}, agyState{2, 110}, agyState{9, 120}, agyState{2, 8000}, agyState{3, 9000}),
		agyPayload("x", agyTerminal("make build", 0, "done")))
	if waited.Status != domain.ToolStatusOK || waited.StartedAt.UnixMilli() != ms(8000) || waited.EndedAt.UnixMilli() != ms(9000) {
		t.Fatalf("waited = %+v", waited)
	}
	pending := oneAgy(t, agyMetadata("ab12_wait02", "run_command", args, 100, 100, 100, agyState{1, 100}, agyState{2, 110}, agyState{9, 120}), nil)
	if pending.Status != domain.ToolStatusRunning || pending.EndedAt != nil {
		t.Fatalf("waiting for permission = %+v", pending)
	}

	// A step whose result agy later cleared still reports its call and outcome.
	cleared := oneAgy(t, agyMetadata("ab12_clr001", "run_command", args, 100, 120, 500, agyState{1, 100}, agyState{2, 120}, agyState{3, 500}), nil)
	if cleared.Status != domain.ToolStatusOK || cleared.Command != "make build" || cleared.ExitCode != nil || cleared.OutputExcerpt != "" {
		t.Fatalf("cleared = %+v", cleared)
	}

	// Rejected as invalid before it ran.
	invalid := oneAgy(t, agyMetadata("ab12_inv001", "run_command", args, 100, 0, 100, agyState{1, 100}, agyState{4, 100}), nil)
	if invalid.Status != domain.ToolStatusUnknown || invalid.StartedAt == nil || invalid.StartedAt.UnixMilli() != ms(100) {
		t.Fatalf("invalid = %+v", invalid)
	}
}

func TestAgyCommandIsCappedAndItsOutputExcerpted(t *testing.T) {
	long := strings.Repeat("c", domain.MaxToolCallCommandBytes+500)
	args, _ := json.Marshal(map[string]any{"CommandLine": long, "toolSummary": "x"})
	out := strings.Repeat("o", domain.MaxToolCallOutputBytes*3)
	ev := oneAgy(t,
		agyMetadata("ab12_big001", "run_command", string(args), 100, 120, 500, agyState{1, 100}, agyState{2, 120}, agyState{3, 500}),
		agyPayload("x", agyTerminal("c", 0, out)))
	if len(ev.Command) != domain.MaxToolCallCommandBytes || len(ev.OutputExcerpt) > domain.MaxToolCallOutputBytes || !strings.Contains(ev.OutputExcerpt, "truncated") {
		t.Fatalf("command %d bytes, excerpt %d bytes", len(ev.Command), len(ev.OutputExcerpt))
	}
}

func TestAgyFileToolsKeepOnlyPaths(t *testing.T) {
	done := []agyState{{1, 100}, {2, 120}, {3, 400}}
	meta := func(id, name, args string) []byte { return agyMetadata(id, name, args, 100, 120, 400, done...) }
	cases := []struct {
		name, tool, args, kind, path string
	}{
		{"read", "read_file", `{"Path":"/work/app/src/main.go","StartLine":1,"EndLine":40}`, domain.ToolCallRead, "src/main.go"},
		{"view", "view_file", `{"AbsolutePath":"/work/app/README.md","toolAction":"View","toolSummary":"Read it"}`, domain.ToolCallRead, "README.md"},
		{"edit", "edit_file", `{"Path":"/work/app/a.go","Target":"SECRET-OLD","Replacement":"SECRET-NEW"}`, domain.ToolCallEdit, "a.go"},
		{"write", "write_file", `{"Path":"/work/app/b.go","Content":"SECRET-BODY","Overwrite":true}`, domain.ToolCallEdit, "b.go"},
		{"replace", "replace_file_content", `{"TargetFile":"/work/app/c.go","TargetContent":"SECRET-OLD","ReplacementContent":"SECRET-NEW"}`, domain.ToolCallEdit, "c.go"},
		{"write_to", "write_to_file", `{"TargetFile":"/elsewhere/d.go","CodeContent":"SECRET-BODY"}`, domain.ToolCallEdit, "/elsewhere/d.go"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ev := oneAgy(t, meta("ab12_"+c.name, c.tool, c.args), agyPayload("SECRET-RESULT", nil))
			if ev.Kind != c.kind || ev.ToolName != c.tool || len(ev.FilePaths) != 1 || ev.FilePaths[0] != c.path || ev.Status != domain.ToolStatusOK {
				t.Fatalf("event = %+v", ev)
			}
			if ev.Command != "" || ev.OutputExcerpt != "" || ev.ResponseBytes != nil || ev.Summary != "" {
				t.Fatalf("a file tool kept more than its path: %+v", ev)
			}
			if raw, _ := json.Marshal(ev); strings.Contains(string(raw), "SECRET") {
				t.Fatalf("event leaked content: %s", raw)
			}
		})
	}
	if got := extractAgy(t, meta("ab12_nopath", "edit_file", `{"Edits":[{}]}`), nil, "/work/app"); got != nil {
		t.Fatalf("an edit with no path was recorded: %+v", got)
	}
}

func TestAgyMCPCallKeepsOnlyNamesAndTheResponseSize(t *testing.T) {
	args := `{"ServerName":"docs","ToolName":"search","Arguments":"{\"query\":\"SECRET-QUERY\"}","toolSummary":"Look it up"}`
	result := strings.Repeat("r", 1234)
	ev := oneAgy(t,
		agyMetadata("ab12_mcp001", "call_mcp_tool", args, 100, 120, 900, agyState{1, 100}, agyState{2, 120}, agyState{3, 900}),
		agyPayload(result, nil))
	if ev.Kind != domain.ToolCallMCP || ev.MCPServer != "docs" || ev.MCPTool != "search" || ev.ToolName != "mcp__docs__search" ||
		ev.DisplayName() != "search" || ev.ResponseBytes == nil || *ev.ResponseBytes != 1234 || ev.Status != domain.ToolStatusOK {
		t.Fatalf("mcp = %+v", ev)
	}
	if ev.Command != "" || ev.OutputExcerpt != "" || ev.Summary != "" {
		t.Fatalf("an MCP call kept command-only fields: %+v", ev)
	}
	if raw, _ := json.Marshal(ev); strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "rrrr") {
		t.Fatalf("event leaked content: %s", raw)
	}

	// A failed MCP call has no response size.
	failed := oneAgy(t,
		agyMetadata("ab12_mcp002", "call_mcp_tool", args, 100, 120, 900, agyState{1, 100}, agyState{2, 120}, agyState{7, 900}),
		agyPayload("server error text", nil))
	if failed.Status != domain.ToolStatusFailed || failed.ResponseBytes != nil {
		t.Fatalf("failed mcp = %+v", failed)
	}
	if got := extractAgy(t, agyMetadata("ab12_mcp003", "call_mcp_tool", `{"ServerName":"docs"}`, 100, 120, 900, agyState{3, 900}), nil, ""); got != nil {
		t.Fatalf("an MCP call with no tool name was recorded: %+v", got)
	}
}

func TestAgySearchWebSubagentAndUnrecordedTools(t *testing.T) {
	done := []agyState{{1, 100}, {2, 120}, {3, 400}}
	meta := func(name, args string) []byte { return agyMetadata("ab12_"+name, name, args, 100, 120, 400, done...) }
	for name, kind := range map[string]string{
		"grep_search": domain.ToolCallSearch, "find_by_name": domain.ToolCallSearch, "list_dir": domain.ToolCallSearch,
		"search_web": domain.ToolCallWeb, "read_url_content": domain.ToolCallWeb, "invoke_subagent": domain.ToolCallSubagent,
	} {
		ev := oneAgy(t, meta(name, `{"Query":"SECRET-Q","query":"SECRET-Q","Prompt":"SECRET-PROMPT","Url":"https://x.test/SECRET"}`), agyPayload("SECRET-RESULT", nil))
		if ev.Kind != kind || ev.ToolName != name || ev.Command != "" || len(ev.FilePaths) != 0 || ev.ResponseBytes != nil || ev.Subagent {
			t.Errorf("%s = %+v", name, ev)
		}
		if raw, _ := json.Marshal(ev); strings.Contains(string(raw), "SECRET") {
			t.Errorf("%s leaked content: %s", name, raw)
		}
	}
	for _, name := range []string{"manage_task", "update_steps", "schedule", "send_message", "manage_subagents", "define_subagent", "ask_question", "finish", "unknown_tool"} {
		if got := extractAgy(t, meta(name, `{}`), nil, ""); got != nil {
			t.Errorf("%s was recorded: %+v", name, got)
		}
	}
}

func TestAgyIgnoresWhatIsNotAToolStepAndSurvivesGarbage(t *testing.T) {
	if _, ok := DecodeAgyStep(nil, nil); ok {
		t.Fatal("empty metadata decoded")
	}
	if _, ok := DecodeAgyStep([]byte{0xff, 0xff, 0xff}, nil); ok {
		t.Fatal("garbage metadata decoded")
	}
	// A truncated payload still reports the call.
	meta := agyMetadata("ab12_trunc01", "run_command", `{"CommandLine":"ls"}`, 100, 120, 200, agyState{1, 100}, agyState{2, 120}, agyState{3, 200})
	if got := extractAgy(t, meta, []byte{0x8a, 0x11, 0xff}, ""); len(got) != 1 || got[0].Command != "ls" {
		t.Fatalf("truncated payload = %+v", got)
	}
	a := Agy{}
	for _, in := range []domain.ToolEventInput{
		{Source: domain.ToolSourceHook, Event: AgyStepEvent, Payload: []byte(`{"id":"x","name":"run_command","command":"ls"}`)},
		{Source: domain.ToolSourceTranscript, Event: "other", Payload: []byte(`{"id":"x","name":"run_command","command":"ls"}`)},
		{Source: domain.ToolSourceTranscript, Event: AgyStepEvent, Payload: []byte(`not json`)},
		{Source: domain.ToolSourceTranscript, Event: AgyStepEvent, Payload: []byte(`{"name":"run_command","command":"ls"}`)},
	} {
		if got := a.Extract(in); got != nil {
			t.Errorf("%+v extracted %+v", in, got)
		}
	}
}

func TestAgyAdapterIsRegisteredAndDeclaredProvided(t *testing.T) {
	adapter, ok := Default().Lookup(domain.HarnessAgy)
	if !ok || adapter.Harness() != domain.HarnessAgy || !adapter.Verified() {
		t.Fatalf("agy adapter = %v %v", adapter, ok)
	}
	for _, c := range All() {
		if c.Harness != domain.HarnessAgy {
			continue
		}
		if c.Status != SupportProvided {
			t.Fatalf("agy status = %s", c.Status)
		}
		for _, f := range c.Fields {
			if f.Field == FieldSubagent {
				if f.Status != SupportNotYet || f.Reason == "" {
					t.Errorf("agy.subagent = %+v, want not_yet with a reason", f)
				}
				continue
			}
			if f.Status != SupportProvided || f.Source != domain.ToolSourceTranscript {
				t.Errorf("agy.%s = %+v", f.Field, f)
			}
		}
		return
	}
	t.Fatal("agy not declared")
}
