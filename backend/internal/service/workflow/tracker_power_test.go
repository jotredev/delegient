package workflow

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/cdc"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func clockedTracker(st *fakeStore, ff *fakeFacts, now *time.Time) *Tracker {
	return NewTracker(st, ff, func() time.Time { return *now }, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func states(st *fakeStore) []string {
	var out []string
	for _, s := range st.segments {
		out = append(out, s.state)
	}
	return out
}

func TestSleepRecordsStoppedSegmentThenResumes(t *testing.T) {
	st := newFakeStore(domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"n1": sessionSnap(domain.StatusWorking, domain.ActivityActive, nil)}}
	now := t0
	tr := clockedTracker(st, ff, &now)
	tr.Handle(context.Background(), sessionEvent(cdc.EventSessionUpdated, "w1"))

	now = t0.Add(10 * time.Minute)
	if err := tr.Suspend(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	// While asleep nothing the worker does re-opens a working segment.
	tr.Handle(context.Background(), sessionEvent(cdc.EventSessionUpdated, "w1"))
	now = t0.Add(70 * time.Minute)
	if err := tr.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := states(st)
	want := []string{"working", domain.SegmentStopped, "working"}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("segments = %v", got)
	}
	if !st.segments[1].at.Equal(t0.Add(10*time.Minute)) || !st.segments[2].at.Equal(t0.Add(70*time.Minute)) {
		t.Fatalf("stopped must run from suspend to resume: %+v", st.segments)
	}
}

func TestSleepResumeAfterMissedSuspendUsesReportedTime(t *testing.T) {
	st := newFakeStore(domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"n1": sessionSnap(domain.StatusWorking, domain.ActivityActive, nil)}}
	now := t0
	tr := clockedTracker(st, ff, &now)
	tr.Handle(context.Background(), sessionEvent(cdc.EventSessionUpdated, "w1"))
	now = t0.Add(60 * time.Minute)
	// The suspend notice never arrived; the desktop reports the time on resume.
	if err := tr.Suspend(context.Background(), t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := tr.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(st.segments) != 3 || !st.segments[1].at.Equal(t0.Add(5*time.Minute)) {
		t.Fatalf("segments = %+v", st.segments)
	}
}

func TestSleepSkipsNodesWithoutWorkerAndFinishedNodes(t *testing.T) {
	st := newFakeStore(
		domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"},
		domain.WorkflowNode{ID: "n2"},
		domain.WorkflowNode{ID: "n3", WorkerSessionID: "w3"},
	)
	merged := sessionSnap(domain.StatusMerged, domain.ActivityIdle, func(s *Snapshot) {
		s.Facts.PRs = []domain.PRFacts{{URL: "u", Merged: true, TargetBranch: "feat/19"}}
	})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{
		"n1": sessionSnap(domain.StatusWorking, domain.ActivityActive, nil),
		"n3": merged,
	}}
	now := t0
	tr := clockedTracker(st, ff, &now)
	if err := tr.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	before := len(st.segments)
	now = t0.Add(time.Hour)
	if err := tr.Suspend(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	stopped := 0
	for _, s := range st.segments[before:] {
		if s.state != domain.SegmentStopped || s.node != "n1" {
			t.Fatalf("only the working node stops: %+v", s)
		}
		stopped++
	}
	if stopped != 1 {
		t.Fatalf("stopped segments = %d", stopped)
	}
}

func TestPlannedRestartRecordsNoStoppedSegment(t *testing.T) {
	// A planned update replaces the daemon while the agent keeps running: the
	// new daemon's reconcile finds the same facts and writes nothing.
	st := newFakeStore(domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"n1": sessionSnap(domain.StatusWorking, domain.ActivityActive, nil)}}
	now := t0
	tr := clockedTracker(st, ff, &now)
	if err := tr.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	restarted := clockedTracker(st, ff, &now)
	now = t0.Add(30 * time.Second)
	ids, err := restarted.HoldWorkingWorkers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// The agent is still running, so the boot recovery finds it and releases it.
	restarted.ReleaseHeld(context.Background(), ids)
	if got := states(st); len(got) != 1 || got[0] != "working" {
		t.Fatalf("segments = %v", got)
	}
}

func TestCrashedWorkerGapIsStoppedThenWorking(t *testing.T) {
	st := newFakeStore(domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"})
	lastActive := t0.Add(5 * time.Minute)
	working := sessionSnap(domain.StatusWorking, domain.ActivityActive, nil)
	ff := &fakeFacts{
		snaps:    map[domain.WorkflowNodeID]Snapshot{"n1": working},
		sessions: map[domain.SessionID]domain.Session{},
	}
	now := t0
	tr := clockedTracker(st, ff, &now)
	tr.Handle(context.Background(), sessionEvent(cdc.EventSessionUpdated, "w1"))

	sess := *working.Session
	sess.Activity.LastActivityAt = lastActive
	ff.sessions["w1"] = sess

	// The daemon boots after the crash: the worker was working.
	now = t0.Add(2 * time.Hour)
	ids, err := tr.HoldWorkingWorkers(context.Background())
	if err != nil || len(ids) != 1 {
		t.Fatalf("ids=%v err=%v", ids, err)
	}
	// Reconcile marks the dead agent exited; the node must not read as failed.
	exited := sessionSnap(domain.StatusExited, domain.ActivityExited, nil)
	ff.snaps["n1"] = exited
	tr.Handle(context.Background(), sessionEvent(cdc.EventSessionUpdated, "w1"))
	// The resume succeeds.
	ff.snaps["n1"] = sessionSnap(domain.StatusWorking, domain.ActivityActive, nil)
	tr.ReleaseHeld(context.Background(), ids)

	got := states(st)
	if len(got) != 3 || got[0] != "working" || got[1] != domain.SegmentStopped || got[2] != "working" {
		t.Fatalf("segments = %v", got)
	}
	if !st.segments[1].at.Equal(lastActive) || !st.segments[2].at.Equal(now) {
		t.Fatalf("gap must run from last activity to the resume: %+v", st.segments)
	}
	if st.closed != 0 {
		t.Fatal("a held worker is not finished")
	}
}

func TestHoldIgnoresIdleAndTerminatedWorkers(t *testing.T) {
	st := newFakeStore(
		domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"},
		domain.WorkflowNode{ID: "n2", WorkerSessionID: "w2"},
	)
	idle := domain.Session{}
	idle.ID, idle.Activity.State = "w1", domain.ActivityIdle
	dead := domain.Session{}
	dead.ID, dead.IsTerminated, dead.Activity.State = "w2", true, domain.ActivityActive
	ff := &fakeFacts{sessions: map[domain.SessionID]domain.Session{"w1": idle, "w2": dead}}
	now := t0
	tr := clockedTracker(st, ff, &now)
	ids, err := tr.HoldWorkingWorkers(context.Background())
	if err != nil || len(ids) != 0 {
		t.Fatalf("ids=%v err=%v", ids, err)
	}
}
