package store

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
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
	// writes, and maxReviewDenialFile what is read from one denial file.
	maxQueuedReviewDenials = 4096
	maxReviewDenialFile    = 1 << 20
)

type queuedReviewDenial struct {
	reviewID string
	domain.ReviewDenial
}

type reviewDenials struct {
	mu     sync.Mutex
	queued []queuedReviewDenial
	// dir holds the files terminal reviewer hooks append to; empty for a store
	// that was not opened on a data directory.
	dir string
}

// QueueReviewDenial notes a tool call the reviewer of reviewID was just denied.
// It never waits for the database.
func (s *Store) QueueReviewDenial(reviewID, label string) {
	s.denials.mu.Lock()
	defer s.denials.mu.Unlock()
	if len(s.denials.queued) >= maxQueuedReviewDenials {
		return
	}
	s.denials.queued = append(s.denials.queued, queuedReviewDenial{
		reviewID:     reviewID,
		ReviewDenial: domain.ReviewDenial{At: time.Now(), Label: domain.NormalizeReviewDeniedLabel(label)},
	})
}

// SetReviewDenialDir names the directory of the terminal reviewers' denial files.
func (s *Store) SetReviewDenialDir(dir string) { s.denials.dir = dir }

// drainReviewDenials writes every pending denial. The caller holds writeMu. It
// is best-effort: a denial that cannot be written is logged and dropped.
func (s *Store) drainReviewDenials() {
	s.denials.mu.Lock()
	pending := s.denials.queued
	s.denials.queued = nil
	s.denials.mu.Unlock()
	pending = append(pending, takeReviewDenialFiles(s.denials.dir)...)
	for _, d := range pending {
		if err := s.addReviewDenial(context.Background(), d); err != nil {
			slog.Warn("record denied reviewer command", "review", d.reviewID, "label", d.Label, "error", err)
		}
	}
}

// addReviewDenial counts d on the passes its reviewer was working on when it
// happened. One that matches none came late and is dropped.
func (s *Store) addReviewDenial(ctx context.Context, d queuedReviewDenial) error {
	runs, err := s.qw.ListReviewRunsAcceptingDenials(ctx, d.reviewID)
	if err != nil {
		return err
	}
	for _, run := range runs {
		since := run.CreatedAt
		if run.LaunchingAt.Valid {
			since = run.LaunchingAt.Time
		}
		if (d.LaunchID != "" && run.LaunchID != d.LaunchID) || d.At.Before(since) {
			continue
		}
		if err := s.qw.RecordReviewDenial(ctx, gen.RecordReviewDenialParams{
			Label: d.Label, MaxLabels: domain.MaxReviewDeniedLabels, ID: run.ID,
		}); err != nil {
			return err
		}
	}
	return nil
}

// takeReviewDenialFiles reads and removes the denial files. Each is renamed
// first, so a hook writing meanwhile starts a new one.
func takeReviewDenialFiles(dir string) []queuedReviewDenial {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	const taken = ".taken"
	var out []queuedReviewDenial
	for _, entry := range entries {
		reviewID := strings.TrimSuffix(entry.Name(), taken)
		path := filepath.Join(dir, reviewID+taken)
		if reviewID == entry.Name() {
			if err := os.Rename(filepath.Join(dir, reviewID), path); err != nil {
				continue
			}
		}
		file, err := os.Open(path) //nolint:gosec // a name listed from AO's own data dir.
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(file, maxReviewDenialFile))
		_ = file.Close()
		_ = os.Remove(path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			if d, ok := domain.ParseReviewDenial(line); ok {
				out = append(out, queuedReviewDenial{reviewID: reviewID, ReviewDenial: d})
			}
		}
	}
	return out
}
