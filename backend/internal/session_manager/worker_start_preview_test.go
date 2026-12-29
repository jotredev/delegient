package sessionmanager

import (
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestPreviewWorkerStartUsesTheProjectWorkerDefaults(t *testing.T) {
	project := domain.ProjectConfig{Worker: domain.RoleOverride{Harness: domain.HarnessCodex, AgentConfig: domain.AgentConfig{Model: "gpt-5", Effort: "high"}}}
	got := PreviewWorkerStart(ports.SpawnConfig{Kind: domain.KindWorker, Prompt: "Build the queue", BaseBranch: "feat/14"}, project, false)
	if got.Agent != domain.HarnessCodex || got.Model != "gpt-5" || got.Effort != "high" {
		t.Fatalf("preview = %+v", got)
	}
	if !strings.HasPrefix(got.Prompt, "Build the queue") || !strings.Contains(got.Prompt, "your branch starts from `feat/14`") {
		t.Fatalf("prompt = %q; want the task prompt the worker receives", got.Prompt)
	}
}

func TestPreviewWorkerStartKeepsWhatTheRequestNames(t *testing.T) {
	project := domain.ProjectConfig{Worker: domain.RoleOverride{Harness: domain.HarnessCodex, AgentConfig: domain.AgentConfig{Model: "gpt-5", Effort: "high"}}}
	got := PreviewWorkerStart(ports.SpawnConfig{Kind: domain.KindWorker, Harness: domain.HarnessClaudeCode, IssueID: "12", AgentConfig: ports.AgentConfig{Model: "opus", Effort: "low"}, EffortOverride: true}, project, false)
	if got.Agent != domain.HarnessClaudeCode || got.Model != "opus" || got.Effort != "low" {
		t.Fatalf("preview = %+v", got)
	}
	if !strings.HasPrefix(got.Prompt, "Work on issue 12.") {
		t.Fatalf("prompt = %q", got.Prompt)
	}
}
