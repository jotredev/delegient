// Package backgroundwait records which workers still wait on a background task,
// so the session status and automatic review can tell them from idle ones. Only
// agents that report their background tasks (Chat providers) are ever recorded.
package backgroundwait

import (
	"context"
	"encoding/json"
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
	SetSessionBackgroundTask(ctx context.Context, id domain.SessionID, since, endedAt *time.Time, run string) error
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
	// generations holds the controller each session was last read from.
	generations map[domain.SessionID]string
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
		open: map[domain.SessionID]map[taskRun]openTask{}, generations: map[domain.SessionID]string{}}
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

// Sweep reads every Chat worker once, isolating per-session failures.
func (m *Monitor) Sweep(ctx context.Context) error {
	sessions, err := m.store.ListAllSessions(ctx)
	if err != nil {
		return err
	}
	var group errgroup.Group
	group.SetLimit(4)
	for _, rec := range sessions {
		// A recorded wait is revisited whatever became of the worker, so that
		// nothing leaves it behind.
		if rec.Kind != domain.KindWorker || (!reportsTasks(rec) && rec.BackgroundTaskSince == nil) {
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

// reportsTasks reports a worker whose background tasks can still be running. A
// terminated or hibernated agent has no process left, and Terminal does not
// report tasks.
func reportsTasks(rec domain.SessionRecord) bool {
	return !rec.IsTerminated && rec.Mode == domain.SessionModeChat && rec.HibernatedAt == nil
}

// wait is what a session records: the start of its newest open run, and what a
// restarted daemon needs to know about it.
type wait struct {
	since *time.Time
	// run encodes a recordedRun.
	run string
}

// recordedRun is the only open run of a wait. A wait for several keeps no
// identity, and a kind only when all are shells.
type recordedRun struct {
	ID   string `json:"id,omitempty"`
	Run  string `json:"run,omitempty"`
	Kind string `json:"kind,omitempty"`
}

func (m *Monitor) refresh(ctx context.Context, rec domain.SessionRecord) error {
	var reading chatsvc.BackgroundTaskSnapshot
	var readErr error
	if reportsTasks(rec) {
		reading, readErr = m.reader.BackgroundTasks(ctx, rec.ID)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	now := m.clock().UTC()
	prior := wait{rec.BackgroundTaskSince, rec.BackgroundTaskRun}
	// held is the recorded wait while nothing says it ended.
	held := prior
	if held.since != nil && now.Sub(*held.since) >= domain.BackgroundTaskLimit {
		held = wait{}
	}
	var next wait
	switch {
	case !reportsTasks(rec):
		m.forget(rec.ID)
	case readErr != nil || !reading.Attached:
		// No controller to ask, as while the daemon restores sessions or a
		// controller reconnects. An agent that died is no longer idle.
		next = held
	default:
		next = m.newestOpen(rec.ID, reading, held, now)
	}
	if next.run == prior.run && (next.since == nil) == (prior.since == nil) &&
		(next.since == nil || next.since.Equal(*prior.since)) {
		return nil
	}
	ended := rec.BackgroundTaskEndedAt
	switch {
	case next.since != nil:
		if prior.since == nil {
			ended = nil
		}
	case prior.since != nil:
		// A wait noticed after its limit ended at the limit.
		at := now
		if expiry := prior.since.Add(domain.BackgroundTaskLimit); expiry.Before(at) {
			at = expiry
		}
		ended = &at
	}
	return m.store.SetSessionBackgroundTask(ctx, rec.ID, next.since, ended, next.run)
}

// newestOpen brings the session's open runs up to date with an attached
// controller's reading and returns the wait they amount to. held is the
// recorded wait, which stands in for runs the monitor no longer knows after a
// daemon restart. Neither outlives the agent process they were read from: its
// successor never reports their end.
func (m *Monitor) newestOpen(id domain.SessionID, reading chatsvc.BackgroundTaskSnapshot, held wait, now time.Time) wait {
	m.mu.Lock()
	defer m.mu.Unlock()
	previous, known := m.open[id]
	// A new controller that did not reconnect to a running process started one.
	if !reading.Reattached && m.generations[id] != reading.Generation {
		previous, known, held = nil, true, wait{}
	}
	m.generations[id] = reading.Generation
	if reading.Availability != "ready" && reading.Availability != "partial" {
		// This agent reports no tasks.
		delete(m.open, id)
		return wait{}
	}
	if !known && held.since != nil {
		var recorded recordedRun
		// An empty or unreadable record stands for a run of unknown identity.
		_ = json.Unmarshal([]byte(held.run), &recorded)
		previous = map[taskRun]openTask{{recorded.ID, recorded.Run}: {kind: recorded.Kind, started: *held.since}}
	}
	open := map[taskRun]openTask{}
	// listedIDs and listedRuns recognize an open run that another replaced.
	listedIDs, listedRuns := map[string]bool{}, map[string]bool{}
	listed := map[taskRun]bool{}
	// listedStarts recognizes the run a recorded wait stands for.
	listedStarts := map[int64]bool{}
	for _, task := range reading.Tasks {
		key := taskRun{task.ID, task.RunID}
		listed[key], listedIDs[task.ID], listedRuns[task.RunID] = true, true, true
		if task.StartedAt != nil {
			listedStarts[task.StartedAt.UnixNano()] = true
		}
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
	for _, ended := range reading.Settled {
		listed[taskRun{ended.ID, ended.RunID}], listedRuns[ended.RunID] = true, true
	}
	// A run left out is over when the list it belongs to is complete, or when
	// another run took its place: a launch renamed once it had a job handle, or
	// a task ID reused. Otherwise the omission proves nothing.
	for key, task := range previous {
		over := reading.Availability == "ready" || (reading.ShellsComplete && task.kind == "shell")
		if key == (taskRun{}) {
			over = over || listedStarts[task.started.UnixNano()]
		} else {
			over = over || listed[key] || listedIDs[key.id] || (key.id == key.run && listedRuns[key.run])
		}
		if !over {
			open[key] = task
		}
	}
	if known || len(open) > 0 {
		m.open[id] = open
	}
	return recordWait(open, now)
}

// recordWait summarizes the open runs still under the limit.
func recordWait(open map[taskRun]openTask, now time.Time) wait {
	var out wait
	var only recordedRun
	count, shells := 0, 0
	for key, task := range open {
		if now.Sub(task.started) >= domain.BackgroundTaskLimit {
			continue
		}
		count++
		if task.kind == "shell" {
			shells++
		}
		only = recordedRun{ID: key.id, Run: key.run, Kind: task.kind}
		if out.since == nil || task.started.After(*out.since) {
			started := task.started
			out.since = &started
		}
	}
	switch {
	case count == 0:
		return out
	case count > 1 && shells == count:
		only = recordedRun{Kind: "shell"}
	case count > 1:
		return out
	}
	encoded, _ := json.Marshal(only) // strings only
	out.run = string(encoded)
	return out
}

func (m *Monitor) forget(id domain.SessionID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.open, id)
	delete(m.generations, id)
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
