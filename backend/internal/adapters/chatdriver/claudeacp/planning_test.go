package claudeacp

import (
	"slices"
	"testing"

	acpdriver "github.com/aoagents/agent-orchestrator/backend/internal/adapters/chatdriver/acp"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func planningConfig() acpdriver.LaunchConfig {
	return acpdriver.LaunchConfig{ReadOnly: true, Env: map[string]string{ports.EnvPlanningChat: "1"}}
}

func TestPlanningChatGetsReadingToolsAndKeepsThePersonsServers(t *testing.T) {
	options, _ := claudeNestedMap(claudeSessionMeta(planningConfig()), "claudeCode")["options"].(map[string]any)

	if got, want := options["tools"], []string{"Read", "Glob", "Grep", "WebSearch", "WebFetch", "ToolSearch", "Skill"}; !slices.Equal(got.([]string), want) {
		t.Fatalf("tools = %v, want %v", got, want)
	}
	if _, strict := options["strictMcpConfig"]; strict {
		t.Fatalf("strictMcpConfig set: the person's MCP servers must load")
	}
	denied := options["disallowedTools"].([]string)
	for _, tool := range []string{"Bash", "Edit", "Write", "NotebookEdit", "Agent", "Task", "AskUserQuestion"} {
		if !slices.Contains(denied, tool) {
			t.Errorf("disallowedTools lacks %s: %v", tool, denied)
		}
	}
	allowed := options["allowedTools"].([]string)
	if !slices.Contains(allowed, "mcp__delegient__planning_ask") || slices.Contains(allowed, "Bash(printf:*)") {
		t.Fatalf("allowedTools = %v", allowed)
	}
	// The person's own servers keep the usual idle limit.
	env, _ := options["env"].(map[string]string)
	if _, set := env["CLAUDE_CODE_MCP_TOOL_IDLE_TIMEOUT"]; set {
		t.Fatalf("env = %v", env)
	}
}

// The person's own tools keep the ordinary approval flow of a chat; what a
// planning chat cannot do is denied by name before it gets this far.
func TestPlanningChatKeepsTheOrdinaryApprovalFlow(t *testing.T) {
	session := claudeReadOnlySession(planningConfig(), nil)
	if session.Mode != "default" || session.PermissionPolicy != nil {
		t.Fatalf("session = %q, policy set = %v", session.Mode, session.PermissionPolicy != nil)
	}
}
