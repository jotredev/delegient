package domain

import (
	"sort"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/pkg/contract"
)

// WorkflowNodeState is the derived state of one plan node. It is computed from
// durable facts at read time and never stored as current status.
type WorkflowNodeState string

// Node states.
const (
	NodeWaitingDeps      WorkflowNodeState = "waiting_deps"
	NodeQueued           WorkflowNodeState = "queued"
	NodeWorking          WorkflowNodeState = "working"
	NodeWaitingCI        WorkflowNodeState = "waiting_ci"
	NodeInReview         WorkflowNodeState = "in_review"
	NodeFixing           WorkflowNodeState = "fixing"
	NodeWaitingHuman     WorkflowNodeState = "waiting_human"
	NodeReadyToIntegrate WorkflowNodeState = "ready_to_integrate"
	NodeIntegrated       WorkflowNodeState = "integrated"
	// NodeDone is a part that ended without a PR: its worker reported done.
	NodeDone       WorkflowNodeState = "done"
	NodeFailed     WorkflowNodeState = "failed"
	NodeTerminated WorkflowNodeState = "terminated"
)

// SegmentStopped is the time-segment state recorded while agents were stopped
// (full quit, unexpected exit, sleep or shutdown). It is shown on the timeline
// but excluded from every total.
const SegmentStopped = "stopped"

// Segment subject kinds.
const (
	SegmentSubjectWorker   = "worker"
	SegmentSubjectReviewer = "reviewer"
)

// Reviewer lane states.
const (
	ReviewerWaitingPR        = "waiting_pr"
	ReviewerReviewing        = "reviewing"
	ReviewerApproved         = "approved"
	ReviewerChangesRequested = "changes_requested"
)

// IsWork reports whether the worker agent is actively working in this state.
func (s WorkflowNodeState) IsWork() bool { return s == NodeWorking || s == NodeFixing }

// IsRework reports whether the work in this state is rework after feedback.
func (s WorkflowNodeState) IsRework() bool { return s == NodeFixing }

// IsWait reports whether this state is time spent waiting, not working.
func (s WorkflowNodeState) IsWait() bool {
	switch s {
	case NodeWaitingDeps, NodeQueued, NodeWaitingCI, NodeInReview, NodeWaitingHuman, NodeReadyToIntegrate:
		return true
	}
	return false
}

// IsFinal reports whether the node needs no further tracking.
func (s WorkflowNodeState) IsFinal() bool {
	return s == NodeIntegrated || s == NodeDone || s == NodeFailed || s == NodeTerminated
}

// NodeFacts are the durable facts DeriveNodeState reads.
type NodeFacts struct {
	Session *Session
	// PRs are every PR of the worker session; only those targeting IssueBranch
	// (sub-PRs) count for integration.
	PRs         []PRFacts
	IssueBranch string
	// DepsIntegrated is true when every dependency node is integrated.
	DepsIntegrated bool
	HasDeps        bool
	// ReviewRunning is true while a review run is queued, launching or running.
	ReviewRunning bool
	// ChangesRequested is true when the latest effective review asks for changes.
	ChangesRequested bool
	// UnresolvedHumanThreads is true while a person's review thread on the
	// sub-PR is open: merge-sub refuses it until then.
	UnresolvedHumanThreads bool
	// ChecksRan is true when at least one CI check actually ran on the sub-PR.
	ChecksRan bool
	// WorkerGone is true when the node ran a worker whose session row no longer
	// exists (deleted); the node keeps its history and reads as terminated.
	WorkerGone bool
	// ReportedDone is true when the worker's latest report says it finished.
	ReportedDone bool
}

