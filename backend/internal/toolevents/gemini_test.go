package toolevents

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Invented payloads shaped after Gemini CLI's documented AfterTool fields.
const (
	geminiShell = `{"session_id":"s1","transcript_path":"/x","cwd":"/repo","hook_event_name":"AfterTool","timestamp":"2026-10-01T10:00:05.250Z","tool_name":"run_shell_command","tool_input":{"command":"go test ./...","description":"Run tests"},"tool_response":{"llmContent":"Command: go test ./...\nOutput: FAIL\nExit Code: 1\nSignal: (none)","returnDisplay":"FAIL"}}`
	geminiRead  = `{"session_id":"s1","cwd":"/repo","timestamp":"2026-10-01T10:00:06Z","tool_name":"read_file","tool_input":{"file_path":"/repo/main.go"},"tool_response":{"llmContent":"INVENTED FILE CONTENT","returnDisplay":""}}`
	geminiWrite = `{"session_id":"s1","cwd":"/repo","timestamp":"2026-10-01T10:00:07Z","tool_name":"write_file","tool_input":{"file_path":"/repo/a.txt","content":"INVENTED BODY"},"tool_response":{"llmContent":"ok","returnDisplay":"INVENTED DIFF"}}`
	geminiMCP   = `{"session_id":"s1","cwd":"/repo","timestamp":"2026-10-01T10:00:08Z","tool_name":"mcp_github_create_issue","tool_input":{"title":"INVENTED TITLE"},"tool_response":{"llmContent":"INVENTED RESULT 123"},"mcp_context":{"server_name":"github","tool_name":"create_issue"}}`
	geminiError = `{"session_id":"s1","cwd":"/repo","timestamp":"2026-10-01T10:00:09Z","tool_name":"read_file","tool_input":{"file_path":"/repo/missing.go"},"tool_response":{"error":"file not found"}}`
)

func TestGeminiAfterToolFacts(t *testing.T) {
	a := Gemini{}
	if a.Verified() {
		t.Fatal("no real Gemini hook payload was captured")
	}
	sh := a.Extract(hook(GeminiAfterToolEvent, geminiShell))
	if len(sh) != 1 || sh[0].Kind != domain.ToolCallCommand || sh[0].Command != "go test ./..." || sh[0].Summary != "Run tests" ||
		sh[0].OutputExcerpt != "FAIL" || sh[0].ExitCode == nil || *sh[0].ExitCode != 1 || sh[0].Status != domain.ToolStatusFailed ||
		sh[0].TimeOrigin != domain.ToolTimeHarness || sh[0].StartedAt == nil || !sh[0].StartedAt.Equal(*sh[0].EndedAt) ||
		!strings.HasPrefix(sh[0].ID, "gemini-") {
		t.Fatalf("shell = %+v", sh)
	}
	// The same hook delivered twice has the same id; another call has another.
	again := a.Extract(hook(GeminiAfterToolEvent, geminiShell))
	other := a.Extract(hook(GeminiAfterToolEvent, geminiRead))
	if again[0].ID != sh[0].ID || other[0].ID == sh[0].ID {
		t.Fatalf("ids = %s %s %s", sh[0].ID, again[0].ID, other[0].ID)
	}
	if other[0].Kind != domain.ToolCallRead || other[0].FilePath() != "main.go" {
		t.Fatalf("read = %+v", other)
	}
	mcp := a.Extract(hook(GeminiAfterToolEvent, geminiMCP))
	if len(mcp) != 1 || mcp[0].Kind != domain.ToolCallMCP || mcp[0].MCPServer != "github" || mcp[0].MCPTool != "create_issue" ||
		mcp[0].ResponseBytes == nil || *mcp[0].ResponseBytes != int64(len("INVENTED RESULT 123")) {
		t.Fatalf("mcp = %+v", mcp)
	}
	bad := a.Extract(hook(GeminiAfterToolEvent, geminiError))
	if len(bad) != 1 || bad[0].Status != domain.ToolStatusFailed {
		t.Fatalf("errored read = %+v", bad)
	}
}

func TestGeminiNeverCarriesInputsOrOutputsOfNonCommands(t *testing.T) {
	a := Gemini{}
	for _, payload := range []string{geminiRead, geminiWrite, geminiMCP, geminiError} {
		for _, e := range a.Extract(hook(GeminiAfterToolEvent, payload)) {
			b, _ := json.Marshal(e)
			for _, secret := range []string{"INVENTED"} {
				if strings.Contains(string(b), secret) {
					t.Errorf("event leaks %q: %s", secret, b)
				}
			}
			if e.Command != "" || e.OutputExcerpt != "" {
				t.Errorf("non-command carries command or output: %+v", e)
			}
		}
	}
	for _, event := range []string{"session-start", "user-prompt-submit", "stop", "notification"} {
		if got := a.Extract(hook(event, geminiShell)); got != nil {
			t.Errorf("%s recorded %+v", event, got)
		}
	}
	if got := a.Extract(hook(GeminiAfterToolEvent, `{"tool_name":"save_memory","tool_input":{}}`)); got != nil {
		t.Errorf("unclassified tool recorded %+v", got)
	}
}
