// Package backgroundwait records which workers still wait on a background task,
// so the session status and automatic review can tell them from idle ones. Only
// agents that report their background tasks (Chat providers) are ever recorded.
package backgroundwait

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	chatsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/chat"
)

// DefaultInterval is the cadence of task readings. It is well under the idle
// time automatic review requires, so a wait is recorded before a review starts.
const DefaultInterval = 5 * time.Second

// Store reads sessions and records their background waits.
type Store interface {
	ListAllSessions(context.Context) ([]domain.SessionRecord, error)
	SetSessionBackgroundTask(ctx context.Context, id domain.SessionID, since, endedAt *time.Time) error
}

// Reader reads one session's background tasks without waking its agent.
type Reader interface {
	BackgroundTasks(context.Context, domain.SessionID) (chatsvc.BackgroundTaskSnapshot, error)
}

// Config customizes the monitor.
type Config struct {
	Clock    func() time.Time
	Interval time.Duration
	Logger   *slog.Logger
}

// Monitor keeps each worker's background wait up to date.
type Monitor struct {
	store    Store
	reader   Reader
	clock    func() time.Time
	interval time.Duration
	logger   *slog.Logger

	mu sync.Mutex
	// firstSeen dates running tasks whose provider reports no start time.
	firstSeen map[domain.SessionID]map[string]time.Time
}

// New constructs a monitor.
func New(store Store, reader Reader, cfg Config) *Monitor {
	m := &Monitor{store: store, reader: reader, clock: cfg.Clock, interval: cfg.Interval, logger: cfg.Logger,
		firstSeen: map[domain.SessionID]map[string]time.Time{}}
	if m.clock == nil {
		m.clock = time.Now
	}
	if m.interval <= 0 {
		m.interval = DefaultInterval
	}
	if m.logger == nil {
		m.logger = slog.Default()
	}
	return m
}

// Sweep reads every live Chat worker once, isolating per-session failures.
func (m *Monitor) Sweep(ctx context.Context) error {
	sessions, err := m.store.ListAllSessions(ctx)
	if err != nil {
		return err
	}
	var group errgroup.Group
	group.SetLimit(4)
	for _, rec := range sessions {
		// A recorded wait is revisited whatever the mode, so a handoff to
		// Terminal ends it.
		if rec.Kind != domain.KindWorker || rec.IsTerminated ||
			(rec.Mode != domain.SessionModeChat && rec.BackgroundTaskSince == nil) {
			continue
		}
		group.Go(func() error {
			if err := m.refresh(ctx, rec); err != nil && ctx.Err() == nil {
				m.logger.Error("background wait: record failed", "session_id", rec.ID, "err", err)
			}
			return nil
		})
	}
	return group.Wait()
}

func (m *Monitor) refresh(ctx context.Context, rec domain.SessionRecord) error {
	reading, readErr := m.reader.BackgroundTasks(ctx, rec.ID)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	now := m.clock().UTC()
	prior := rec.BackgroundTaskSince
	// held is the recorded wait while nothing says it ended.
	held := prior
	if held != nil && now.Sub(*held) >= domain.BackgroundTaskLimit {
		held = nil
	}
	var since *time.Time
	switch {
	case readErr != nil:
		since = held
	case reading.Availability == "ready":
		since = m.newestRunning(rec.ID, reading, now)
	case reading.Availability == "partial":
		// A partial inventory can leave out a task that still runs.
		if since = m.newestRunning(rec.ID, reading, now); since == nil {
			since = held
		}
	}
	if (since == nil && prior == nil) || (since != nil && prior != nil && since.Equal(*prior)) {
		return nil
	}
	ended := rec.BackgroundTaskEndedAt
	if since == nil {
		ended = &now
	}
	return m.store.SetSessionBackgroundTask(ctx, rec.ID, since, ended)
}

// newestRunning is the start of the newest running task still under the limit,
// or nil when none is.
func (m *Monitor) newestRunning(id domain.SessionID, reading chatsvc.BackgroundTaskSnapshot, now time.Time) *time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := map[string]time.Time{}
	var newest *time.Time
	for _, task := range reading.Tasks {
		if task.State != "running" {
			continue
		}
		var started time.Time
		if task.StartedAt != nil {
			started = task.StartedAt.UTC()
		} else {
			key := task.ID + "/" + task.RunID
			first, ok := m.firstSeen[id][key]
			if !ok {
				first = now
			}
			seen[key], started = first, first
		}
		if now.Sub(started) < domain.BackgroundTaskLimit && (newest == nil || started.After(*newest)) {
			newest = &started
		}
	}
	if len(seen) == 0 {
		delete(m.firstSeen, id)
	} else {
		m.firstSeen[id] = seen
	}
	return newest
}

// Start reads on the configured cadence until ctx is cancelled.
func (m *Monitor) Start(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(m.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := m.Sweep(ctx); err != nil && ctx.Err() == nil {
					m.logger.Error("background wait: sweep failed", "err", err)
				}
			}
		}
	}()
	return done
}
