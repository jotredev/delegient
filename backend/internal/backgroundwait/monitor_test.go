package backgroundwait

import (
	"context"
	"errors"
	"fmt"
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

func (f *fakeStore) SetSessionBackgroundTask(_ context.Context, _ domain.SessionID, since, ended *time.Time, run string) error {
	f.writes++
	f.rec.BackgroundTaskSince, f.rec.BackgroundTaskEndedAt, f.rec.BackgroundTaskRun = since, ended, run
	return nil
}

type fakeReader struct {
	availability string
	tasks        []ports.ChatBackgroundTask
	err          error
	// shellsComplete marks a partial reading whose shell list is complete.
	shellsComplete bool
	generation     string
	// detached is a session with no controller; reattached one whose
	// controller reconnected to its running agent.
	detached, reattached bool
	reads                int
	settled              []ports.ChatBackgroundTaskRun
}

func (f *fakeReader) BackgroundTasks(context.Context, domain.SessionID) (chatsvc.BackgroundTaskSnapshot, error) {
	f.reads++
	return chatsvc.BackgroundTaskSnapshot{Availability: f.availability, ShellsComplete: f.shellsComplete, Generation: f.generation,
		Settled: f.settled, Attached: !f.detached, Reattached: f.reattached, Tasks: f.tasks}, f.err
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
	expiry := f.store.rec.BackgroundTaskSince.Add(domain.BackgroundTaskLimit)
	// The sweep comes late: the wait still ended at the limit.
	f.now = f.now.Add(domain.BackgroundTaskLimit)
	f.sweep(t)
	if ended := f.store.rec.BackgroundTaskEndedAt; f.store.rec.BackgroundTaskSince != nil || ended == nil || !ended.Equal(expiry) {
		t.Fatalf("since = %v, ended = %v, want the wait closed at %v", f.store.rec.BackgroundTaskSince, ended, expiry)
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
		{"an agent without task reports ends it", "unavailable", nil, false},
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

// Codex and ACP readings are always partial, so a task that is over has to
// release its worker from such a reading too.
func TestSweepPartialReadingReleasesAFinishedTask(t *testing.T) {
	for _, over := range []string{"completed", "failed", "stopped"} {
		t.Run(over, func(t *testing.T) {
			f := newFixture(t)
			f.reader.availability = "partial"
			task := f.running("t", time.Minute)
			task.Kind, task.RunID = "agent", "run"
			f.reader.tasks = []ports.ChatBackgroundTask{task}
			f.sweep(t)
			task.State = over
			f.reader.tasks = []ports.ChatBackgroundTask{task}
			f.sweep(t)
			if f.waiting() || f.store.rec.BackgroundTaskEndedAt == nil {
				t.Fatal("an explicit end must release the worker")
			}
			// The outcome ages out of the inventory; the wait stays closed.
			f.reader.tasks = nil
			f.sweep(t)
			if f.waiting() {
				t.Fatal("a closed wait must not come back")
			}
		})
	}
}

func TestSweepCompleteShellInventory(t *testing.T) {
	for kind, want := range map[string]bool{"shell": false, "agent": true} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t)
			f.reader.availability, f.reader.shellsComplete = "partial", true
			task := f.running("t", time.Minute)
			task.Kind = kind
			f.reader.tasks = []ports.ChatBackgroundTask{task}
			f.sweep(t)
			f.reader.tasks = nil
			f.sweep(t)
			if f.waiting() != want {
				t.Fatalf("waiting = %v, want %v", f.waiting(), want)
			}
		})
	}
}

func TestSweepPartialReadingKeepsOnlyTheUncertainTask(t *testing.T) {
	f := newFixture(t)
	f.reader.availability = "partial"
	older, newer := f.running("older", time.Hour), f.running("newer", time.Minute)
	f.reader.tasks = []ports.ChatBackgroundTask{older, newer}
	f.sweep(t)
	newer.State = "completed"
	f.reader.tasks = []ports.ChatBackgroundTask{newer}
	f.sweep(t)
	if since := f.store.rec.BackgroundTaskSince; since == nil || !since.Equal(*older.StartedAt) {
		t.Fatalf("since = %v, want the task still unaccounted for, %v", since, older.StartedAt)
	}
}

