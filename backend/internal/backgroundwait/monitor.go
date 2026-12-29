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
	// open holds, per session, the runs seen running and not yet known to be
	// over. A session is present once a task of its has been seen.
	open map[domain.SessionID]map[taskRun]openTask
}

// taskRun is one execution of a task: providers reuse task IDs.
type taskRun struct{ id, run string }

type openTask struct {
	kind string
	// started is the provider's start time, or else when the run was first seen.
	started time.Time
}

// New constructs a monitor.
func New(store Store, reader Reader, cfg Config) *Monitor {
	m := &Monitor{store: store, reader: reader, clock: cfg.Clock, interval: cfg.Interval, logger: cfg.Logger,
		open: map[domain.SessionID]map[taskRun]openTask{}}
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
	case reading.Availability == "ready" || reading.Availability == "partial":
		since = m.newestOpen(rec.ID, reading, held, now)
	default:
		m.forget(rec.ID)
	}
	if (since == nil && prior == nil) || (since != nil && prior != nil && since.Equal(*prior)) {
		return nil
	}
	ended := rec.BackgroundTaskEndedAt
	if since == nil {
		// A wait noticed after its limit ended at the limit.
		at := now
		if expiry := prior.Add(domain.BackgroundTaskLimit); expiry.Before(at) {
			at = expiry
		}
		ended = &at
	}
	return m.store.SetSessionBackgroundTask(ctx, rec.ID, since, ended)
}

// newestOpen brings the session's open runs up to date with a reading and
// returns the start of the newest one still under the limit, or nil when none
// is. held is the recorded wait, which stands in for runs the monitor no longer
// knows after a daemon restart.
func (m *Monitor) newestOpen(id domain.SessionID, reading chatsvc.BackgroundTaskSnapshot, held *time.Time, now time.Time) *time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	previous, known := m.open[id]
	open := map[taskRun]openTask{}
	// listedIDs and listedRuns recognize an open run that another replaced.
	listedIDs, listedRuns := map[string]bool{}, map[string]bool{}
	listed := map[taskRun]bool{}
	for _, task := range reading.Tasks {
		key := taskRun{task.ID, task.RunID}
		listed[key], listedIDs[task.ID], listedRuns[task.RunID] = true, true, true
		if task.State != "running" {
			continue
		}
		started := now
		if task.StartedAt != nil {
			started = task.StartedAt.UTC()
		} else if before, ok := previous[key]; ok {
			started = before.started
		}
		open[key] = openTask{kind: task.Kind, started: started}
	}
	// A run left out is over when the list it belongs to is complete, or when
	// another run took its place: a launch renamed once it had a job handle, or
	// a task ID reused. Otherwise the omission proves nothing.
	for key, task := range previous {
		over := listed[key] || listedIDs[key.id] || (key.id == key.run && listedRuns[key.run]) ||
			reading.Availability == "ready" || (reading.ShellsComplete && task.kind == "shell")
		if !over {
			open[key] = task
		}
	}
	if known || len(open) > 0 {
		m.open[id] = open
	}
	var newest *time.Time
	for _, task := range open {
		if now.Sub(task.started) < domain.BackgroundTaskLimit && (newest == nil || task.started.After(*newest)) {
			started := task.started
			newest = &started
		}
	}
	if !known && len(open) == 0 && reading.Availability == "partial" && !reading.ShellsComplete {
		return held
	}
	return newest
}

func (m *Monitor) forget(id domain.SessionID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.open, id)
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
