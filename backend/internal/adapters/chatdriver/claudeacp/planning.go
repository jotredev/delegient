package claudeacp

import (
	acpdriver "github.com/aoagents/agent-orchestrator/backend/internal/adapters/chatdriver/acp"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// A planning chat reads and searches, and writes only through the Delegient
// planning tools: of the agent's own tools it has no shell and nothing that
// edits. What the person has connected (MCP servers, plugins, hooks, skills,
// instructions) loads as in any chat.
var planningBuiltinTools = []string{"Read", "Glob", "Grep", "WebSearch", "WebFetch", "ToolSearch", "Skill"}

// planningDisallowedTools are denied by name too: a deny rule holds in every
// permission mode and over any hook or allow rule of the person's.
var planningDisallowedTools = []string{
	"Bash", "Edit", "Write", "NotebookEdit", "Agent", "Task",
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
}

// planningSession pins the mode that asks before any tool outside the allow
// list. Those requests reach the person like in any chat: they are for their own
// tools, since what a planning chat must not do is denied by name.
func planningSession() acpdriver.ReadOnlySession {
	return acpdriver.ReadOnlySession{Mode: "default"}
}
