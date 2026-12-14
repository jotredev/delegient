package toolevents

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

var chatT0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

// chatExtract runs the chat adapter on one activity written the way the drivers
// write it (acp/client.go toolEvent, codexappserver/normalize.go activityDetail).
// No captured session of any harness was available: the payloads keep the key
// names and types of the drivers' own detail maps, with invented content.
func chatExtract(t *testing.T, kind, status, detail, output string) []domain.ToolEvent {
	t.Helper()
	a := ChatActivity{ID: "act-1", Kind: kind, Status: status, Detail: json.RawMessage(detail), CommandOutput: output,
		StartedAt: chatT0, UpdatedAt: chatT0.Add(2 * time.Second)}
	return Chat{For: domain.HarnessClaudeCode}.Extract(ChatInput(a, "/repo"))
}

func one(t *testing.T, evs []domain.ToolEvent) domain.ToolEvent {
	t.Helper()
	if len(evs) != 1 {
		t.Fatalf("events = %+v", evs)
	}
	return evs[0]
}

func TestChatACPReadSearchFetchAreNotMCP(t *testing.T) {
	read := one(t, chatExtract(t, "mcp_tool", "completed",
		`{"protocol":"acp","toolKind":"read","locations":[{"path":"/repo/a.go","line":3}],"input":{"file_path":"/repo/a.go"},"output":"package a","providerToolName":"Read"}`, ""))
	if read.Kind != domain.ToolCallRead || read.MCPServer != "" || read.MCPTool != "" || read.ToolName != "Read" ||
		len(read.FilePaths) != 1 || read.FilePaths[0] != "a.go" || read.Command != "" || read.OutputExcerpt != "" || read.ResponseBytes != nil {
		t.Fatalf("read = %+v", read)
	}
	if read.Source != domain.ToolSourceChat || read.TimeOrigin != domain.ToolTimeReceived || read.Status != domain.ToolStatusOK {
		t.Fatalf("read meta = %+v", read)
	}
	for kind, want := range map[string]string{"search": domain.ToolCallSearch, "fetch": domain.ToolCallWeb, "other": domain.ToolCallOther, "": domain.ToolCallOther} {
		ev := one(t, chatExtract(t, "mcp_tool", "completed", `{"protocol":"acp","toolKind":"`+kind+`","input":{"pattern":"secret"},"output":"hit"}`, ""))
		if ev.Kind != want || ev.MCPServer != "" || ev.Command != "" || ev.OutputExcerpt != "" {
			t.Errorf("toolKind %q: %+v, want kind %s", kind, ev, want)
		}
	}
}

func TestChatACPClaudeMCPIsIdentifiedByToolName(t *testing.T) {
	ev := one(t, chatExtract(t, "mcp_tool", "completed",
		`{"protocol":"acp","toolKind":"other","providerToolName":"mcp__github__create_issue","input":{"title":"private"},"output":"{\"id\":1}","outputBytes":2048}`, ""))
	if ev.Kind != domain.ToolCallMCP || ev.MCPServer != "github" || ev.MCPTool != "create_issue" || ev.DisplayName() != "create_issue" {
		t.Fatalf("mcp = %+v", ev)
	}
	if ev.ResponseBytes == nil || *ev.ResponseBytes != 2048 {
		t.Fatalf("response bytes = %v", ev.ResponseBytes)
	}
	if ev.Command != "" || ev.OutputExcerpt != "" {
		t.Fatalf("mcp kept content: %+v", ev)
	}
}

func TestChatResponseBytesFallsBackToUncutOutput(t *testing.T) {
	ev := one(t, chatExtract(t, "mcp_tool", "completed", `{"protocol":"acp","providerToolName":"mcp__a__b","output":"hello"}`, ""))
	if ev.ResponseBytes == nil || *ev.ResponseBytes != 5 {
		t.Fatalf("uncut output = %v", ev.ResponseBytes)
	}
	cut := one(t, chatExtract(t, "mcp_tool", "completed", `{"protocol":"acp","providerToolName":"mcp__a__b","output":"hello","outputTruncated":true}`, ""))
	if cut.ResponseBytes != nil {
		t.Fatalf("a cut output has no known size: %v", *cut.ResponseBytes)
	}
}

func TestChatACPCommand(t *testing.T) {
	ev := one(t, chatExtract(t, "command", "completed",
		`{"protocol":"acp","toolKind":"execute","command":"go test ./...","rawCommand":"/bin/zsh -lc 'go test ./...'","exitCode":2,"providerToolName":"Bash","input":{"command":"x"}}`, "FAIL"))
	if ev.Kind != domain.ToolCallCommand || ev.Command != "go test ./..." || ev.OutputExcerpt != "FAIL" || ev.ToolName != "Bash" {
		t.Fatalf("command = %+v", ev)
	}
	if ev.ExitCode == nil || *ev.ExitCode != 2 || ev.Status != domain.ToolStatusFailed {
		t.Fatalf("exit = %v status = %s", ev.ExitCode, ev.Status)
	}
	// No exit code from the agent: none invented, the status is the protocol's.
	none := one(t, chatExtract(t, "command", "completed", `{"protocol":"acp","toolKind":"execute","command":"ls"}`, ""))
	if none.ExitCode != nil || none.Status != domain.ToolStatusOK || none.ToolName != "command" {
		t.Fatalf("no exit = %+v", none)
	}
}

