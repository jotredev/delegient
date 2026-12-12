package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func sendToolHook(t *testing.T, event, payload string) setActivityAPIRequest {
	t.Helper()
	t.Setenv("DELEGIENT_SESSION_ID", "qa-1")
	t.Setenv("DELEGIENT_RUNTIME_LAUNCH_ID", "launch-1")
	cfg := setConfigEnv(t)
	srv, capture := activityServer(t, http.StatusOK, `{"ok":true}`)
	writeRunFileFor(t, cfg, srv)
	if _, _, err := executeCLI(t, Deps{In: strings.NewReader(payload), ProcessAlive: func(int) bool { return true }}, "hooks", "claude-code", event); err != nil {
		t.Fatal(err)
	}
	var request setActivityAPIRequest
	if err := json.Unmarshal([]byte(capture.body), &request); err != nil {
		t.Fatal(err)
	}
	return request
}

func TestHookForwardsBashResponseButNotFileBodies(t *testing.T) {
	pre := sendToolHook(t, "pre-tool-use", `{"tool_name":"Bash","tool_use_id":"tu1","tool_input":{"command":"go test ./...","description":"Run the tests"}}`)
	if pre.ToolCall == nil || pre.ToolCall.Kind != "command" || pre.ToolCall.Command != "go test ./..." || pre.ToolCall.Summary != "Run the tests" || pre.ToolCall.OutputExcerpt != "" {
		t.Fatalf("pre = %+v", pre.ToolCall)
	}
	post := sendToolHook(t, "post-tool-use", `{"tool_name":"Bash","tool_use_id":"tu1","tool_input":{"command":"go test ./..."},"tool_response":{"stdout":"ok","stderr":"warn","exit_code":0}}`)
	if post.ToolCall == nil || post.ToolCall.OutputExcerpt != "ok\nwarn" || post.ToolCall.ExitCode == nil || *post.ToolCall.ExitCode != 0 || post.ToolCall.Failed {
		t.Fatalf("post = %+v", post.ToolCall)
	}
	failed := sendToolHook(t, "post-tool-use", `{"tool_name":"Bash","tool_use_id":"tu2","tool_input":{"command":"false"},"tool_response":{"stdout":"","exit_code":1}}`)
	if failed.ToolCall == nil || !failed.ToolCall.Failed || *failed.ToolCall.ExitCode != 1 {
		t.Fatalf("failed = %+v", failed.ToolCall)
	}
	failure := sendToolHook(t, "post-tool-use-failure", `{"tool_name":"Bash","tool_use_id":"tu3","tool_input":{"command":"x"},"error":"Command failed"}`)
	if failure.ToolCall == nil || !failure.ToolCall.Failed || failure.ToolCall.OutputExcerpt != "Command failed" {
		t.Fatalf("failure = %+v", failure.ToolCall)
	}
	// File bodies and prompts of other tools never leave the hook: a file tool
	// carries its name and path only.
	file := sendToolHook(t, "post-tool-use", `{"tool_name":"Write","tool_use_id":"tu4","tool_input":{"file_path":"/a","content":"SECRET BODY"},"tool_response":{"content":"SECRET BODY"}}`)
	if file.ToolCall == nil || file.ToolCall.Kind != "edit" || file.ToolCall.FilePath != "/a" || file.ToolCall.Command != "" || file.ToolCall.OutputExcerpt != "" {
		t.Fatalf("Write must be recorded by path only: %+v", file.ToolCall)
	}
	raw, _ := json.Marshal(file)
	if strings.Contains(string(raw), "SECRET BODY") {
		t.Fatal("file contents leaked into the activity request")
	}
}

func TestHookForwardsSkillAndMCPNamesOnly(t *testing.T) {
	skill := sendToolHook(t, "pre-tool-use", `{"tool_name":"Skill","tool_use_id":"s1","tool_input":{"skill":"brainstorming","args":"private"}}`)
	if skill.ToolCall == nil || skill.ToolCall.Kind != "skill" || skill.ToolCall.Name != "brainstorming" || skill.ToolCall.Command != "" {
		t.Fatalf("skill = %+v", skill.ToolCall)
	}
	mcp := sendToolHook(t, "post-tool-use", `{"tool_name":"mcp__github__create_issue","tool_use_id":"m1","tool_input":{"title":"private"},"tool_response":{"content":"private"}}`)
	if mcp.ToolCall == nil || mcp.ToolCall.Kind != "mcp" || mcp.ToolCall.MCPServer != "github" || mcp.ToolCall.Name != "create_issue" || mcp.ToolCall.OutputExcerpt != "" {
		t.Fatalf("mcp = %+v", mcp.ToolCall)
	}
	raw, _ := json.Marshal(mcp)
	if strings.Contains(string(raw), "private") {
		t.Fatal("MCP inputs and outputs must not be forwarded")
	}
}

