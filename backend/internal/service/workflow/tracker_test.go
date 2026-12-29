package workflow

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/cdc"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

var t0 = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

type seg struct {
	node                 domain.WorkflowNodeID
	kind, subject, state string
	at                   time.Time
	end                  *time.Time
}

// fakeStore is an in-memory TrackerStore with the same fingerprint short
// circuit as the SQLite store.
type fakeStore struct {
	mu          sync.Mutex
	plan        domain.WorkflowPlan
	binds       []domain.SessionID
	transitions int
	changed     int
	segments    []seg
	reviewer    []string
	closed      int
	times       []planTimes
}

type planTimes struct {
	started, finished *time.Time
	status            domain.WorkflowPlanStatus
}

func newFakeStore(nodes ...domain.WorkflowNode) *fakeStore {
	for i := range nodes {
		nodes[i].PlanID = "plan1"
		if nodes[i].Kind == "" {
			nodes[i].Kind = domain.WorkflowNodeWorker
		}
	}
	return &fakeStore{plan: domain.WorkflowPlan{
		ID: "plan1", ProjectID: "p1", OrchestratorSessionID: "orch", IssueBranch: "feat/19", DefaultBranch: "main",
		Status: domain.WorkflowPlanRunning, Nodes: nodes,
	}}
}

func (f *fakeStore) SetNodeBriefBodyIfEmpty(_ context.Context, id domain.WorkflowNodeID, body string, _ time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.plan.Nodes {
		n := &f.plan.Nodes[i]
		if n.ID != id {
			continue
		}
		if n.Brief == nil {
			n.Brief = &domain.WorkflowNodeBrief{}
		}
		if n.Brief.Body != "" {
			return false, nil
		}
		n.Brief.Body = body
		return true, nil
	}
	return false, nil
}

func (f *fakeStore) node(i int) *domain.WorkflowNode { return &f.plan.Nodes[i] }

func (f *fakeStore) ListActiveWorkflowPlans(context.Context) ([]domain.WorkflowPlan, error) {
	return []domain.WorkflowPlan{f.plan}, nil
}
func (f *fakeStore) ListActiveNodesForProject(_ context.Context, p domain.ProjectID) ([]domain.WorkflowNode, error) {
	if p != f.plan.ProjectID {
		return nil, nil
	}
	return append([]domain.WorkflowNode(nil), f.plan.Nodes...), nil
}
func (f *fakeStore) FindNodeByWorker(_ context.Context, id domain.SessionID) (domain.WorkflowNode, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, n := range f.plan.Nodes {
		if n.WorkerSessionID == id {
			return n, true, nil
		}
	}
	return domain.WorkflowNode{}, false, nil
}
func (f *fakeStore) BindNodeWorker(_ context.Context, node domain.WorkflowNodeID, id domain.SessionID, _ time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.plan.Nodes {
		if f.plan.Nodes[i].ID == node && f.plan.Nodes[i].WorkerSessionID == "" {
			f.plan.Nodes[i].WorkerSessionID = id
			f.binds = append(f.binds, id)
			return true, nil
		}
	}
	return false, nil
}
func (f *fakeStore) TransitionNodeSegment(_ context.Context, node domain.WorkflowNodeID, kind, subject, state string, at time.Time, fp string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.transitions++
	for i := range f.plan.Nodes {
		if f.plan.Nodes[i].ID != node {
			continue
		}
		if f.plan.Nodes[i].Fingerprint == fp {
			return false, nil
		}
		f.plan.Nodes[i].Fingerprint = fp
		f.changed++
		f.segments = append(f.segments, seg{node: node, kind: kind, subject: subject, state: state, at: at})
		return true, nil
	}
	return false, nil
}
func (f *fakeStore) TransitionReviewerSegment(_ context.Context, _ domain.WorkflowNodeID, _, state string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reviewer = append(f.reviewer, state)
	return nil
}
func (f *fakeStore) CloseOpenSegments(context.Context, domain.WorkflowNodeID, time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed++
	return nil
}
func (f *fakeStore) GetWorkflowPlan(context.Context, domain.WorkflowPlanID) (domain.WorkflowPlan, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.plan
	p.Nodes = append([]domain.WorkflowNode(nil), f.plan.Nodes...)
	return p, nil
}
func (f *fakeStore) GetWorkflowPlanByOrchestrator(context.Context, domain.SessionID) (domain.WorkflowPlan, error) {
	return f.GetWorkflowPlan(context.Background(), "plan1")
}
func (f *fakeStore) ListWorkflowSegments(context.Context, domain.WorkflowPlanID) ([]domain.WorkflowSegment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []domain.WorkflowSegment
	for i, s := range f.segments {
		out = append(out, domain.WorkflowSegment{ID: int64(i + 1), NodeID: s.node, SubjectKind: s.kind, SubjectID: s.subject, State: s.state, StartedAt: s.at, EndedAt: s.end})
	}
	return out, nil
}
func (f *fakeStore) SetWorkflowPlanTimes(_ context.Context, _ domain.WorkflowPlanID, started, finished *time.Time, status domain.WorkflowPlanStatus, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.times = append(f.times, planTimes{started, finished, status})
	f.plan.StartedAt, f.plan.FinishedAt, f.plan.Status = started, finished, status
	return nil
}

