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

// DeleteOrchestratorOptions adjust DeleteOrchestrator.
type DeleteOrchestratorOptions struct {
	// KeepArtifacts keeps its files on the Artifacts page.
	KeepArtifacts bool
	// Stopped, when set, runs once the orchestrator is stopped and before
	// anything is deleted, also when it was already archived.
	Stopped func() error
}

// DeleteOrchestrator removes an orchestrator in one step, whether it is
// working, stopped or archived: it stops it, releases its worktree and deletes
// it. A worktree with uncommitted changes is never forced: it is refused before
// the orchestrator is touched, and again once stopped, since its agent may have
// written meanwhile. After a later failure the session remains, archived at
// worst, and the call can be repeated.
func (s *Service) DeleteOrchestrator(ctx context.Context, id domain.SessionID, opts DeleteOrchestratorOptions) error {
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
	if err := s.refuseDirtyOrchestrator(ctx, id); err != nil {
		return err
	}
	if !rec.IsTerminated {
		if _, err := s.Kill(ctx, id); err != nil {
			return err
		}
	}
	// The orchestrator is already stopped: a caller giving up must not leave it
	// half deleted.
	ctx = context.WithoutCancel(ctx)
	if opts.Stopped != nil {
		if err := opts.Stopped(); err != nil {
			return err
		}
	}
	if err := s.refuseDirtyOrchestrator(ctx, id); err != nil {
		return err
	}
	if opts.KeepArtifacts {
		return s.DeleteKeepingArtifacts(ctx, id, true)
	}
	return s.Delete(ctx, id, true)
}

func (s *Service) refuseDirtyOrchestrator(ctx context.Context, id domain.SessionID) error {
	checker, ok := s.manager.(workspaceCleanChecker)
	if !ok {
		return nil
	}
	err := checker.CheckWorkspaceClean(ctx, id)
	if errors.Is(err, ports.ErrWorkspaceDirty) {
		return apierr.Conflict("ORCHESTRATOR_WORKSPACE_DIRTY",
			"Its folder has uncommitted changes, so the orchestrator was not deleted.", nil)
	}
	if err != nil {
		return toAPIError(err)
	}
	return nil
}
