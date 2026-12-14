package store

import (
	"context"
	"fmt"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/gen"
)

// StartServerRun records a server the daemon started for a session and returns
// its row id.
func (s *Store) StartServerRun(ctx context.Context, run domain.ServerRun) (int64, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	id, err := s.qw.InsertSessionServerRun(ctx, gen.InsertSessionServerRunParams{
		SessionID: string(run.SessionID), Port: int64(run.Port), URL: run.URL, Command: run.Command, StartedAt: run.StartedAt.UTC(),
	})
	if err != nil {
		return 0, fmt.Errorf("record server run for %s: %w", run.SessionID, err)
	}
	return id, nil
}

// StopServerRun marks a run stopped. A run already stopped is left as it is.
func (s *Store) StopServerRun(ctx context.Context, id int64, at time.Time, reason string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.qw.StopSessionServerRun(ctx, gen.StopSessionServerRunParams{StoppedAt: wfNullTime(&at), ExitReason: reason, ID: id}); err != nil {
		return fmt.Errorf("stop server run %d: %w", id, err)
	}
	return nil
}

// ListServerRuns returns a session's server runs, newest first.
func (s *Store) ListServerRuns(ctx context.Context, sessionID domain.SessionID, limit int) ([]domain.ServerRun, error) {
	rows, err := s.qr.ListSessionServerRuns(ctx, gen.ListSessionServerRunsParams{SessionID: string(sessionID), Limit: int64(limit)})
	if err != nil {
		return nil, fmt.Errorf("list server runs for %s: %w", sessionID, err)
	}
	out := make([]domain.ServerRun, 0, len(rows))
	for _, r := range rows {
		out = append(out, domain.ServerRun{
			ID: r.ID, SessionID: domain.SessionID(r.SessionID), Port: int(r.Port), URL: r.URL, Command: r.Command,
			StartedAt: r.StartedAt.UTC(), StoppedAt: timePtr(r.StoppedAt), ExitReason: r.ExitReason,
		})
	}
	return out, nil
}

// CloseOpenServerRuns stops every run still marked running. The daemon calls it
// at start: nothing it recorded can still be running under a new process.
func (s *Store) CloseOpenServerRuns(ctx context.Context, at time.Time, reason string) (int64, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	n, err := s.qw.CloseOpenSessionServerRuns(ctx, gen.CloseOpenSessionServerRunsParams{StoppedAt: wfNullTime(&at), ExitReason: reason})
	if err != nil {
		return 0, fmt.Errorf("close open server runs: %w", err)
	}
	return n, nil
}