// fakeFacts returns canned snapshots keyed by node id.
type fakeFacts struct {
	snaps     map[domain.WorkflowNodeID]Snapshot
	sessions  map[domain.SessionID]domain.Session
	worker    map[int]domain.SessionID
	finalPR   domain.PRFacts
	hasFinal  bool
	finalRuns []domain.ReviewRun
	snapCalls int
}

func (f *fakeFacts) ReviewRuns(_ context.Context, _ domain.SessionID, prURL string) ([]domain.ReviewRun, map[string][]string, error) {
	var out []domain.ReviewRun
	for _, run := range f.finalRuns {
		if run.PRURL == prURL {
			out = append(out, run)
		}
	}
	return out, nil, nil
}

func (f *fakeFacts) Snapshot(_ context.Context, n domain.WorkflowNode, _ domain.WorkflowPlan, gone bool) (Snapshot, error) {
	f.snapCalls++
	s := f.snaps[n.ID]
	if gone {
		s.Facts.WorkerGone = true
	}
	return s, nil
}
func (f *fakeFacts) Session(_ context.Context, id domain.SessionID) (domain.Session, bool, error) {
	s, ok := f.sessions[id]
	return s, ok, nil
}
func (f *fakeFacts) FindWorkerByIssue(_ context.Context, _ domain.ProjectID, _ domain.SessionID, n int) (domain.SessionID, bool, error) {
	id, ok := f.worker[n]
	return id, ok, nil
}
func (f *fakeFacts) FinalPR(context.Context, domain.WorkflowPlan) (domain.PRFacts, bool, error) {
	return f.finalPR, f.hasFinal, nil
}