func TestHookForwardsMCPResponseSizeNotContent(t *testing.T) {
	text := `{"tool_name":"mcp__figma__get_design","tool_use_id":"m1","tool_input":{"id":"private-in"},` +
		`"tool_response":[{"type":"text","text":"private-out-1"},{"type":"image","source":{"data":"AAAAAAAAAAAAAAAAAAAA"}},{"type":"text","text":"xy"}]}`
	post := sendToolHook(t, "post-tool-use", text)
	if post.ToolCall == nil || post.ToolCall.ResponseBytes == nil || *post.ToolCall.ResponseBytes != int64(len("private-out-1")+len("xy")) {
		t.Fatalf("post = %+v: only the text blocks are measured", post.ToolCall)
	}
	if post.ToolCall.Subagent {
		t.Fatal("a main-agent call is not a subagent call")
	}
	raw, _ := json.Marshal(post)
	if strings.Contains(string(raw), "private") {
		t.Fatalf("the response content must never leave the hook: %s", raw)
	}

	wrapped := sendToolHook(t, "post-tool-use", `{"tool_name":"mcp__db__q","tool_use_id":"m2","agent_id":"sub-1","tool_response":{"content":[{"type":"text","text":"12345"}]}}`)
	if wrapped.ToolCall == nil || wrapped.ToolCall.ResponseBytes == nil || *wrapped.ToolCall.ResponseBytes != 5 || !wrapped.ToolCall.Subagent {
		t.Fatalf("wrapped = %+v", wrapped.ToolCall)
	}
	plain := sendToolHook(t, "post-tool-use", `{"tool_name":"mcp__db__q","tool_use_id":"m3","tool_response":"abcdef"}`)
	if plain.ToolCall == nil || plain.ToolCall.ResponseBytes == nil || *plain.ToolCall.ResponseBytes != 6 {
		t.Fatalf("plain = %+v", plain.ToolCall)
	}
}

func TestHookReportsNoMCPResponseSizeWhenThereIsNoResponse(t *testing.T) {
	pre := sendToolHook(t, "pre-tool-use", `{"tool_name":"mcp__db__q","tool_use_id":"m4","tool_input":{}}`)
	failed := sendToolHook(t, "post-tool-use-failure", `{"tool_name":"mcp__db__q","tool_use_id":"m5","error":"boom"}`)
	noResponse := sendToolHook(t, "post-tool-use", `{"tool_name":"mcp__db__q","tool_use_id":"m6"}`)
	for name, r := range map[string]setActivityAPIRequest{"pre": pre, "failure": failed, "no response": noResponse} {
		if r.ToolCall == nil || r.ToolCall.ResponseBytes != nil {
			t.Fatalf("%s: size must be absent, got %+v", name, r.ToolCall)
		}
	}
}

func TestHookDoesNotMeasureOtherToolResponses(t *testing.T) {
	r := sendToolHook(t, "post-tool-use", `{"tool_name":"Skill","tool_use_id":"s2","tool_input":{"skill":"x"},"tool_response":"private"}`)
	if r.ToolCall == nil || r.ToolCall.ResponseBytes != nil {
		t.Fatalf("only MCP responses are measured: %+v", r.ToolCall)
	}
}

func TestCodexHookReportsNoToolCallBecauseTheRolloutIsItsSource(t *testing.T) {
	t.Setenv("DELEGIENT_SESSION_ID", "qa-1")
	t.Setenv("DELEGIENT_RUNTIME_LAUNCH_ID", "launch-1")
	cfg := setConfigEnv(t)
	srv, capture := activityServer(t, http.StatusOK, `{"ok":true}`)
	writeRunFileFor(t, cfg, srv)
	// A Codex spawn hook is reported (it drives subagent tracking) yet records no
	// tool call: the Codex adapter reads rollouts, so a hook never duplicates them.
	payload := `{"session_id":"native-root","tool_name":"spawn_agent","tool_use_id":"call-1","tool_response":"{\"task_name\":\"/root/worker\"}"}`
	if _, _, err := executeCLI(t, Deps{In: strings.NewReader(payload), ProcessAlive: func(int) bool { return true }}, "hooks", "codex", "post-tool-use"); err != nil {
		t.Fatal(err)
	}
	var request setActivityAPIRequest
	if err := json.Unmarshal([]byte(capture.body), &request); err != nil {
		t.Fatal(err)
	}
	if request.ToolCall != nil || request.ToolCalls != nil {
		t.Fatalf("a harness with no tool-event adapter recorded %+v %+v", request.ToolCall, request.ToolCalls)
	}
}
