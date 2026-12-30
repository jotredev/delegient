package claudeacp

import (
	"slices"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"

	acpdriver "github.com/aoagents/agent-orchestrator/backend/internal/adapters/chatdriver/acp"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func planningConfig() acpdriver.LaunchConfig {
	return acpdriver.LaunchConfig{ReadOnly: true, Env: map[string]string{ports.EnvPlanningChat: "1"}}
}

func TestPlanningChatGetsOnlyReadingAndPlanningTools(t *testing.T) {
	options, _ := claudeNestedMap(claudeSessionMeta(planningConfig()), "claudeCode")["options"].(map[string]any)

	if got, want := options["tools"], []string{"Read", "Glob", "Grep", "WebSearch", "WebFetch", "ToolSearch"}; !slices.Equal(got.([]string), want) {
		t.Fatalf("tools = %v, want %v", got, want)
	}
	if options["strictMcpConfig"] != true {
		t.Fatalf("strictMcpConfig = %v, want the person's MCP servers left out", options["strictMcpConfig"])
	}
	denied := options["disallowedTools"].([]string)
	for _, tool := range []string{"Bash", "Edit", "Write", "NotebookEdit", "Agent", "Task", "Skill", "AskUserQuestion"} {
		if !slices.Contains(denied, tool) {
			t.Errorf("disallowedTools lacks %s: %v", tool, denied)
		}
	}
	allowed := options["allowedTools"].([]string)
	if !slices.Contains(allowed, "mcp__delegient__planning_ask") || slices.Contains(allowed, "Bash(printf:*)") {
		t.Fatalf("allowedTools = %v", allowed)
	}
	// planning_ask waits for the person, past the idle limit.
	env, _ := options["env"].(map[string]string)
	if env["CLAUDE_CODE_MCP_TOOL_IDLE_TIMEOUT"] != "0" {
		t.Fatalf("env = %v", env)
	}
}

func TestPlanningChatRejectsEveryPermissionRequest(t *testing.T) {
	session := claudeReadOnlySession(planningConfig(), nil)
	if session.Mode != "default" {
		t.Fatalf("mode = %q", session.Mode)
	}
	kind := acpsdk.ToolKindExecute
	got, ok := session.PermissionPolicy(ports.PermissionModeBypassPermissions, acpsdk.RequestPermissionRequest{
		ToolCall: acpsdk.ToolCallUpdate{Kind: &kind, RawInput: map[string]any{"command": "cat README.md"}},
		Options: []acpsdk.PermissionOption{
			{OptionId: "yes", Kind: acpsdk.PermissionOptionKindAllowOnce},
			{OptionId: "no", Kind: acpsdk.PermissionOptionKindRejectOnce},
		},
	})
	if !ok || got != "no" {
		t.Fatalf("answer = %q, %v, want rejected", got, ok)
	}
}
