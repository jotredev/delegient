package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/gen"
)

// GetBranchCleanup reports how far the branch cleanup of a merged pull request
// got. A pull request never looked at is neither done nor notified.
func (s *Store) GetBranchCleanup(ctx context.Context, prURL string) (done, notified bool, notice string, err error) {
	row, err := s.qr.GetBranchCleanup(ctx, prURL)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, "", nil
	}
	if err != nil {
		return false, false, "", fmt.Errorf("get branch cleanup %s: %w", prURL, err)
	}
	return row.Done, row.Notified, row.Notice, nil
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

// SaveBranchCleanupNotice keeps the text of the notice about prURL, so a retry
// sends the same one.
func (s *Store) SaveBranchCleanupNotice(ctx context.Context, prURL, notice string, at time.Time) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.qw.SaveBranchCleanupNotice(ctx, gen.SaveBranchCleanupNoticeParams{PRURL: prURL, Notice: notice, UpdatedAt: at.UTC()}); err != nil {
		return fmt.Errorf("save branch cleanup notice %s: %w", prURL, err)
	}
	return nil
}

// GetSessionCreatedBranch is the local branch the session's spawn created, ""
// when none is recorded.
func (s *Store) GetSessionCreatedBranch(ctx context.Context, id domain.SessionID) (string, error) {
	branch, err := s.qr.GetSessionCreatedBranch(ctx, string(id))
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get created branch of %s: %w", id, err)
	}
	return branch, nil
}

// SetSessionCreatedBranch records it.
func (s *Store) SetSessionCreatedBranch(ctx context.Context, id domain.SessionID, branch string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.qw.SetSessionCreatedBranch(ctx, gen.SetSessionCreatedBranchParams{SessionID: string(id), Branch: branch}); err != nil {
		return fmt.Errorf("record created branch of %s: %w", id, err)
	}
	return nil
}

// GetSessionRenamedBranch is the temporary name the session's created branch had
// before Delegient renamed it, "" if it did not.
func (s *Store) GetSessionRenamedBranch(ctx context.Context, id domain.SessionID) (string, error) {
	var from string
	err := s.readDB.QueryRowContext(ctx, `SELECT renamed_from FROM session_created_branch WHERE session_id = ?`, id).Scan(&from)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get renamed branch of %s: %w", id, err)
	}
	return from, nil
}