// SubPR picks the PR that represents the node: the most recently updated open
// sub-PR wins, so a correction opened after the part was merged reopens the
// node; otherwise a merged one. Closed-unmerged PRs and PRs that do not target
// the issue branch are ignored.
func (f NodeFacts) SubPR() (PRFacts, bool) {
	var open, merged PRFacts
	hasOpen, hasMerged := false, false
	for _, pr := range f.PRs {
		if f.IssueBranch == "" || pr.TargetBranch != f.IssueBranch {
			continue
		}
		switch {
		case pr.Merged:
			if !hasMerged || pr.UpdatedAt.After(merged.UpdatedAt) {
				merged, hasMerged = pr, true
			}
		case !pr.Closed:
			if !hasOpen || pr.UpdatedAt.After(open.UpdatedAt) {
				open, hasOpen = pr, true
			}
		}
	}
	if hasOpen {
		return open, true
	}
	return merged, hasMerged
}

// finishedWithoutPR is true for a worker that reported done, never had a PR and
// is not working any more. Closing its session afterwards changes nothing.
func (f NodeFacts) finishedWithoutPR() bool {
	s := f.Session
	if !f.ReportedDone || len(f.PRs) > 0 || s == nil {
		return false
	}
	if s.IsTerminated || s.Status == StatusTerminated || s.Status == StatusExited {
		return true
	}
	return !s.atWork() && s.Status != StatusNeedsInput && !s.Activity.State.NeedsInput()
}

// atWork is true while a live session's agent, or a task it left running, works.
func (s *Session) atWork() bool {
	return s.Activity.State == ActivityActive || s.Status == StatusWorking ||
		s.DisplayStatus == contract.DisplayBackgroundTask
}

// DeriveNodeState derives a node's state. Precedence: integrated, done without a
// PR, terminated or
// failed, waiting_human, fixing, in_review, ready_to_integrate, waiting_ci,
// working, then queued or waiting_deps. A part needs no review to be ready: only
// a running or changes-requested one holds it.
func DeriveNodeState(f NodeFacts) WorkflowNodeState {
	pr, hasPR := f.SubPR()
	if hasPR && pr.Merged {
		return NodeIntegrated
	}
	if f.finishedWithoutPR() {
		return NodeDone
	}
	s := f.Session
	if s == nil {
		if f.WorkerGone {
			return NodeTerminated
		}
		if f.HasDeps && !f.DepsIntegrated {
			return NodeWaitingDeps
		}
		return NodeQueued
	}
	if s.IsTerminated || s.Status == StatusTerminated {
		return NodeTerminated
	}
	if s.Status == StatusExited {
		return NodeFailed
	}
	if s.Status == StatusNeedsInput || s.Activity.State.NeedsInput() {
		return NodeWaitingHuman
	}
	active := s.atWork()
	ciFailing := (hasPR && pr.CI == CIFailing) || s.Status == StatusCIFailed
	changes := f.ChangesRequested || s.Status == StatusChangesRequested || (hasPR && pr.Review == ReviewChangesRequest)
	if active && (ciFailing || changes) {
		return NodeFixing
	}
	if !hasPR || pr.Draft {
		return NodeWorking
	}
	if f.ReviewRunning {
		return NodeInReview
	}
	// Readiness reads only the sub-PR's own blockers, as merge-sub does: the
	// session status takes the worst of all the worker's PRs.
	blocked := f.ChangesRequested || pr.Review == ReviewChangesRequest || f.UnresolvedHumanThreads
	if !blocked && pr.CI == CIPassing && pr.Mergeability == MergeMergeable && f.ChecksRan {
		return NodeReadyToIntegrate
	}
	if pr.CI != CIPassing {
		return NodeWaitingCI
	}
	return NodeInReview
}

// DeriveReviewerState derives the reviewer lane state of a node.
func DeriveReviewerState(running bool, verdict ReviewVerdict) string {
	switch {
	case running:
		return ReviewerReviewing
	case verdict == VerdictApproved:
		return ReviewerApproved
	case verdict == VerdictChangesRequested:
		return ReviewerChangesRequested
	default:
		return ReviewerWaitingPR
	}
}

