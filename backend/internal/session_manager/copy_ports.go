package sessionmanager

import (
	"context"
	"maps"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/copyenv"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// CopyEnv plans the environment of a session's copy of a project.
type CopyEnv interface {
	ForCopy(ctx context.Context, id domain.ProjectID, dir string) (copyenv.Plan, error)
}

// copyPlanTimeout bounds working out a copy's ports for a script, which then
// runs with them unmoved. It comes on top of the script's own time.
var copyPlanTimeout = 5 * time.Second

// scriptEnv is the project environment of a Setup or Cleanup step in dir, the
// copy's root: what the worker agent of that copy receives.
func (m *Manager) scriptEnv(ctx context.Context, project domain.ProjectRecord, kind domain.SessionKind, dir string) map[string]string {
	env := map[string]string{}
	maps.Copy(env, project.Config.Env)
	ctx, cancel := context.WithTimeout(ctx, copyPlanTimeout)
	defer cancel()
	m.applyCopyPorts(ctx, env, domain.ProjectID(project.ID), kind, dir)
	return env
}

// launchRuntime starts, or restarts, an agent's terminal. It and
// withCopyPortsChat are the only places a worker's copy ports are applied, so
// no way of preparing an environment can leave them out. copyDir is the copy's
// root, which need not be the folder the agent starts in.
func (m *Manager) launchRuntime(ctx context.Context, rec domain.SessionRecord, copyDir string, restart *ports.RuntimeHandle, cfg ports.RuntimeConfig) (ports.RuntimeHandle, error) {
	m.applyCopyPorts(ctx, cfg.Env, rec.ProjectID, rec.Kind, copyDir)
	if restart == nil {
		return m.runtime.Create(ctx, cfg)
	}
	return m.restartRuntime(ctx, *restart, cfg)
}

// withCopyPortsChat gives a chat launch the ports of its copy, now and on every
// environment prepared for it again.
func (m *Manager) withCopyPortsChat(ctx context.Context, copyDir string, start ChatStart) ChatStart {
	project, kind := start.ProjectID, start.Kind
	m.applyCopyPorts(ctx, start.Env, project, kind, copyDir)
	if prepare := start.PrepareControllerEnv; prepare != nil {
		start.PrepareControllerEnv = func(launchCtx context.Context, expected domain.SessionControllerOwner) (map[string]string, error) {
			env, err := prepare(launchCtx, expected)
			if err != nil {
				return nil, err
			}
			m.applyCopyPorts(launchCtx, env, project, kind, copyDir)
			return env, nil
		}
	}
	return start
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
