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
	for name, value := range plan.ProjectEnv {
		if _, set := env[name]; set {
			env[name] = value
		}
	}
	for name, value := range plan.Ports {
		env[name] = value
	}
}
