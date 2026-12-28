package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/gen"
)

// Denied reviewer tool calls are recorded off the reviewer's answer path and
// stay pending until a write that can take a pass out of launching or running
// drains them first, so a pass cannot end without the denials that came before
// its end. Other writes leave them alone.

const (
	// maxQueuedReviewDenials bounds the memory a reviewer can fill between two
	// drains, and maxReviewDenialFile what is read from one denial file.
	maxQueuedReviewDenials = 4096
	maxReviewDenialFile    = 1 << 10
)

type pendingReviewDenial struct {
	reviewID string
	domain.ReviewDenial
	// file is the terminal hook's record, removed once stored. A Chat denial has
	// none and is held in memory.
	file string
}

type reviewDenials struct {
	mu     sync.Mutex
	queued []pendingReviewDenial
	// dir holds the files terminal reviewer hooks publish; empty for a store
	// that was not opened on a data directory.
	dir string
}

// QueueReviewDenial notes a tool call the reviewer Chat of reviewID, launched as
// launchID, was just denied. It never waits for the database.
func (s *Store) QueueReviewDenial(reviewID, launchID, label string) {
	s.denials.mu.Lock()
	defer s.denials.mu.Unlock()
	if len(s.denials.queued) >= maxQueuedReviewDenials {
		return
	}
	s.denials.queued = append(s.denials.queued, pendingReviewDenial{
		reviewID:     reviewID,
		ReviewDenial: domain.ReviewDenial{At: time.Now(), LaunchID: launchID, Label: domain.NormalizeReviewDeniedLabel(label)},
	})
}

// SetReviewDenialDir names the directory of the terminal reviewers' denial files.
func (s *Store) SetReviewDenialDir(dir string) { s.denials.dir = dir }

// drainReviewDenials writes every pending denial. The caller holds writeMu. It
// is best-effort: a denial that cannot be written is logged and dropped, except
// that once ctx is done the rest stay pending.
func (s *Store) drainReviewDenials(ctx context.Context) {
	s.denials.mu.Lock()
	pending := s.denials.queued
	s.denials.queued = nil
	s.denials.mu.Unlock()
	pending = append(pending, readReviewDenialFiles(ctx, s.denials.dir)...)
	// Labels are kept in the order the calls were denied.
	slices.SortStableFunc(pending, func(a, b pendingReviewDenial) int { return a.At.Compare(b.At) })
	for i, d := range pending {
		err := ctx.Err()
		if err == nil {
			err = s.addReviewDenial(ctx, d)
		}
		if err != nil && ctx.Err() != nil {
			s.requeueReviewDenials(pending[i:])
			return
		}
		if err != nil {
			slog.Warn("record denied reviewer command", "review", d.reviewID, "label", d.Label, "error", err)
		}
		if d.file != "" {
			_ = os.Remove(d.file)
		}
	}
}

// requeueReviewDenials puts the queued ones of rest back ahead of newer ones.
// Those read from a file are still on disk.
func (s *Store) requeueReviewDenials(rest []pendingReviewDenial) {
	var queued []pendingReviewDenial
	for _, d := range rest {
		if d.file == "" {
			queued = append(queued, d)
		}
	}
	s.denials.mu.Lock()
	defer s.denials.mu.Unlock()
	queued = append(queued, s.denials.queued...)
	s.denials.queued = queued[:min(len(queued), maxQueuedReviewDenials)]
}