// WorkflowSegment is one stretch of time a subject spent in one state.
type WorkflowSegment struct {
	ID          int64
	PlanID      WorkflowPlanID
	NodeID      WorkflowNodeID
	SubjectKind string
	SubjectID   string
	State       string
	StartedAt   time.Time
	EndedAt     *time.Time
}

// Duration is the segment length at now, clamped to zero.
func (s WorkflowSegment) Duration(now time.Time) time.Duration {
	end := now
	if s.EndedAt != nil {
		end = *s.EndedAt
	}
	if end.Before(s.StartedAt) {
		return 0
	}
	return end.Sub(s.StartedAt)
}

// TimeAggregate is the counted time of a node or plan. Rework is included in
// WorkSeconds; stopped segments are in none of the fields.
type TimeAggregate struct {
	WorkSeconds    int64
	WaitSeconds    int64
	ReworkSeconds  int64
	ElapsedSeconds int64
}

func isWorkerSubject(kind string) bool { return kind == "" || kind == SegmentSubjectWorker }

// AggregateTime sums the worker segments of one node. Open segments count to
// now; stopped segments are excluded everywhere; reviewer segments are ignored
// because their time already sits inside the worker's waiting states.
func AggregateTime(segs []WorkflowSegment, now time.Time) TimeAggregate {
	var agg TimeAggregate
	for _, seg := range segs {
		if !isWorkerSubject(seg.SubjectKind) || seg.State == SegmentStopped {
			continue
		}
		secs := int64(seg.Duration(now) / time.Second)
		st := WorkflowNodeState(seg.State)
		switch {
		case st.IsWork():
			agg.WorkSeconds += secs
			agg.ElapsedSeconds += secs
			if st.IsRework() {
				agg.ReworkSeconds += secs
			}
		case st.IsWait():
			agg.WaitSeconds += secs
			agg.ElapsedSeconds += secs
		}
	}
	return agg
}

// AggregatePlanTime sums per-node work, waits and rework over every node and
// sets ElapsedSeconds to the wall time during which at least one node had a
// counted segment: stopped time and gaps contribute nothing.
func AggregatePlanTime(segs []WorkflowSegment, now time.Time) TimeAggregate {
	var agg TimeAggregate
	byNode := map[WorkflowNodeID][]WorkflowSegment{}
	type span struct{ from, to time.Time }
	var spans []span
	for _, seg := range segs {
		if !isWorkerSubject(seg.SubjectKind) || seg.State == SegmentStopped {
			continue
		}
		byNode[seg.NodeID] = append(byNode[seg.NodeID], seg)
		if d := seg.Duration(now); d > 0 {
			spans = append(spans, span{seg.StartedAt, seg.StartedAt.Add(d)})
		}
	}
	for _, list := range byNode {
		n := AggregateTime(list, now)
		agg.WorkSeconds += n.WorkSeconds
		agg.WaitSeconds += n.WaitSeconds
		agg.ReworkSeconds += n.ReworkSeconds
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].from.Before(spans[j].from) })
	var total time.Duration
	var cur span
	open := false
	for _, sp := range spans {
		switch {
		case !open:
			cur, open = sp, true
		case !sp.from.After(cur.to):
			if sp.to.After(cur.to) {
				cur.to = sp.to
			}
		default:
			total += cur.to.Sub(cur.from)
			cur = sp
		}
	}
	if open {
		total += cur.to.Sub(cur.from)
	}
	agg.ElapsedSeconds = int64(total / time.Second)
	return agg
}

// OverrunFactor is how many times the orchestrator's estimate a worker's real
// work time may reach before the node is flagged.
const OverrunFactor = 2.0

// Overrun reports whether work time has reached OverrunFactor times the
// estimate. A missing or zero estimate never overruns.
func Overrun(workSeconds int64, estimate *int64) bool {
	if estimate == nil || *estimate <= 0 {
		return false
	}
	return float64(workSeconds) >= OverrunFactor*float64(*estimate)
}