func newTracker(st *fakeStore, ff *fakeFacts) *Tracker {
	return NewTracker(st, ff, func() time.Time { return t0 }, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func sessionSnap(status domain.SessionStatus, act domain.ActivityState, mod func(*Snapshot)) Snapshot {
	s := &domain.Session{Status: status}
	s.ID = "w1"
	s.Activity.State = act
	snap := Snapshot{Session: s, Facts: domain.NodeFacts{Session: s, IssueBranch: "feat/19"}}
	if mod != nil {
		mod(&snap)
	}
	return snap
}

func sessionEvent(typ cdc.EventType, session string) cdc.Event {
	return cdc.Event{Type: typ, ProjectID: "p1", SessionID: session, Payload: json.RawMessage(`{"id":"x"}`)}
}

func TestHandleIgnoresWorkflowPlanEvents(t *testing.T) {
	st := newFakeStore(domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"n1": sessionSnap(domain.StatusWorking, domain.ActivityActive, nil)}}
	tr := newTracker(st, ff)
	tr.Handle(context.Background(), cdc.Event{Type: cdc.EventSessionUpdated, ProjectID: "p1", SessionID: "w1", Payload: json.RawMessage(`{"kind":"workflow_plan","planId":"plan1"}`)})
	if st.transitions != 0 || ff.snapCalls != 0 {
		t.Fatalf("a workflow_plan event must not touch the store (transitions=%d snaps=%d)", st.transitions, ff.snapCalls)
	}
	tr.Handle(context.Background(), cdc.Event{Type: cdc.EventSessionUpdated, ProjectID: "p1", Payload: json.RawMessage(`{}`)})
	if st.transitions != 0 {
		t.Fatal("a project-level event must be ignored")
	}
}

func TestSessionCreatedBindsNodeByIssue(t *testing.T) {
	st := newFakeStore(domain.WorkflowNode{ID: "n1", SubIssueNumber: 41})
	worker := domain.Session{}
	worker.ID, worker.ProjectID, worker.Kind, worker.IssueID = "w1", "p1", domain.KindWorker, "#41"
	other := domain.Session{}
	other.ID, other.ProjectID, other.Kind, other.IssueID = "w2", "p2", domain.KindWorker, "#41"
	noMatch := domain.Session{}
	noMatch.ID, noMatch.ProjectID, noMatch.Kind, noMatch.IssueID = "w3", "p1", domain.KindWorker, "#99"
	ff := &fakeFacts{
		sessions: map[domain.SessionID]domain.Session{"w1": worker, "w2": other, "w3": noMatch},
		snaps:    map[domain.WorkflowNodeID]Snapshot{"n1": sessionSnap(domain.StatusWorking, domain.ActivityActive, nil)},
	}
	tr := newTracker(st, ff)
	tr.Handle(context.Background(), sessionEvent(cdc.EventSessionCreated, "w2"))
	tr.Handle(context.Background(), sessionEvent(cdc.EventSessionCreated, "w3"))
	if len(st.binds) != 0 {
		t.Fatalf("session of another project or issue must not bind: %v", st.binds)
	}
	tr.Handle(context.Background(), sessionEvent(cdc.EventSessionCreated, "w1"))
	tr.Handle(context.Background(), sessionEvent(cdc.EventSessionUpdated, "w1"))
	if len(st.binds) != 1 || st.binds[0] != "w1" {
		t.Fatalf("binds = %v, want exactly [w1]", st.binds)
	}
	if len(st.segments) != 1 || st.segments[0].state != string(domain.NodeWorking) {
		t.Fatalf("first observation must open a working segment: %+v", st.segments)
	}
}

func TestPRMergedIntoIssueBranchTransitionsToIntegrated(t *testing.T) {
	st := newFakeStore(domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"n1": sessionSnap(domain.StatusWorking, domain.ActivityActive, nil)}}
	tr := newTracker(st, ff)
	tr.Handle(context.Background(), sessionEvent(cdc.EventSessionUpdated, "w1"))
	ff.snaps["n1"] = sessionSnap(domain.StatusMerged, domain.ActivityIdle, func(s *Snapshot) {
		s.Facts.PRs = []domain.PRFacts{{URL: "pr1", TargetBranch: "feat/19", Merged: true}}
	})
	tr.Handle(context.Background(), sessionEvent(cdc.EventPRUpdated, "w1"))
	if got := st.segments[len(st.segments)-1].state; got != string(domain.NodeIntegrated) {
		t.Fatalf("state = %s, want integrated", got)
	}
	if st.closed == 0 {
		t.Fatal("a final state must close the open segments")
	}
}

