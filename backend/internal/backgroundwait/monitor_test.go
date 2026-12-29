package backgroundwait

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	chatsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/chat"
)

type fakeStore struct {
	rec    domain.SessionRecord
	writes int
}

func (f *fakeStore) ListAllSessions(context.Context) ([]domain.SessionRecord, error) {
	return []domain.SessionRecord{f.rec}, nil
}

func (f *fakeStore) SetSessionBackgroundTask(_ context.Context, _ domain.SessionID, since, ended *time.Time) error {
	f.writes++
	f.rec.BackgroundTaskSince, f.rec.BackgroundTaskEndedAt = since, ended
	return nil
}

type fakeReader struct {
	availability string
	tasks        []ports.ChatBackgroundTask
	err          error
}

func (f *fakeReader) BackgroundTasks(context.Context, domain.SessionID) (chatsvc.BackgroundTaskSnapshot, error) {
	return chatsvc.BackgroundTaskSnapshot{Availability: f.availability, Tasks: f.tasks}, f.err
}

type fixture struct {
	now     time.Time
	store   *fakeStore
	reader  *fakeReader
	monitor *Monitor
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
		store: &fakeStore{rec: domain.SessionRecord{ID: "w", Kind: domain.KindWorker, Mode: domain.SessionModeChat,
			Activity: domain.Activity{State: domain.ActivityIdle}}},
		reader: &fakeReader{availability: "ready"},
	}
	f.monitor = New(f.store, f.reader, Config{Clock: func() time.Time { return f.now }})
	return f
}

func (f *fixture) sweep(t *testing.T) {
	t.Helper()
	if err := f.monitor.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) waiting() bool { return f.store.rec.WaitingOnBackgroundTask(f.now) }

func (f *fixture) running(id string, ago time.Duration) ports.ChatBackgroundTask {
	started := f.now.Add(-ago)
	return ports.ChatBackgroundTask{ID: id, State: "running", StartedAt: &started}
}

func TestSweepFollowsARunningTask(t *testing.T) {
	for _, over := range []string{"completed", "failed", "stopped", "gone"} {
		t.Run(over, func(t *testing.T) {
			f := newFixture(t)
			task := f.running("t", time.Minute)
			f.reader.tasks = []ports.ChatBackgroundTask{task}
			f.sweep(t)
			f.sweep(t)
			if !f.waiting() || f.store.writes != 1 {
				t.Fatalf("waiting = %v, writes = %d, want waiting after one write", f.waiting(), f.store.writes)
			}
			task.State = over
			f.reader.tasks = []ports.ChatBackgroundTask{task}
			if over == "gone" {
				f.reader.tasks = nil
			}
			f.now = f.now.Add(time.Minute)
			f.sweep(t)
			ended := f.store.rec.BackgroundTaskEndedAt
			if f.waiting() || ended == nil || !ended.Equal(f.now) {
				t.Fatalf("waiting = %v, ended = %v, want over at %v", f.waiting(), ended, f.now)
			}
		})
	}
}

func TestSweepReleasesAProcessLeftOpen(t *testing.T) {
	f := newFixture(t)
	f.reader.tasks = []ports.ChatBackgroundTask{f.running("server", time.Minute)}
	f.sweep(t)
	f.now = f.now.Add(domain.BackgroundTaskLimit)
	f.sweep(t)
	if f.store.rec.BackgroundTaskSince != nil || f.store.rec.BackgroundTaskEndedAt == nil {
		t.Fatalf("since = %v, want the wait closed at the limit", f.store.rec.BackgroundTaskSince)
	}
	// A newer task next to the old server counts again.
	f.reader.tasks = append(f.reader.tasks, f.running("tests", time.Minute))
	f.sweep(t)
	if !f.waiting() {
		t.Fatal("a newer task must keep the worker busy")
	}
}

func TestSweepLimitCountsFromFirstSightWithoutAStartTime(t *testing.T) {
	f := newFixture(t)
	f.reader.tasks = []ports.ChatBackgroundTask{{ID: "t", State: "running"}}
	f.sweep(t)
	f.now = f.now.Add(domain.BackgroundTaskLimit - time.Second)
	f.sweep(t)
	if !f.waiting() {
		t.Fatal("want waiting just under the limit")
	}
	f.now = f.now.Add(time.Second)
	f.sweep(t)
	if f.waiting() || f.store.rec.BackgroundTaskSince != nil {
		t.Fatal("want the wait over at the limit")
	}
}

func TestSweepLeavesAnAgentWithoutTaskReportsAlone(t *testing.T) {
	f := newFixture(t)
	f.reader.availability = "unavailable"
	f.sweep(t)
	if f.store.writes != 0 {
		t.Fatalf("writes = %d, want none", f.store.writes)
	}
}

func TestSweepWithoutACompleteReading(t *testing.T) {
	cases := []struct {
		name         string
		availability string
		err          error
		want         bool
	}{
		{"failed read keeps the wait", "unavailable", errors.New("timeout"), true},
		{"partial reading keeps the wait", "partial", nil, true},
		{"lost provider ends it", "unavailable", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.reader.tasks = []ports.ChatBackgroundTask{f.running("t", time.Minute)}
			f.sweep(t)
			f.reader.availability, f.reader.err, f.reader.tasks = tc.availability, tc.err, nil
			f.sweep(t)
			if f.waiting() != tc.want {
				t.Fatalf("waiting = %v, want %v", f.waiting(), tc.want)
			}
		})
	}
}
