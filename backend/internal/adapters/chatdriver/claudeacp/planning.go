package claudeacp

import (
	acpsdk "github.com/coder/acp-go-sdk"

	acpdriver "github.com/aoagents/agent-orchestrator/backend/internal/adapters/chatdriver/acp"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// A planning chat reads and searches, and writes only through the Delegient
// planning tools. It is stricter than a reviewer: it has no shell at all, and
// no tool server of the person's.
var planningBuiltinTools = []string{"Read", "Glob", "Grep", "WebSearch", "WebFetch", "ToolSearch"}

// planningDisallowedTools are denied by name too: a deny rule holds in every
// permission mode and over any hook or allow rule of the person's.
var planningDisallowedTools = []string{
	"Bash", "Edit", "Write", "NotebookEdit", "Agent", "Task", "Skill",
	// A question asked this way would not be saved with its idea.
	"AskUserQuestion",
}

// applyPlanningOptions fixes a planning chat's SDK options.
func applyPlanningOptions(options map[string]any) {
	allowed := append([]string{}, planningBuiltinTools...)
	for _, name := range ports.PlanningToolNames {
		allowed = append(allowed, "mcp__delegient__"+name)
	}
	options["tools"] = planningBuiltinTools
	options["allowedTools"] = allowed
	options["disallowedTools"] = planningDisallowedTools
	options["strictMcpConfig"] = true
	env, _ := options["env"].(map[string]string)
	if env == nil {
		env = map[string]string{}
	}
	// planning_ask stays open until the person answers.
	env["CLAUDE_CODE_MCP_TOOL_IDLE_TIMEOUT"] = "0"
	options["env"] = env
}

// planningSession pins the mode that sends every call outside the allow list to
// Delegient, which rejects it.
func planningSession() acpdriver.ReadOnlySession {
	return acpdriver.ReadOnlySession{
		Mode: "default",
		PermissionPolicy: func(_ ports.PermissionMode, params acpsdk.RequestPermissionRequest) (acpsdk.PermissionOptionId, bool) {
			for _, kind := range []acpsdk.PermissionOptionKind{acpsdk.PermissionOptionKindRejectOnce, acpsdk.PermissionOptionKindRejectAlways} {
				if id, ok := permissionOption(params.Options, kind); ok {
					return id, true
				}
			}
			return acpdriver.CancelPermission, true
		},
	}
}
