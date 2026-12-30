package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/gen"
)

// GetBranchCleanup reports how far the branch cleanup of a merged pull request
// got. A pull request never looked at is neither done nor notified.
func (s *Store) GetBranchCleanup(ctx context.Context, prURL string) (done, notified bool, err error) {
	row, err := s.qr.GetBranchCleanup(ctx, prURL)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("get branch cleanup %s: %w", prURL, err)
	}
	return row.Done, row.Notified, nil
}

// SaveBranchCleanup records that progress.
func (s *Store) SaveBranchCleanup(ctx context.Context, prURL string, done, notified bool, at time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.qw.SaveBranchCleanup(ctx, gen.SaveBranchCleanupParams{PRURL: prURL, Done: done, Notified: notified, UpdatedAt: at.UTC()}); err != nil {
		return fmt.Errorf("save branch cleanup %s: %w", prURL, err)
	}
	return nil
}