func TestChangesRequestedTransitionsToFixing(t *testing.T) {
	st := newFakeStore(domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"})
	pr := []domain.PRFacts{{URL: "pr1", TargetBranch: "feat/19", CI: domain.CIPassing}}
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"n1": sessionSnap(domain.StatusReviewPending, domain.ActivityIdle, func(s *Snapshot) {
		s.Facts.PRs = pr
		s.Facts.ReviewRunning = true
	})}}
	tr := newTracker(st, ff)
	tr.Handle(context.Background(), sessionEvent(cdc.EventReviewRunUpdated, "w1"))
	ff.snaps["n1"] = sessionSnap(domain.StatusChangesRequested, domain.ActivityActive, func(s *Snapshot) {
		s.Facts.PRs = pr
		s.Facts.ChangesRequested = true
	})
	tr.Handle(context.Background(), sessionEvent(cdc.EventReviewRunUpdated, "w1"))
	got := []string{st.segments[0].state, st.segments[1].state}
	if got[0] != string(domain.NodeInReview) || got[1] != string(domain.NodeFixing) {
		t.Fatalf("states = %v", got)
	}
}

func TestEventStormWritesOnce(t *testing.T) {
	st := newFakeStore(domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"n1": sessionSnap(domain.StatusWorking, domain.ActivityActive, nil)}}
	tr := newTracker(st, ff)
	for i := 0; i < 500; i++ {
		tr.Handle(context.Background(), sessionEvent(cdc.EventSessionUpdated, "w1"))
	}
	if st.changed != 1 || len(st.segments) != 1 {
		t.Fatalf("changed=%d segments=%d, want exactly one write", st.changed, len(st.segments))
	}
	if st.transitions != 1 {
		t.Fatalf("transitions=%d: unchanged fingerprints must short-circuit before the store", st.transitions)
	}
}

func TestFingerprintHasNoTimestamps(t *testing.T) {
	a := sessionSnap(domain.StatusWorking, domain.ActivityActive, nil)
	b := sessionSnap(domain.StatusWorking, domain.ActivityActive, nil)
	b.Session.UpdatedAt = t0.Add(time.Hour)
	b.Session.Activity.LastActivityAt = t0.Add(time.Hour)
	if fingerprint("working", a) != fingerprint("working", b) {
		t.Fatal("timestamps must not change the fingerprint")
	}
	if fingerprint("working", a) == fingerprint("fixing", a) {
		t.Fatal("state must change the fingerprint")
	}
}

func TestReconcileClosesSegmentsOfTerminatedSession(t *testing.T) {
	st := newFakeStore(domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"})
	term := sessionSnap(domain.StatusTerminated, domain.ActivityIdle, func(s *Snapshot) { s.Session.IsTerminated = true })
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"n1": term}}
	tr := newTracker(st, ff)
	if err := tr.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(st.segments) != 1 || st.segments[0].state != string(domain.NodeTerminated) || st.closed != 1 {
		t.Fatalf("segments=%+v closed=%d", st.segments, st.closed)
	}
	// A second reconcile after a restart writes nothing.
	if err := tr.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st.changed != 1 || st.closed != 1 {
		t.Fatalf("reconcile must only write on change: changed=%d closed=%d", st.changed, st.closed)
	}
}

func TestReconcileBindsExistingWorkerAndMarksDeletedWorkerTerminated(t *testing.T) {
	st := newFakeStore(
		domain.WorkflowNode{ID: "n1", SubIssueNumber: 41, Position: 0},
		domain.WorkflowNode{ID: "n2", SubIssueNumber: 42, Position: 1},
	)
	// n2 once ran a worker (a recorded working segment) whose session row is gone.
	st.segments = []seg{{node: "n2", kind: "worker", subject: "old", state: "working", at: t0}}
	ff := &fakeFacts{
		worker: map[int]domain.SessionID{41: "w1"},
		snaps:  map[domain.WorkflowNodeID]Snapshot{"n1": sessionSnap(domain.StatusWorking, domain.ActivityActive, nil)},
	}
	tr := newTracker(st, ff)
	if err := tr.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(st.binds) != 1 || st.binds[0] != "w1" {
		t.Fatalf("binds = %v", st.binds)
	}
	var n1, n2 string
	for _, s := range st.segments[1:] {
		switch s.node {
		case "n1":
			n1 = s.state
		case "n2":
			n2 = s.state
		}
	}
	if n1 != string(domain.NodeWorking) || n2 != string(domain.NodeTerminated) {
		t.Fatalf("n1=%q n2=%q", n1, n2)
	}
}

