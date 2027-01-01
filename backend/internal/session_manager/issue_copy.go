package sessionmanager

import (
	"context"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// issueCopies is the checkout of each orchestrator's issue.
// *issuecopy.Copies implements it.
type issueCopies interface {
	Unsaved(ctx context.Context, rec domain.SessionRecord) (bool, error)
	Remove(ctx context.Context, rec domain.SessionRecord, force bool) error
}

// removeIssueCopy closes the orchestrator's terminals, which run in its copy,
// and removes it. Without force a copy with unsaved changes stays.
func (m *Manager) removeIssueCopy(ctx context.Context, rec domain.SessionRecord, force bool) error {
	if m.issueCopies == nil || rec.Kind != domain.KindOrchestrator {
		return nil
	}
	release, err := m.beginShellTerminalTeardown(ctx, rec.ID)
	if err != nil {
		return err
	}
	if release != nil {
		defer release()
	}
	return m.issueCopies.Remove(ctx, rec, force)
}
