package session

import (
	"context"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
)

// issueCopies is the checkout of each orchestrator's issue.
// *issuecopy.Copies implements it.
type issueCopies interface {
	Dir(ctx context.Context, rec domain.SessionRecord) (string, bool)
	DefaultRef(ctx context.Context, rec domain.SessionRecord) string
	Held(id domain.SessionID) bool
	Changes(ctx context.Context, id domain.SessionID) <-chan struct{}
}

var errOrchestratorFilesReadOnly = apierr.Conflict("WORKSPACE_FILE_READ_ONLY", "An orchestrator's files are read only", nil)

// sessionWorkspaceRecord is the record the Files view reads. For an
// orchestrator with delivered work it points at its issue copy, compared with
// the default branch; anything else reads its own folder.
func (s *Service) sessionWorkspaceRecord(ctx context.Context, id domain.SessionID) (domain.SessionRecord, error) {
	rec, err := s.sessionOwnWorkspaceRecord(ctx, id)
	if err != nil || rec.Kind != domain.KindOrchestrator || s.issueCopies == nil {
		return rec, err
	}
	if dir, ok := s.issueCopies.Dir(ctx, rec); ok {
		rec.Metadata.WorkspacePath = dir
		rec.Metadata.DiffBaseSHA, rec.Metadata.DiffBaseRef = "", s.issueCopies.DefaultRef(ctx, rec)
	}
	return rec, nil
}

// IssueCopyDir is where a terminal opened on an orchestrator starts, when it
// has delivered work to show.
func (s *Service) IssueCopyDir(ctx context.Context, id domain.SessionID) (string, bool) {
	if s.issueCopies == nil {
		return "", false
	}
	rec, ok, err := s.store.GetSession(ctx, id)
	if err != nil || !ok || rec.Kind != domain.KindOrchestrator {
		return "", false
	}
	return s.issueCopies.Dir(ctx, rec)
}

// IssueCopyChanges signals each update of an orchestrator's copy until ctx
// ends. It is nil, which never signals, for anything else.
func (s *Service) IssueCopyChanges(ctx context.Context, id domain.SessionID) <-chan struct{} {
	if s.issueCopies == nil || !s.isOrchestrator(ctx, id) {
		return nil
	}
	return s.issueCopies.Changes(ctx, id)
}

func (s *Service) issueCopyHeld(id domain.SessionID) bool {
	return s.issueCopies != nil && s.issueCopies.Held(id)
}

func (s *Service) isOrchestrator(ctx context.Context, id domain.SessionID) bool {
	rec, ok, err := s.store.GetSession(ctx, id)
	return err == nil && ok && rec.Kind == domain.KindOrchestrator
}
