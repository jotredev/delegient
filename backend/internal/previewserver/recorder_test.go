package previewserver

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

type recorderCall struct {
	started bool
	run     domain.ServerRun
	id      int64
	reason  string
}

type fakeRecorder struct {
	mu       sync.Mutex
	calls    []recorderCall
	startErr error
	stopped  chan struct{}
}

func newFakeRecorder() *fakeRecorder { return &fakeRecorder{stopped: make(chan struct{}, 4)} }

func (f *fakeRecorder) ServerStarted(_ context.Context, run domain.ServerRun) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return 0, f.startErr
	}
	f.calls = append(f.calls, recorderCall{started: true, run: run, id: 7})
	return 7, nil
}

func (f *fakeRecorder) ServerStopped(_ context.Context, id int64, _ time.Time, reason string) error {
	f.mu.Lock()
	f.calls = append(f.calls, recorderCall{id: id, reason: reason})
	f.mu.Unlock()
	f.stopped <- struct{}{}
	return nil
}

func (f *fakeRecorder) snapshot() []recorderCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]recorderCall(nil), f.calls...)
}

func TestManagerRecordsStartAndStop(t *testing.T) {
	workspace := writeLaunchFile(t, []Configuration{helperConfiguration("web", TargetApp)})
	manager := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(manager.Close)
	rec := newFakeRecorder()
	manager.SetRecorder(rec)

	status, err := manager.Start(context.Background(), "ao-1", "", workspace, "", nil)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, err := manager.Stop(context.Background(), "ao-1"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	select {
	case <-rec.stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("stop was never recorded")
	}
	calls := rec.snapshot()
	if len(calls) != 2 || !calls[0].started || calls[1].started {
		t.Fatalf("calls = %+v, want start then stop", calls)
	}
	if calls[0].run.SessionID != "ao-1" || calls[0].run.Port != status.Port || calls[0].run.URL != status.URL || calls[0].run.Command == "" {
		t.Fatalf("recorded run = %+v, status = %+v", calls[0].run, status)
	}
	if calls[1].id != 7 || calls[1].reason != ServerStopReasonStopped {
		t.Fatalf("stop = %+v", calls[1])
	}
}

func TestManagerRecordsCrashAsExited(t *testing.T) {
	workspace := writeLaunchFile(t, []Configuration{crashConfiguration("crashy", TargetApp)})
	manager := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(manager.Close)
	rec := newFakeRecorder()
	manager.SetRecorder(rec)
	if _, err := manager.Start(context.Background(), "ao-1", "", workspace, "", nil); err != nil {
		t.Fatalf("Start: %v", err)
	}
	select {
	case <-rec.stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("crash was never recorded")
	}
	calls := rec.snapshot()
	if calls[len(calls)-1].reason != ServerStopReasonExited {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestRecorderErrorDoesNotFailStart(t *testing.T) {
	workspace := writeLaunchFile(t, []Configuration{helperConfiguration("web", TargetApp)})
	manager := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(manager.Close)
	rec := newFakeRecorder()
	rec.startErr = errors.New("database is locked")
	manager.SetRecorder(rec)
	status, err := manager.Start(context.Background(), "ao-1", "", workspace, "", nil)
	if err != nil || status.State != StateReady {
		t.Fatalf("a failing recorder must not fail the start: %v %+v", err, status)
	}
	if _, err := manager.Stop(context.Background(), "ao-1"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	if calls := rec.snapshot(); len(calls) != 0 {
		t.Fatalf("an unrecorded run must not record a stop: %+v", calls)
	}
}
