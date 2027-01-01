package sessionmanager

import (
	"context"

	"github.com/aoagents/agent-orchestrator/backend/internal/copyenv"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// CopyEnv plans the environment of a session's copy of a project.
type CopyEnv interface {
	ForCopy(ctx context.Context, id domain.ProjectID, dir string) (copyenv.Plan, error)
}

// applyCopyPorts gives a worker the ports of its copy: the moved port numbers
// and the project's own variables with their ports moved, never another value
// from a .env file. It is worked out again on every launch and is safe to apply
// twice.
func (m *Manager) applyCopyPorts(ctx context.Context, env map[string]string, project domain.ProjectID, kind domain.SessionKind, dir string) {
	if m.copyEnv == nil || env == nil || kind != domain.KindWorker || dir == "" {
		return
	}
	plan, err := m.copyEnv.ForCopy(ctx, project, dir)
	if err == nil {
		err = plan.RegistryErr
	}
	if err != nil {
		m.logger.Warn("session ports not moved", "projectID", project, "error", err)
	}
	// Only a value whose port moved, and only where the launch still carries the
	// project's own: PATH, account overrides and the rest keep what the launch
	// resolved them to.
	for name, value := range plan.ProjectEnv {
		original := plan.ConfiguredEnv[name]
		if current, set := env[name]; set && value != original && current == original {
			env[name] = value
		}
	}
	// A port only a .env file names has no project value to compare: it is added
	// where the launch resolved nothing under that name.
	for name, value := range plan.Ports {
		if _, resolved := env[name]; !resolved {
			env[name] = value
		}
	}
}
