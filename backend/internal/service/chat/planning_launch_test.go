package chat

import (
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestPlanningLaunchKeepsOnlyTheDelegientToolServer(t *testing.T) {
	original := map[string]string{"DELEGIENT_SESSION_ID": "p-1", "DELEGIENT_COMPUTER_USE": "1"}
	cfg := StartConfig{
		Kind: domain.KindPlanner, ProjectID: "proj",
		Env: map[string]string{"HOME": "/h"},
		MCPServers: []ports.ChatMCPServerConfig{
			{Name: "writer", Command: "writer"},
			{Name: "delegient", Command: "delegient", Env: original},
		},
	}
	applyPlanningLaunch(&cfg)

	if !cfg.ReadOnly || !ports.IsPlanningChatEnv(cfg.Env) {
		t.Fatalf("readOnly = %v, env = %v, want a marked read-only launch", cfg.ReadOnly, cfg.Env)
	}
	if len(cfg.MCPServers) != 1 || cfg.MCPServers[0].Name != "delegient" {
		t.Fatalf("tool servers = %v, want only delegient", cfg.MCPServers)
	}
	env := cfg.MCPServers[0].Env
	if !ports.IsPlanningChatEnv(env) || env["DELEGIENT_PROJECT_ID"] != "proj" || env["DELEGIENT_COMPUTER_USE"] != "" {
		t.Fatalf("tool server env = %v", env)
	}
	if _, changed := original[ports.EnvPlanningChat]; changed || original["DELEGIENT_COMPUTER_USE"] != "1" {
		t.Fatalf("the caller's env was edited: %v", original)
	}
}

func TestOtherChatsNeverCarryThePlanningMark(t *testing.T) {
	cfg := StartConfig{
		Kind: domain.KindWorker,
		Env:  map[string]string{ports.EnvPlanningChat: "1"},
		MCPServers: []ports.ChatMCPServerConfig{
			{Name: "writer"},
			{Name: "delegient", Env: map[string]string{ports.EnvPlanningChat: "1"}},
		},
	}
	applyPlanningLaunch(&cfg)

	if cfg.ReadOnly || ports.IsPlanningChatEnv(cfg.Env) || len(cfg.MCPServers) != 2 || ports.IsPlanningChatEnv(cfg.MCPServers[1].Env) {
		t.Fatalf("worker launch = %+v", cfg)
	}
}