func TestChatCommandCaps(t *testing.T) {
	long := strings.Repeat("x", 3*domain.MaxToolCallCommandBytes)
	out := strings.Repeat("o", 3*domain.MaxToolCallOutputBytes)
	ev := one(t, chatExtract(t, "command", "completed", `{"command":"`+long+`"}`, out))
	if len(ev.Command) != domain.MaxToolCallCommandBytes || len(ev.OutputExcerpt) > domain.MaxToolCallOutputBytes {
		t.Fatalf("caps: command %d output %d", len(ev.Command), len(ev.OutputExcerpt))
	}
}

func TestChatACPEditPathsAndSubagent(t *testing.T) {
	evs := chatExtract(t, "file_change", "completed",
		`{"protocol":"acp","toolKind":"edit","locations":[{"path":"/repo/a.go"},{"path":"/other/b.go"}],"files":[{"path":"/repo/a.go","patch":"SECRET","oldText":"x","newText":"y"}],"nestedAgent":true,"parentProviderItemId":"p1"}`, "")
	if len(evs) != 2 || evs[0].Kind != domain.ToolCallEdit || evs[0].FilePaths[0] != "a.go" || evs[1].FilePaths[0] != "/other/b.go" ||
		evs[1].ID != "act-1#2" || !evs[0].Subagent {
		t.Fatalf("edits = %+v", evs)
	}
	// Without locations the files of the diff name the paths.
	fromFiles := one(t, chatExtract(t, "file_change", "completed", `{"protocol":"acp","toolKind":"delete","files":[{"path":"/repo/gone.go"}]}`, ""))
	if fromFiles.FilePaths[0] != "gone.go" {
		t.Fatalf("files = %+v", fromFiles)
	}
}

func TestChatACPSkillSubagentAndNestedReply(t *testing.T) {
	skill := one(t, chatExtract(t, "mcp_tool", "completed", `{"protocol":"acp","toolKind":"other","providerToolName":"Skill","input":{"skill":"review","args":"private"}}`, ""))
	if skill.Kind != domain.ToolCallSkill || skill.SkillName != "review" {
		t.Fatalf("skill = %+v", skill)
	}
	task := one(t, chatExtract(t, "mcp_tool", "completed", `{"protocol":"acp","toolKind":"think","providerToolName":"Task"}`, ""))
	if task.Kind != domain.ToolCallSubagent {
		t.Fatalf("task = %+v", task)
	}
	// The streamed text of a subagent's reply is an activity, not a tool call.
	if evs := chatExtract(t, "mcp_tool", "running", `{"protocol":"acp","nestedAgent":true,"parentProviderItemId":"p1"}`, ""); len(evs) != 0 {
		t.Fatalf("subagent reply = %+v", evs)
	}
}

func TestChatStatusMapping(t *testing.T) {
	for status, want := range map[string]domain.ToolStatus{
		"running": domain.ToolStatusRunning, "pending": domain.ToolStatusRunning, "completed": domain.ToolStatusOK,
		"failed": domain.ToolStatusFailed, "cancelled": domain.ToolStatusUnknown, "recovered": domain.ToolStatusUnknown,
	} {
		ev := one(t, chatExtract(t, "command", status, `{"command":"x"}`, ""))
		if ev.Status != want {
			t.Errorf("%s -> %s, want %s", status, ev.Status, want)
		}
		if (want == domain.ToolStatusRunning) != (ev.EndedAt == nil) {
			t.Errorf("%s: ended = %v", status, ev.EndedAt)
		}
	}
}

