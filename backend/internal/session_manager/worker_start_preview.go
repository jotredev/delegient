package sessionmanager

import (
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// WorkerStartPreview is what a queued worker spawn would start with if it
// started now: the task prompt it receives and its agent, model and effort.
type WorkerStartPreview struct {
	Prompt string
	Agent  domain.AgentHarness
	Model  string
	Effort string
}

// PreviewWorkerStart builds a queued spawn's start with the same rules Spawn
// uses for the task prompt and the agent settings. It skips what only the
// start can do: fetching the issue context and checking the model catalog, so
// the started worker may still differ.
func PreviewWorkerStart(cfg ports.SpawnConfig, project domain.ProjectConfig, issuePart bool) WorkerStartPreview {
	cfg.Kind = domain.KindWorker
	harness := effectiveHarness(cfg.Harness, cfg.Kind, project)
	resolved := applySpawnAgentConfig(effectiveAgentConfig(harness, cfg.Kind, project), cfg.AgentConfig)
	if cfg.EffortOverride {
		resolved.Effort = cfg.AgentConfig.Effort
	}
	return WorkerStartPreview{Prompt: buildPrompt(cfg, issuePart), Agent: harness, Model: resolved.Model, Effort: resolved.Effort}
}
