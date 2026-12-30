package session

import (
	"context"
	"errors"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// workspaceCleanChecker is optional so focused fakes keep implementing the
// stable commander surface.
type workspaceCleanChecker interface {
	CheckWorkspaceClean(ctx context.Context, id domain.SessionID) error
}

// DeleteOrchestrator removes an orchestrator in one step, whether it is
// working, stopped or archived: it stops it, releases its worktree and deletes
// it, keeping its artifacts. A worktree with uncommitted changes is never
// forced, and is refused before the orchestrator is touched. After a later
// failure the session remains, archived at worst, and the call can be repeated.
func (s *Service) DeleteOrchestrator(ctx context.Context, id domain.SessionID) error {
	rec, found, err := s.store.GetSession(ctx, id)
	if err != nil {
		return toAPIError(err)
	}
	if !found {
		return apierr.NotFound("SESSION_NOT_FOUND", "Unknown session")
	}
	if rec.Kind != domain.KindOrchestrator {
		return apierr.Invalid("SESSION_NOT_ORCHESTRATOR", "Only an orchestrator can be stopped and deleted in one step", nil)
	}
	if checker, ok := s.manager.(workspaceCleanChecker); ok {
		if err := checker.CheckWorkspaceClean(ctx, id); errors.Is(err, ports.ErrWorkspaceDirty) {
			return apierr.Conflict("ORCHESTRATOR_WORKSPACE_DIRTY",
				"Its folder has uncommitted changes, so the orchestrator was not deleted.", nil)
		} else if err != nil {
			return toAPIError(err)
		}
	}
	if !rec.IsTerminated {
		if _, err := s.Kill(ctx, id); err != nil {
			return err
		}
	}
	// The orchestrator is already stopped: a caller giving up must not leave it
	// half deleted.
	return s.DeleteKeepingArtifacts(context.WithoutCancel(ctx), id, true)
}
