package chat

import (
	"context"
	"maps"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// Environment the Delegient tool server reads; computer use is never given to a
// planning chat.
const (
	planningToolProjectEnv = "DELEGIENT_PROJECT_ID"
	planningComputerUseEnv = "DELEGIENT_COMPUTER_USE"
	delegientToolServer    = "delegient"
)

// applyPlanningLaunch fixes what a planning chat launches with: read-only, and
// no tool server but Delegient's, which it marks so it offers the planning
// tools. Every other chat loses the mark, so a project env cannot set it.
func applyPlanningLaunch(cfg *StartConfig) {
	planner := cfg.Kind == domain.KindPlanner
	cfg.Env = markPlanningEnv(cfg.Env, planner)
	if planner {
		cfg.ReadOnly = true
	}
	var servers []ports.ChatMCPServerConfig
	for _, server := range cfg.MCPServers {
		if planner && server.Name != delegientToolServer {
			continue
		}
		if server.Name == delegientToolServer {
			server.Env = markPlanningEnv(server.Env, planner)
			if planner {
				delete(server.Env, planningComputerUseEnv)
				server.Env[planningToolProjectEnv] = string(cfg.ProjectID)
			}
		}
		servers = append(servers, server)
	}
	cfg.MCPServers = servers
	if prepare := cfg.PrepareControllerEnv; prepare != nil && planner {
		cfg.PrepareControllerEnv = func(ctx context.Context, owner domain.SessionControllerOwner) (map[string]string, error) {
			env, err := prepare(ctx, owner)
			if err != nil {
				return nil, err
			}
			return markPlanningEnv(env, true), nil
		}
	}
}

// markPlanningEnv returns env with the planning mark set or removed, leaving the
// caller's map untouched.
func markPlanningEnv(env map[string]string, planner bool) map[string]string {
	if !planner {
		if _, marked := env[ports.EnvPlanningChat]; !marked {
			return env
		}
	}
	out := maps.Clone(env)
	if out == nil {
		out = map[string]string{}
	}
	if planner {
		out[ports.EnvPlanningChat] = "1"
	} else {
		delete(out, ports.EnvPlanningChat)
	}
	return out
}