// A provider can rename a launch once it has a job handle, or reuse a task ID
// for a new run: neither leaves the old entry behind.
func TestSweepReplacedRunIsOver(t *testing.T) {
	cases := map[string][2]ports.ChatBackgroundTask{
		"provisional identity": {{ID: "call", RunID: "call"}, {ID: "job", RunID: "call"}},
		"reused task ID":       {{ID: "job", RunID: "one"}, {ID: "job", RunID: "two"}},
	}
	for name, pair := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.reader.availability = "partial"
			for i := range pair {
				started := f.now.Add(-time.Minute)
				pair[i].State, pair[i].StartedAt = "running", &started
				f.reader.tasks = []ports.ChatBackgroundTask{pair[i]}
				f.sweep(t)
			}
			pair[1].State = "completed"
			f.reader.tasks = []ports.ChatBackgroundTask{pair[1]}
			f.sweep(t)
			if f.waiting() {
				t.Fatal("the replaced run must not keep the worker busy")
			}
		})
	}
}

// restart stands for a daemon restart: the monitor forgets every run.
func (f *fixture) restart() {
	f.monitor = New(f.store, f.reader, Config{Clock: func() time.Time { return f.now }})
}

// Until the restored controller attaches there is nothing to ask. Reconnected
// to its running agent, it may not list a subagent launched before: only a
// shell wait can be closed by the shell list.
func TestSweepRecordedWaitAfterRestart(t *testing.T) {
	for kind, want := range map[string]bool{"subagent": true, "shell": false} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t)
			f.reader.availability, f.reader.shellsComplete = "partial", true
			task := f.running("t", time.Minute)
			task.Kind = kind
			f.reader.tasks = []ports.ChatBackgroundTask{task}
			f.sweep(t)
			f.restart()
			f.reader.detached, f.reader.availability, f.reader.tasks = true, "unavailable", nil
			f.sweep(t)
			if !f.waiting() {
				t.Fatal("want the wait kept until a controller attaches")
			}
			f.reader.detached, f.reader.availability, f.reader.reattached = false, "partial", true
			f.sweep(t)
			f.sweep(t)
			if f.waiting() != want {
				t.Fatalf("waiting = %v, want %v", f.waiting(), want)
			}
		})
	}
}

// A shell listed after a restart does not stand for a subagent that was also
// running: the wait outlives the shell.
func TestSweepRestartKeepsTheUnlistedAgent(t *testing.T) {
	f := newFixture(t)
	f.reader.availability, f.reader.shellsComplete = "partial", true
	agent, shell := f.running("agent", time.Minute), f.running("shell", time.Hour)
	agent.Kind, shell.Kind = "subagent", "shell"
	f.reader.tasks = []ports.ChatBackgroundTask{agent, shell}
	f.sweep(t)
	f.restart()
	f.reader.reattached, f.reader.tasks = true, []ports.ChatBackgroundTask{shell}
	f.sweep(t)
	f.reader.tasks = nil
	f.sweep(t)
	if !f.waiting() {
		t.Fatal("want waiting on the subagent")
	}
}

// The recorded run listed again as over closes the wait after a restart.
func TestSweepRestartListsTheRecordedRunAsOver(t *testing.T) {
	f := newFixture(t)
	f.reader.availability = "partial"
	task := f.running("t", time.Minute)
	f.reader.tasks = []ports.ChatBackgroundTask{task}
	f.sweep(t)
	f.restart()
	task.State = "completed"
	f.reader.reattached, f.reader.tasks = true, []ports.ChatBackgroundTask{task}
	f.sweep(t)
	if f.waiting() {
		t.Fatal("want the wait over")
	}
}

// A new controller reconnected to the same process keeps its tasks; one that
// started a process (a provider switch, a relaunch) never reports the end of
// the previous one's.
func TestSweepNewController(t *testing.T) {
	for _, restarted := range []bool{false, true} {
		for _, reattached := range []bool{false, true} {
			t.Run(fmt.Sprintf("restarted=%v,reattached=%v", restarted, reattached), func(t *testing.T) {
				f := newFixture(t)
				task := f.running("agent", time.Minute)
				task.Kind = "subagent"
				f.reader.availability, f.reader.generation = "partial", "old"
				f.reader.tasks = []ports.ChatBackgroundTask{task}
				f.sweep(t)
				if restarted {
					f.restart()
				}
				f.reader.generation, f.reader.reattached, f.reader.tasks = "new", reattached, nil
				f.now = f.now.Add(time.Minute)
				f.sweep(t)
				f.sweep(t)
				if f.waiting() != reattached {
					t.Fatalf("waiting = %v, want %v", f.waiting(), reattached)
				}
				if ended := f.store.rec.BackgroundTaskEndedAt; !reattached && (ended == nil || !ended.Equal(f.now)) {
					t.Fatalf("ended = %v, want %v", ended, f.now)
				}
				// The new controller's own tasks count.
				f.reader.tasks = []ports.ChatBackgroundTask{f.running("tests", time.Second)}
				f.sweep(t)
				if !f.waiting() {
					t.Fatal("want waiting on the new controller's task")
				}
			})
		}
	}
}