// addReviewDenial counts d on the passes its reviewer was working on when it
// happened. One that matches none came late and is dropped. A terminal reviewer
// can only be denied on a pass whose task it has received, one running since
// before the denial, and works through its batches oldest first, so only the
// oldest of those counts; a run without a batch is its own. A Chat one counts the batch of its
// executing turn. That turn may also deliver later batches that have no turn of
// their own, so once its batch is done the oldest of those counts, unless it was
// launched after the turn was requested and so cannot be in it.
// A terminal denial from work left over on a superseded pass, made after the next
// task reached the same terminal, still counts on that next batch.
func (s *Store) addReviewDenial(ctx context.Context, d pendingReviewDenial) error {
	chat := d.file == ""
	var turns []gen.ListReviewChatTurnsForDenialsRow
	var turn gen.ListReviewChatTurnsForDenialsRow
	batch := ""
	if chat {
		var err error
		if turns, err = s.qw.ListReviewChatTurnsForDenials(ctx, sql.NullString{String: d.reviewID, Valid: true}); err != nil {
			return err
		}
		turn = executingReviewTurn(turns, d.At)
		if batch = turn.ClientMessageID.String; batch == "" {
			return nil
		}
	}
	runs, err := s.qw.ListReviewRunsAcceptingDenials(ctx, d.reviewID)
	if err != nil {
		return err
	}
	launched := func(run gen.ListReviewRunsAcceptingDenialsRow) time.Time {
		if run.LaunchingAt.Valid {
			return run.LaunchingAt.Time
		}
		return run.CreatedAt
	}
	// Oldest first, as the query returns them.
	accepting := slices.DeleteFunc(runs, func(run gen.ListReviewRunsAcceptingDenialsRow) bool {
		since := launched(run)
		if !chat {
			if run.Status != domain.ReviewRunRunning || !run.StartedAt.Valid {
				return true
			}
			since = run.StartedAt.Time
		}
		return (d.LaunchID != "" && run.LaunchID != d.LaunchID) || d.At.Before(since)
	})
	if chat {
		if own := reviewBatchIDs(accepting, func(run gen.ListReviewRunsAcceptingDenialsRow) bool {
			return "review-batch:"+run.BatchID == batch
		}); len(own) > 0 {
			return s.recordReviewDenial(ctx, own, d.Label)
		}
		accepting = slices.DeleteFunc(accepting, func(run gen.ListReviewRunsAcceptingDenialsRow) bool {
			return launched(run).After(turn.RequestedAt) || slices.ContainsFunc(turns, func(turn gen.ListReviewChatTurnsForDenialsRow) bool {
				return turn.ClientMessageID.String == "review-batch:"+run.BatchID
			})
		})
	}
	if len(accepting) == 0 {
		return nil
	}
	oldest := accepting[0]
	ids := reviewBatchIDs(accepting, func(run gen.ListReviewRunsAcceptingDenialsRow) bool {
		return run.ID == oldest.ID || (oldest.BatchID != "" && run.BatchID == oldest.BatchID)
	})
	return s.recordReviewDenial(ctx, ids, d.Label)
}

func reviewBatchIDs(runs []gen.ListReviewRunsAcceptingDenialsRow, in func(gen.ListReviewRunsAcceptingDenialsRow) bool) []string {
	var ids []string
	for _, run := range runs {
		if in(run) {
			ids = append(ids, run.ID)
		}
	}
	return ids
}

func (s *Store) recordReviewDenial(ctx context.Context, ids []string, label string) error {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	return s.qw.RecordReviewDenial(ctx, gen.RecordReviewDenialParams{
		Label: label, MaxLabels: domain.MaxReviewDeniedLabels, Ids: string(encoded),
	})
}

// executingReviewTurn is the turn the reviewer Chat was executing at at, or the
// zero row, which delivers no batch, when there was none.
func executingReviewTurn(turns []gen.ListReviewChatTurnsForDenialsRow, at time.Time) gen.ListReviewChatTurnsForDenialsRow {
	for _, turn := range turns {
		if !turn.CompletedAt.Valid || !turn.CompletedAt.Time.Before(at) {
			return turn
		}
	}
	return gen.ListReviewChatTurnsForDenialsRow{}
}

// readReviewDenialFiles reads the published denial files. They stay until their
// denial is stored.
func readReviewDenialFiles(ctx context.Context, dir string) []pendingReviewDenial {
	if dir == "" || ctx.Err() != nil {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("list denied reviewer commands", "error", err)
		}
		return nil
	}
	var out []pendingReviewDenial
	for _, entry := range entries {
		if ctx.Err() != nil {
			break
		}
		reviewID, ok := domain.ReviewDenialReviewID(entry.Name())
		if !ok {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		file, err := os.Open(path) //nolint:gosec // a name listed from AO's own data dir.
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(file, maxReviewDenialFile))
		_ = file.Close()
		if err != nil {
			continue
		}
		d, ok := domain.ParseReviewDenial(string(data))
		if !ok {
			_ = os.Remove(path)
			continue
		}
		out = append(out, pendingReviewDenial{reviewID: reviewID, ReviewDenial: d, file: path})
	}
	return out
}
