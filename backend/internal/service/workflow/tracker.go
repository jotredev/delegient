package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/cdc"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Tracker keeps workflow nodes in step with the daemon's durable facts. It
// subscribes to the in-process CDC broadcaster, re-derives the affected node's
// state, and appends or closes time segments only when the node's fingerprint
// changed. It never emits events itself: the segment and fingerprint writes
// fire the change event through the table triggers.
type Tracker struct {
	store TrackerStore
	facts FactsReader
	clock func() time.Time
	log   *slog.Logger

	mu    sync.Mutex
	locks map[domain.WorkflowPlanID]*sync.Mutex
	// suspendedAt is set while the Mac sleeps: every started, unfinished worker
	// node reads as stopped from that moment. held maps workers the daemon is
	// about to resume after an unexpected exit to when they last did anything.
	suspendedAt *time.Time
	held        map[domain.SessionID]time.Time

	overflow atomic.Bool
}

// NewTracker returns a Tracker. clock defaults to time.Now.
func NewTracker(store TrackerStore, facts FactsReader, clock func() time.Time, log *slog.Logger) *Tracker {
	if clock == nil {
		clock = time.Now
	}
	if log == nil {
		log = slog.Default()
	}
	return &Tracker{store: store, facts: facts, clock: clock, log: log, locks: map[domain.WorkflowPlanID]*sync.Mutex{}, held: map[domain.SessionID]time.Time{}}
}

func (t *Tracker) planLock(id domain.WorkflowPlanID) *sync.Mutex {
	t.mu.Lock()
	defer t.mu.Unlock()
	l, ok := t.locks[id]
	if !ok {
		l = &sync.Mutex{}
		t.locks[id] = l
	}
	return l
}

// relevantEvent reports whether e can change a node's derived facts. Workflow
// plan events and other payload kinds (model catalog, ...) are ignored: the
// tracker's own writes must never retrigger it.
func relevantEvent(e cdc.Event) bool {
	switch e.Type {
	case cdc.EventSessionCreated, cdc.EventSessionUpdated, cdc.EventPRCreated, cdc.EventPRUpdated, cdc.EventPRCheckRecorded,
		cdc.EventPRSessionChanged, cdc.EventPRReviewThreadAdded, cdc.EventPRReviewThreadResolved,
		cdc.EventReviewRunCreated, cdc.EventReviewRunUpdated:
	default:
		return false
	}
	if e.SessionID == "" {
		return false
	}
	if len(e.Payload) > 0 {
		var probe struct {
			Kind string `json:"kind"`
		}
		if json.Unmarshal(e.Payload, &probe) == nil && probe.Kind != "" {
			return false
		}
	}
	return true
}

// Handle processes one change event.
func (t *Tracker) Handle(ctx context.Context, e cdc.Event) {
	if !relevantEvent(e) {
		return
	}
	if err := t.handle(ctx, e); err != nil {
		t.log.Warn("workflow tracker: handle event", "seq", e.Seq, "type", e.Type, "session", e.SessionID, "err", err)
	}
}

func (t *Tracker) handle(ctx context.Context, e cdc.Event) error {
	sessionID := domain.SessionID(e.SessionID)
	node, found, err := t.store.FindNodeByWorker(ctx, sessionID)
	if err != nil {
		return err
	}
	if !found {
		if e.Type != cdc.EventSessionCreated && e.Type != cdc.EventSessionUpdated {
			return nil
		}
		node, found, err = t.bindByIssue(ctx, sessionID)
		if err != nil || !found {
			return err
		}
	}
	plan, err := t.store.GetWorkflowPlan(ctx, node.PlanID)
	if err != nil {
		return err
	}
	return t.refreshNode(ctx, plan, node, false)
}

// bindByIssue links a freshly seen worker session to the node of its issue.
func (t *Tracker) bindByIssue(ctx context.Context, sessionID domain.SessionID) (domain.WorkflowNode, bool, error) {
	sess, ok, err := t.facts.Session(ctx, sessionID)
	if err != nil || !ok || sess.Kind != domain.KindWorker || sess.IssueID == "" {
		return domain.WorkflowNode{}, false, err
	}
	number, ok := domain.ParseIssueNumber(sess.IssueID)
	if !ok {
		return domain.WorkflowNode{}, false, nil
	}
	nodes, err := t.store.ListActiveNodesForProject(ctx, sess.ProjectID)
	if err != nil {
		return domain.WorkflowNode{}, false, err
	}
	for _, n := range nodes {
		if n.SubIssueNumber != number || !n.Kind.RunsWorker() || n.WorkerSessionID != "" {
			continue
		}
		bound, err := t.store.BindNodeWorker(ctx, n.ID, sessionID, t.clock())
		if err != nil {
			return domain.WorkflowNode{}, false, err
		}
		if !bound {
			continue
		}
		n.WorkerSessionID = sessionID
		return n, true, nil
	}
	return domain.WorkflowNode{}, false, nil
}

