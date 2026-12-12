package store

import (
	"context"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// MarkSessionQuitResume records a session whose agent a desktop quit is about
// to stop, so the next boot resumes it.
func (s *Store) MarkSessionQuitResume(ctx context.Context, id domain.SessionID) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.qw.MarkSessionQuitResume(ctx, string(id))
}

// ListSessionQuitResume returns the sessions marked by the last quit.
func (s *Store) ListSessionQuitResume(ctx context.Context) ([]domain.SessionID, error) {
	rows, err := s.qr.ListSessionQuitResume(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]domain.SessionID, 0, len(rows))
	for _, id := range rows {
		ids = append(ids, domain.SessionID(id))
	}
	return ids, nil
}

// ClearSessionQuitResume forgets every mark once the boot has acted on them.
func (s *Store) ClearSessionQuitResume(ctx context.Context) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.qw.ClearSessionQuitResume(ctx)
}
