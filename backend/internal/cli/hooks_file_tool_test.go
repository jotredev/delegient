package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestHookForwardsFilePathButNeverFileContent(t *testing.T) {
	edit := sendToolHook(t, "pre-tool-use", `{"tool_name":"Edit","tool_use_id":"e1","cwd":"/ws/repo","tool_input":{"file_path":"/ws/repo/src/a.go","old_string":"TOPSECRET","new_string":"x"}}`)
	if edit.ToolCall == nil || edit.ToolCall.Kind != "edit" || edit.ToolCall.Name != "Edit" || edit.ToolCall.FilePath != "src/a.go" {
		t.Fatalf("edit = %+v", edit.ToolCall)
	}
	if edit.ToolCall.Command != "" || edit.ToolCall.OutputExcerpt != "" || edit.ToolCall.Summary != "" {
		t.Fatalf("a file tool must carry the path only: %+v", edit.ToolCall)
	}

	read := sendToolHook(t, "post-tool-use", `{"tool_name":"Read","tool_use_id":"r1","cwd":"/ws/repo","tool_input":{"file_path":"/elsewhere/x.txt"},"tool_response":{"file":{"content":"TOPSECRET"}}}`)
	if read.ToolCall == nil || read.ToolCall.Name != "Read" || read.ToolCall.FilePath != "/elsewhere/x.txt" || read.ToolCall.Failed {
		t.Fatalf("read = %+v", read.ToolCall)
	}

	failed := sendToolHook(t, "post-tool-use-failure", `{"tool_name":"Write","tool_use_id":"w1","tool_input":{"file_path":"/ws/repo/b.go","content":"TOPSECRET"},"error":"denied"}`)
	if failed.ToolCall == nil || !failed.ToolCall.Failed || failed.ToolCall.FilePath != "/ws/repo/b.go" || failed.ToolCall.OutputExcerpt != "" {
		t.Fatalf("failed = %+v", failed.ToolCall)
	}

	raw := sendToolHook(t, "pre-tool-use", `{"tool_name":"MultiEdit","tool_use_id":"m1","tool_input":{"file_path":"/ws/c.go","edits":[{"old_string":"TOPSECRET"}]}}`)
	if blob := strings.ToLower(strings.Join([]string{raw.ToolCall.Command, raw.ToolCall.OutputExcerpt, raw.ToolCall.Summary, raw.ToolCall.FilePath}, "|")); strings.Contains(blob, "topsecret") {
		t.Fatalf("file content leaked: %s", blob)
	}

	if none := sendToolHook(t, "pre-tool-use", `{"tool_name":"TodoWrite","tool_use_id":"g1","tool_input":{"todos":[]}}`); none.ToolCall != nil {
		t.Fatalf("an unrelated tool must not be recorded: %+v", none.ToolCall)
	}
	// A search is recorded by name, never by its pattern.
	search := sendToolHook(t, "pre-tool-use", `{"tool_name":"Grep","tool_use_id":"g2","tool_input":{"pattern":"TOPSECRET"}}`)
	if search.ToolCall == nil || search.ToolCall.Kind != "search" || search.ToolCall.Name != "Grep" {
		t.Fatalf("search = %+v", search.ToolCall)
	}
	if rawSearch, _ := json.Marshal(search); strings.Contains(string(rawSearch), "TOPSECRET") {
		t.Fatalf("a search pattern leaked: %s", rawSearch)
	}
}