// fingerprint is a hash of the facts that can change a node's presentation. It
// holds no timestamps, so a streaming worker that changes nothing relevant
// produces the same value on every event.
func fingerprint(state string, snap Snapshot) string {
	var b strings.Builder
	b.WriteString(state)
	if snap.Session != nil {
		b.WriteString("|s:" + string(snap.Session.ID))
	}
	if pr, ok := snap.Facts.SubPR(); ok {
		fmt.Fprintf(&b, "|pr:%s,%t,%t,%t,%s,%s,%s,%s,%t", pr.URL, pr.Merged, pr.Closed, pr.Draft, pr.CI, pr.Mergeability, pr.Review, pr.HeadSHA, snap.Facts.ChecksRan)
	}
	if run, ok := snap.LatestRun(); ok {
		fmt.Fprintf(&b, "|run:%s,%s,%s", run.ID, run.Status, run.Verdict)
	}
	// Written only when true, so existing fingerprints stay as they are. It
	// makes the plan change event fire when the worker starts or stops.
	if snap.ActiveAfterIntegration() {
		b.WriteString("|active")
	}
	fmt.Fprintf(&b, "|deps:%t|rv:%t|cr:%t|gone:%t", snap.Facts.DepsIntegrated, snap.Facts.ReviewRunning, snap.Facts.ChangesRequested, snap.Facts.WorkerGone)
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:16])
}

// segmentState is the state recorded on the worker lane: stopped while agents
// are stopped, otherwise the derived node state.
func segmentState(snap Snapshot) string {
	if snap.Stopped {
		return domain.SegmentStopped
	}
	return string(snap.State())
}

func (t *Tracker) refreshNode(ctx context.Context, plan domain.WorkflowPlan, node domain.WorkflowNode, workerGone bool) error {
	if !node.Kind.RunsWorker() && node.WorkerSessionID == "" {
		return nil
	}
	lock := t.planLock(plan.ID)
	lock.Lock()
	defer lock.Unlock()

	snap, err := t.facts.Snapshot(ctx, node, plan, workerGone)
	if err != nil {
		return err
	}
	t.applyStoppedFacts(node, &snap)
	state := snap.State()
	segState := segmentState(snap)
	fp := fingerprint(segState, snap)
	if fp == node.Fingerprint {
		return nil
	}
	now := t.clock()
	at := now
	if snap.Stopped && !snap.StoppedAt.IsZero() && snap.StoppedAt.Before(now) {
		at = snap.StoppedAt
	}

	// Reviewer lane first: the worker transition stores the fingerprint, so a
	// failure here is retried on the next event.
	if snap.Review != nil {
		reviewerState := ""
		if snap.Facts.ReviewRunning && !state.IsFinal() {
			reviewerState = domain.ReviewerReviewing
		}
		if err := t.store.TransitionReviewerSegment(ctx, node.ID, snap.Review.ID, reviewerState, now); err != nil {
			return err
		}
	}
	subject := string(node.WorkerSessionID)
	changed, err := t.store.TransitionNodeSegment(ctx, node.ID, domain.SegmentSubjectWorker, subject, segState, at, fp)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	if state.IsFinal() && !snap.Stopped {
		if err := t.store.CloseOpenSegments(ctx, node.ID, now); err != nil {
			return err
		}
	}
	return t.syncPlan(ctx, plan, state)
}