func TestChatCodexAppServer(t *testing.T) {
	cmd := one(t, chatExtract(t, "command", "completed",
		`{"command":"npm test","rawCommand":"/bin/zsh -lc 'npm test'","cwd":"/repo","output":"ok","exitCode":0,"durationMs":1500}`, ""))
	if cmd.Kind != domain.ToolCallCommand || cmd.Command != "npm test" || cmd.OutputExcerpt != "ok" || cmd.ExitCode == nil || *cmd.ExitCode != 0 {
		t.Fatalf("command = %+v", cmd)
	}
	if got := cmd.EndedAt.Sub(*cmd.StartedAt); got != 1500*time.Millisecond {
		t.Fatalf("duration = %s", got)
	}
	mcp := one(t, chatExtract(t, "mcp_tool", "completed",
		`{"server":"probe","toolName":"slow_echo","arguments":{"text":"private"},"result":{"content":[{"type":"text","text":"echo"}]},"resultBytes":4}`, ""))
	if mcp.Kind != domain.ToolCallMCP || mcp.MCPServer != "probe" || mcp.MCPTool != "slow_echo" || mcp.ToolName != "mcp__probe__slow_echo" ||
		mcp.ResponseBytes == nil || *mcp.ResponseBytes != 4 {
		t.Fatalf("mcp = %+v", mcp)
	}
	failed := one(t, chatExtract(t, "mcp_tool", "completed", `{"server":"probe","toolName":"t","error":"boom"}`, ""))
	if failed.Status != domain.ToolStatusFailed {
		t.Fatalf("error status = %s", failed.Status)
	}
	web := one(t, chatExtract(t, "command", "completed", `{"query":"private search"}`, ""))
	if web.Kind != domain.ToolCallWeb || web.Command != "" || web.ToolName != "web_search" {
		t.Fatalf("web = %+v", web)
	}
	edit := chatExtract(t, "file_change", "completed", `{"files":[{"path":"/repo/x.go","status":"modified","patch":"SECRET"},{"path":"/repo/y.go","status":"added"}]}`, "")
	if len(edit) != 2 || edit[0].Kind != domain.ToolCallEdit || edit[0].FilePaths[0] != "x.go" || edit[1].FilePaths[0] != "y.go" {
		t.Fatalf("edit = %+v", edit)
	}
	spawn := one(t, chatExtract(t, "mcp_tool", "running", `{"providerToolName":"spawnAgent","background":true,"input":{"prompt":"private"}}`, ""))
	if spawn.Kind != domain.ToolCallSubagent {
		t.Fatalf("spawn = %+v", spawn)
	}
}

func TestChatUnrealToolIsNotMCP(t *testing.T) {
	ev := one(t, chatExtract(t, "mcp_tool", "completed", `{"name":"scene_query","arguments":"{\"a\":1}"}`, ""))
	if ev.Kind != domain.ToolCallOther || ev.ToolName != "scene_query" || ev.MCPServer != "" {
		t.Fatalf("unreal = %+v", ev)
	}
}

func TestChatIgnoresWhatIsNotAToolCall(t *testing.T) {
	for _, kind := range []string{"reasoning", "plan", "approval", "usage", "error", "system", "user_input"} {
		if evs := chatExtract(t, kind, "completed", `{"toolKind":"read"}`, ""); len(evs) != 0 {
			t.Errorf("%s produced %+v", kind, evs)
		}
	}
	chat := Chat{For: domain.HarnessClaudeCode}
	if chat.Extract(domain.ToolEventInput{Source: domain.ToolSourceHook, Event: ChatEventActivity, Payload: []byte(`{}`)}) != nil ||
		chat.Extract(ChatInput(ChatActivity{Kind: "command"}, "")) != nil ||
		chat.Extract(domain.ToolEventInput{Source: domain.ToolSourceChat, Event: ChatEventActivity, Payload: []byte(`not json`)}) != nil {
		t.Fatal("bad input produced events")
	}
}

func TestChatNeverCarriesContent(t *testing.T) {
	secret := "TOPSECRET"
	for _, c := range []struct{ kind, detail string }{
		{"mcp_tool", `{"protocol":"acp","toolKind":"other","providerToolName":"mcp__a__b","input":{"k":"` + secret + `"},"output":"` + secret + `","content":[{"text":"` + secret + `"}]}`},
		{"mcp_tool", `{"server":"a","toolName":"b","arguments":{"k":"` + secret + `"},"result":{"content":[{"text":"` + secret + `"}]}}`},
		{"file_change", `{"files":[{"path":"/repo/a","patch":"` + secret + `","oldText":"` + secret + `","newText":"` + secret + `"}]}`},
		{"mcp_tool", `{"protocol":"acp","toolKind":"read","locations":[{"path":"/repo/a"}],"output":"` + secret + `","content":"` + secret + `"}`},
	} {
		for _, ev := range chatExtract(t, c.kind, "completed", c.detail, "") {
			if b, _ := json.Marshal(ev); strings.Contains(string(b), secret) {
				t.Errorf("%s event carries content: %s", c.kind, b)
			}
		}
	}
}

func TestDefaultRegistryHasAChatAdapterPerChatHarness(t *testing.T) {
	r := Default()
	if len(ChatHarnesses) != 19 {
		t.Fatalf("chat harnesses = %d", len(ChatHarnesses))
	}
	in := ChatInput(ChatActivity{ID: "a", Kind: "command", Status: "completed", Detail: json.RawMessage(`{"command":"ls"}`), StartedAt: chatT0}, "")
	for _, h := range ChatHarnesses {
		evs := r.Extract(h, in)
		if len(evs) != 1 || evs[0].Harness != h || evs[0].Source != domain.ToolSourceChat {
			t.Errorf("%s: %+v", h, evs)
		}
	}
	// A chat input never reaches a terminal adapter, nor the reverse.
	if evs := r.Extract(domain.HarnessAider, in); len(evs) != 0 {
		t.Errorf("aider has no chat driver: %+v", evs)
	}
	if _, ok := r.Lookup(domain.HarnessCursor); ok {
		t.Error("registering chat adapters must not register terminal ones")
	}
}
