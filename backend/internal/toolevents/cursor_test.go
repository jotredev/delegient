package toolevents

import (
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Invented payloads shaped after Cursor's documented hook fields.
const (
	cursorShellPost = `{"hook_event_name":"postToolUse","conversation_id":"c1","generation_id":"g1","workspace_roots":["/repo"],"cwd":"/repo","tool_name":"Shell","tool_use_id":"tu-shell","tool_input":{"command":"go test ./...","description":"Run tests"},"tool_output":"{\"output\":\"ok app 0.4s\",\"exitCode\":0}","duration":1200}`
	cursorShellFail = `{"hook_event_name":"postToolUseFailure","cwd":"/repo","tool_name":"Shell","tool_use_id":"tu-fail","tool_input":{"command":"make lint"},"error_message":"command timed out","failure_type":"timeout","is_interrupt":false,"duration":30000}`
	cursorMCPPost   = `{"hook_event_name":"postToolUse","tool_name":"MCP:create_issue","tool_use_id":"tu-mcp","tool_input":"{\"title\":\"INVENTED TITLE\"}","tool_output":"INVENTED RESULT 123"}`
	cursorReadPost  = `{"hook_event_name":"postToolUse","cwd":"/repo","tool_name":"Read","tool_use_id":"tu-read","tool_input":{"path":"/repo/src/a.go","limit":20},"tool_output":"INVENTED FILE CONTENT"}`
	cursorWritePost = `{"hook_event_name":"postToolUse","cwd":"/repo","tool_name":"StrReplace","tool_use_id":"tu-edit","tool_input":{"path":"/repo/src/a.go","old_string":"INVENTED OLD","new_string":"INVENTED NEW"},"tool_output":"done"}`
)

func TestCursorMapsPostToolUseWithoutKeepingContent(t *testing.T) {
	a := Cursor{}
	if a.Verified() {
		t.Fatal("no real Cursor hook payload was captured")
	}
	sh := a.Extract(hook(eventPostToolUse, cursorShellPost))
	if len(sh) != 1 || sh[0].Kind != domain.ToolCallCommand || sh[0].ID != "tu-shell" || sh[0].Command != "go test ./..." ||
		sh[0].Summary != "Run tests" || sh[0].OutputExcerpt != "ok app 0.4s" || sh[0].ExitCode == nil || *sh[0].ExitCode != 0 ||
		sh[0].Status != domain.ToolStatusOK || sh[0].TimeOrigin != domain.ToolTimeReceived {
		t.Fatalf("shell = %+v", sh)
	}
	fail := a.Extract(hook(eventPostToolUseFailure, cursorShellFail))
	if len(fail) != 1 || fail[0].Status != domain.ToolStatusFailed || fail[0].OutputExcerpt != "command timed out" {
		t.Fatalf("failed shell = %+v", fail)
	}
	mcp := a.Extract(hook(eventPostToolUse, cursorMCPPost))
	if len(mcp) != 1 || mcp[0].Kind != domain.ToolCallMCP || mcp[0].MCPTool != "create_issue" || mcp[0].MCPServer != "" ||
		mcp[0].ResponseBytes == nil || *mcp[0].ResponseBytes != int64(len("INVENTED RESULT 123")) || mcp[0].Command != "" {
		t.Fatalf("mcp = %+v", mcp)
	}
	rd := a.Extract(hook(eventPostToolUse, cursorReadPost))
	ed := a.Extract(hook(eventPostToolUse, cursorWritePost))
	if len(rd) != 1 || rd[0].Kind != domain.ToolCallRead || rd[0].FilePath() != "src/a.go" ||
		len(ed) != 1 || ed[0].Kind != domain.ToolCallEdit || ed[0].FilePath() != "src/a.go" {
		t.Fatalf("file tools = %+v %+v", rd, ed)
	}
	for _, e := range append(append(mcp, rd...), ed...) {
		if e.Command != "" || e.OutputExcerpt != "" {
			t.Errorf("%s carries a command or output: %+v", e.ID, e)
		}
	}
}

func TestCursorIgnoresHooksItCannotMergeOrNameTheCallOf(t *testing.T) {
	a := Cursor{}
	for _, event := range []string{"before-shell-execution", "after-shell-execution", "before-mcp-execution", "after-mcp-execution", "session-start", "stop"} {
		if got := a.Extract(hook(event, cursorShellPost)); got != nil {
			t.Errorf("%s recorded %+v", event, got)
		}
	}
	if got := a.Extract(hook(eventPostToolUse, strings.Replace(cursorShellPost, `"tool_use_id":"tu-shell",`, "", 1))); got != nil {
		t.Errorf("a call with no id recorded %+v", got)
	}
	if got := a.Extract(hook(eventPostToolUse, `{"tool_name":"TodoWrite","tool_use_id":"x","tool_input":{}}`)); got != nil {
		t.Errorf("an unclassified tool recorded %+v", got)
	}
	if got := a.Extract(hook(eventPostToolUse, "not json")); got != nil {
		t.Errorf("garbage recorded %+v", got)
	}
}