// syncPlan sets the plan's start and finish times from its nodes.
func (t *Tracker) syncPlan(ctx context.Context, plan domain.WorkflowPlan, changedState domain.WorkflowNodeState) error {
	needStart := plan.StartedAt == nil && changedState != domain.NodeQueued && changedState != domain.NodeWaitingDeps
	if !needStart && changedState != domain.NodeIntegrated {
		return nil
	}
	fresh, err := t.store.GetWorkflowPlan(ctx, plan.ID)
	if err != nil {
		return err
	}
	if fresh.FinishedAt != nil {
		return nil
	}
	started := fresh.StartedAt
	now := t.clock()
	if started == nil && needStart {
		started = &now
	}
	var finished *time.Time
	status := fresh.Status
	if changedState == domain.NodeIntegrated && t.allWorkersIntegrated(ctx, fresh) {
		if pr, ok, err := t.facts.FinalPR(ctx, fresh); err != nil {
			return err
		} else if ok && pr.Merged {
			finished = &now
			status = domain.WorkflowPlanIntegrated
		}
	}
	if started == fresh.StartedAt && finished == nil {
		return nil
	}
	return t.store.SetWorkflowPlanTimes(ctx, fresh.ID, started, finished, status, now)
}

func (t *Tracker) allWorkersIntegrated(ctx context.Context, plan domain.WorkflowPlan) bool {
	workers := 0
	for _, n := range plan.Nodes {
		if !n.Kind.RunsWorker() {
			continue
		}
		workers++
		snap, err := t.facts.Snapshot(ctx, n, plan, false)
		if err != nil || snap.State() != domain.NodeIntegrated {
			return false
		}
	}
	return workers > 0
}

// Reconcile re-derives every active node once, binds workers that already exist
// for nodes without one, and writes only when a node's fingerprint changed. It
// runs at daemon start and after the event queue overflowed.
func (t *Tracker) Reconcile(ctx context.Context) error {
	plans, err := t.store.ListActiveWorkflowPlans(ctx)
	if err != nil {
		return err
	}
	for _, plan := range plans {
		if err := t.ReconcilePlan(ctx, plan.ID); err != nil {
			t.log.Warn("workflow tracker: reconcile plan", "plan", plan.ID, "err", err)
		}
	}
	return nil
}

// ReconcilePlan re-derives every node of one plan.
func (t *Tracker) ReconcilePlan(ctx context.Context, planID domain.WorkflowPlanID) error {
	plan, err := t.store.GetWorkflowPlan(ctx, planID)
	if err != nil {
		return err
	}
	segments, err := t.store.ListWorkflowSegments(ctx, plan.ID)
	if err != nil {
		return err
	}
	ran := map[domain.WorkflowNodeID]bool{}
	for _, seg := range segments {
		if seg.SubjectKind == domain.SegmentSubjectWorker && seg.State != string(domain.NodeQueued) && seg.State != string(domain.NodeWaitingDeps) {
			ran[seg.NodeID] = true
		}
	}
	for _, node := range plan.Nodes {
		if node.Kind.RunsWorker() && node.WorkerSessionID == "" {
			if id, ok, err := t.facts.FindWorkerByIssue(ctx, plan.ProjectID, plan.OrchestratorSessionID, node.SubIssueNumber); err != nil {
				return err
			} else if ok {
				if bound, err := t.store.BindNodeWorker(ctx, node.ID, id, t.clock()); err != nil {
					return err
				} else if bound {
					node.WorkerSessionID = id
				}
			}
		}
		gone := node.WorkerSessionID == "" && ran[node.ID]
		if err := t.refreshNode(ctx, plan, node, gone); err != nil {
			return fmt.Errorf("node %d: %w", node.SubIssueNumber, err)
		}
	}
	return nil
}

// Start subscribes to the broadcaster and processes events on one goroutine.
// Events for the same session that arrive together collapse into one pass. If
// the queue overflows, a full Reconcile runs instead of losing state. stop
// unsubscribes and waits for the worker to exit.
func (t *Tracker) Start(ctx context.Context, sub interface {
	Subscribe(func(cdc.Event)) func()
}) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	queue := make(chan cdc.Event, 1024)
	unsubscribe := sub.Subscribe(func(e cdc.Event) {
		if !relevantEvent(e) {
			return
		}
		select {
		case queue <- e:
		default:
			t.overflow.Store(true)
		}
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case first := <-queue:
				batch := map[string]cdc.Event{}
				add := func(e cdc.Event) {
					// One pass per session; a session event outranks the rest
					// because only it can bind a worker to its node.
					prev, ok := batch[e.SessionID]
					if !ok || (prev.Type != cdc.EventSessionCreated && prev.Type != cdc.EventSessionUpdated) {
						batch[e.SessionID] = e
					}
				}
				add(first)
			drain:
				for len(batch) < 256 {
					select {
					case e := <-queue:
						add(e)
					default:
						break drain
					}
				}
				for _, e := range batch {
					t.Handle(ctx, e)
				}
			}
			if t.overflow.Swap(false) {
				if err := t.Reconcile(ctx); err != nil {
					t.log.Warn("workflow tracker: reconcile after overflow", "err", err)
				}
			}
		}
	}()
	return func() {
		unsubscribe()
		cancel()
		<-done
	}
}

