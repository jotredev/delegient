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

// The person's own tools are asked about as in their other chats; what a
// planning chat cannot do is denied by name in every mode.
func TestPlanningChatKeepsTheOrdinaryApprovalFlow(t *testing.T) {
	for permission, mode := range map[ports.PermissionMode]string{
		ports.PermissionModeDefault: "", ports.PermissionModeAcceptEdits: "acceptEdits",
		ports.PermissionModeAuto: "auto", ports.PermissionModeBypassPermissions: "bypassPermissions",
	} {
		cfg := planningConfig()
		cfg.Permissions = permission
		session := claudeReadOnlySession(cfg, nil)
		if session.Mode != mode || session.PermissionPolicy != nil {
			t.Errorf("%s: mode = %q, policy set = %v", permission, session.Mode, session.PermissionPolicy != nil)
		}
	}
}