func TestStoppedSessionRecordsStoppedSegment(t *testing.T) {
	st := newFakeStore(domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"})
	stoppedAt := t0.Add(-10 * time.Minute)
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"n1": sessionSnap(domain.StatusIdle, domain.ActivityIdle, func(s *Snapshot) {
		s.Stopped, s.StoppedAt = true, stoppedAt
	})}}
	tr := newTracker(st, ff)
	tr.Handle(context.Background(), sessionEvent(cdc.EventSessionUpdated, "w1"))
	if len(st.segments) != 1 || st.segments[0].state != domain.SegmentStopped || !st.segments[0].at.Equal(stoppedAt) {
		t.Fatalf("segments = %+v", st.segments)
	}
	if st.closed != 0 {
		t.Fatal("a stopped node is not final")
	}
}

func TestReviewerLaneFollowsRunningReview(t *testing.T) {
	st := newFakeStore(domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"})
	pr := []domain.PRFacts{{URL: "pr1", TargetBranch: "feat/19", CI: domain.CIPassing}}
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"n1": sessionSnap(domain.StatusReviewPending, domain.ActivityIdle, func(s *Snapshot) {
		s.Facts.PRs = pr
		s.Facts.ReviewRunning = true
		s.Review = &domain.Review{ID: "rev1"}
	})}}
	tr := newTracker(st, ff)
	tr.Handle(context.Background(), sessionEvent(cdc.EventReviewRunCreated, "w1"))
	if len(st.reviewer) != 1 || st.reviewer[0] != domain.ReviewerReviewing {
		t.Fatalf("reviewer lane = %v", st.reviewer)
	}
}

func TestPlanFinishedWhenAllNodesIntegratedAndFinalPRMerged(t *testing.T) {
	st := newFakeStore(domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"})
	merged := sessionSnap(domain.StatusMerged, domain.ActivityIdle, func(s *Snapshot) {
		s.Facts.PRs = []domain.PRFacts{{URL: "pr1", TargetBranch: "feat/19", Merged: true}}
	})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"n1": merged}, finalPR: domain.PRFacts{URL: "final", Merged: true}, hasFinal: true}
	tr := newTracker(st, ff)
	tr.Handle(context.Background(), sessionEvent(cdc.EventPRUpdated, "w1"))
	if len(st.times) == 0 {
		t.Fatal("plan times not written")
	}
	last := st.times[len(st.times)-1]
	if last.finished == nil || last.status != domain.WorkflowPlanIntegrated || last.started == nil {
		t.Fatalf("times = %+v", last)
	}

	// A merged node while the final PR is still open leaves the plan running.
	st2 := newFakeStore(domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"})
	ff2 := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"n1": merged}, finalPR: domain.PRFacts{URL: "final"}, hasFinal: true}
	newTracker(st2, ff2).Handle(context.Background(), sessionEvent(cdc.EventPRUpdated, "w1"))
	for _, tm := range st2.times {
		if tm.finished != nil {
			t.Fatal("plan must not finish before the final PR merges")
		}
	}
}

func TestStartCoalescesAndStops(t *testing.T) {
	st := newFakeStore(domain.WorkflowNode{ID: "n1", WorkerSessionID: "w1"})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"n1": sessionSnap(domain.StatusWorking, domain.ActivityActive, nil)}}
	tr := newTracker(st, ff)
	b := cdc.NewBroadcaster()
	stop := tr.Start(context.Background(), b)
	for i := 0; i < 200; i++ {
		b.Publish(sessionEvent(cdc.EventSessionUpdated, "w1"))
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		st.mu.Lock()
		n := st.changed
		st.mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	stop()
	if b.SubscriberCount() != 0 {
		t.Fatal("stop must unsubscribe")
	}
	if st.changed != 1 {
		t.Fatalf("changed = %d", st.changed)
	}
}
