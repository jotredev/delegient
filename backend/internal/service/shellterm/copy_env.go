package shellterm

import (
	"context"
	"maps"

	"github.com/aoagents/agent-orchestrator/backend/internal/agentlaunch"
	"github.com/aoagents/agent-orchestrator/backend/internal/copyenv"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// CopyEnv plans the environment of a session's copy of a project.
type CopyEnv interface {
	ForCopy(ctx context.Context, id domain.ProjectID, dir string) (copyenv.Plan, error)
}

// SetCopyEnv gives copies their .env values and ports. Call it before serving.
func (s *Service) SetCopyEnv(c CopyEnv) { s.copyEnv = c }

// copyPlan returns the plan for a session's folder. A failure opens the
// terminal as before.
func (s *Service) copyPlan(ctx context.Context, sessionID domain.SessionID, projectID domain.ProjectID, dir string) copyenv.Plan {
	if s.copyEnv == nil || sessionID == "" || projectID == "" {
		return copyenv.Plan{}
	}
	plan, err := s.copyEnv.ForCopy(ctx, projectID, dir)
	if err != nil {
		s.log.Warn("shell terminal: copy environment unavailable", "projectId", projectID, "error", err)
		return copyenv.Plan{}
	}
	if plan.RegistryErr != nil {
		s.log.Warn("shell terminal: ports not moved", "projectId", projectID, "error", plan.RegistryErr)
	}
	return plan
}

// withCopyPorts is the project's environment inside a copy: its ports moved,
// plus the moved port numbers the .env files set. Those are no secret, so they
// travel here even with the files, and survive a runtime that drops them.
func withCopyPorts(projectEnv map[string]string, plan copyenv.Plan) map[string]string {
	if plan.ProjectEnv != nil {
		projectEnv = plan.ProjectEnv
	}
	if len(plan.Ports) > 0 {
		projectEnv = agentlaunch.MergeEnv(plan.Ports, projectEnv)
	}
	return projectEnv
}

// privateRedaction adds the .env values to what errors must not repeat.
func privateRedaction(projectEnv, private map[string]string) map[string]string {
	if len(private) == 0 {
		return projectEnv
	}
	out := maps.Clone(private)
	maps.Copy(out, projectEnv)
	return out
}