// Terminated, hibernated and Terminal workers have no task to wait on: the wait
// closes once and the worker is not read again.
func TestSweepReleasesAWorkerThatCannotReportTasks(t *testing.T) {
	cases := map[string]func(*domain.SessionRecord, time.Time){
		"moved to Terminal": func(r *domain.SessionRecord, _ time.Time) { r.Mode = domain.SessionModeTUI },
		"terminated":        func(r *domain.SessionRecord, _ time.Time) { r.IsTerminated = true },
		"hibernated":        func(r *domain.SessionRecord, now time.Time) { r.HibernatedAt = &now },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.reader.tasks = []ports.ChatBackgroundTask{f.running("t", time.Minute)}
			f.sweep(t)
			change(&f.store.rec, f.now)
			f.now = f.now.Add(time.Minute)
			reads, writes := f.reader.reads, f.store.writes
			f.sweep(t)
			closedAt := f.now
			f.now = f.now.Add(time.Minute)
			f.sweep(t)
			ended := f.store.rec.BackgroundTaskEndedAt
			if f.store.rec.BackgroundTaskSince != nil || ended == nil || !ended.Equal(closedAt) {
				t.Fatalf("since = %v, ended = %v, want closed at %v", f.store.rec.BackgroundTaskSince, ended, closedAt)
			}
			if f.store.writes != writes+1 || f.reader.reads != reads {
				t.Fatalf("writes = %d, reads = %d, want one write and no read", f.store.writes-writes, f.reader.reads-reads)
			}
		})
	}
}

// Codex recovers no subagent on reconnect. A later wait reports the same child
// without a run identity and dated at that observation.
func TestSweepRecognizesARecoveredRunByItsTaskID(t *testing.T) {
	f := newFixture(t)
	f.reader.availability, f.reader.shellsComplete = "partial", true
	task := f.running("agent:child", time.Hour)
	task.Kind, task.RunID = "agent", "spawn"
	f.reader.tasks = []ports.ChatBackgroundTask{task}
	f.sweep(t)
	f.restart()
	f.reader.reattached, f.reader.tasks = true, nil
	f.sweep(t)
	task = f.running("agent:child", 0)
	task.Kind = "agent"
	f.reader.tasks = []ports.ChatBackgroundTask{task}
	f.sweep(t)
	task.State = "completed"
	f.reader.tasks = []ports.ChatBackgroundTask{task}
	f.sweep(t)
	if f.waiting() {
		t.Fatal("want the wait over once the provider confirms the end")
	}
}

// Readings can fail for longer than an ended task stays listed.
func TestSweepSettledRunEndsAWaitItsReadingsMissed(t *testing.T) {
	f := newFixture(t)
	f.reader.availability, f.reader.shellsComplete = "partial", true
	ended, open := f.running("ended", time.Minute), f.running("open", time.Hour)
	ended.Kind, ended.RunID, open.Kind, open.RunID = "agent", "a", "agent", "b"
	f.reader.tasks = []ports.ChatBackgroundTask{ended, open}
	f.sweep(t)
	f.reader.tasks = nil
	// An earlier run of the open task says nothing about the current one.
	f.reader.settled = []ports.ChatBackgroundTaskRun{{ID: "ended", RunID: "a"}, {ID: "open", RunID: "earlier"}}
	f.sweep(t)
	if since := f.store.rec.BackgroundTaskSince; since == nil || !since.Equal(*open.StartedAt) {
		t.Fatalf("since = %v, want only the run without an end, %v", since, open.StartedAt)
	}
	f.reader.settled = append(f.reader.settled, ports.ChatBackgroundTaskRun{ID: "open", RunID: "b"})
	f.sweep(t)
	if f.waiting() {
		t.Fatal("want the wait over")
	}
}