// applyStoppedFacts marks the snapshot stopped when the Mac sleeps or the worker
// is held for a crash resume, so those gaps are recorded as stopped time.
func (t *Tracker) applyStoppedFacts(node domain.WorkflowNode, snap *Snapshot) {
	if node.WorkerSessionID == "" || snap.Session == nil {
		return
	}
	t.mu.Lock()
	at, held := t.held[node.WorkerSessionID]
	if !held && t.suspendedAt != nil && !snap.State().IsFinal() {
		at, held = *t.suspendedAt, true
	}
	t.mu.Unlock()
	if !held {
		return
	}
	snap.Stopped, snap.StoppedAt = true, at
	if snap.Session.Status == domain.StatusExited {
		// The agent is gone but about to be resumed: keep the node's state
		// instead of reading the exit as a failure.
		cp := *snap.Session
		cp.Status = domain.StatusIdle
		cp.Activity.State = domain.ActivityIdle
		snap.Session, snap.Facts.Session = &cp, &cp
	}
}

// Suspend records that the Mac went to sleep at at: from then on every started,
// unfinished worker node is stopped, so the sleep counts as no worked time. A
// second Suspend while suspended changes nothing.
func (t *Tracker) Suspend(ctx context.Context, at time.Time) error {
	t.mu.Lock()
	if t.suspendedAt != nil {
		t.mu.Unlock()
		return nil
	}
	if now := t.clock(); at.IsZero() || at.After(now) {
		at = now
	}
	t.suspendedAt = &at
	t.mu.Unlock()
	return t.Reconcile(ctx)
}

// Resume ends the sleep: nodes go back to their derived state from now on.
func (t *Tracker) Resume(ctx context.Context) error {
	t.mu.Lock()
	t.suspendedAt = nil
	t.mu.Unlock()
	return t.Reconcile(ctx)
}

// HoldWorkingWorkers runs at daemon start, before sessions are reconciled. It
// returns the workers of active plans that were working (after an unexpected
// exit their agent is gone) and holds them as stopped from their last activity,
// so the gap is recorded as stopped time rather than a failure. Release them
// with ReleaseHeld once the resume attempt is over.
func (t *Tracker) HoldWorkingWorkers(ctx context.Context) ([]domain.SessionID, error) {
	plans, err := t.store.ListActiveWorkflowPlans(ctx)
	if err != nil {
		return nil, err
	}
	var ids []domain.SessionID
	for _, plan := range plans {
		for _, node := range plan.Nodes {
			if !node.Kind.RunsWorker() || node.WorkerSessionID == "" {
				continue
			}
			sess, found, err := t.facts.Session(ctx, node.WorkerSessionID)
			if err != nil {
				return nil, err
			}
			if !found || sess.IsTerminated || sess.Activity.State != domain.ActivityActive {
				continue
			}
			since := sess.Activity.LastActivityAt
			if since.IsZero() {
				since = sess.UpdatedAt
			}
			t.mu.Lock()
			t.held[node.WorkerSessionID] = since
			t.mu.Unlock()
			ids = append(ids, node.WorkerSessionID)
		}
	}
	return ids, nil
}

// ReleaseHeld stops holding workers and re-derives their nodes, so a resumed
// worker is working again from now and one that stayed down reads as failed.
func (t *Tracker) ReleaseHeld(ctx context.Context, ids []domain.SessionID) {
	t.mu.Lock()
	for _, id := range ids {
		delete(t.held, id)
	}
	t.mu.Unlock()
	for _, id := range ids {
		node, found, err := t.store.FindNodeByWorker(ctx, id)
		if err != nil || !found {
			continue
		}
		plan, err := t.store.GetWorkflowPlan(ctx, node.PlanID)
		if err != nil {
			continue
		}
		if err := t.refreshNode(ctx, plan, node, false); err != nil {
			t.log.Warn("workflow tracker: refresh released worker", "session", id, "err", err)
		}
	}
}
