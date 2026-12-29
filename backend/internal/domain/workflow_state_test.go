package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/pkg/contract"
)

func wfSession(status SessionStatus, act ActivityState) *Session {
	s := &Session{Status: status}
	s.Activity.State = act
	return s
}

func TestDeriveNodeState(t *testing.T) {
	const issueBranch = "feat/19"
	subPR := func(mod func(*PRFacts)) []PRFacts {
		pr := PRFacts{TargetBranch: issueBranch, CI: CIPending}
		mod(&pr)
		return []PRFacts{pr}
	}
	term := wfSession(StatusWorking, ActivityActive)
	term.IsTerminated = true
	cases := []struct {
		name  string
		facts NodeFacts
		want  WorkflowNodeState
	}{
		{"no session deps pending", NodeFacts{HasDeps: true}, NodeWaitingDeps},
		{"no session deps ok", NodeFacts{HasDeps: true, DepsIntegrated: true}, NodeQueued},
		{"no session no deps", NodeFacts{}, NodeQueued},
		{"worker deleted", NodeFacts{WorkerGone: true}, NodeTerminated},
		{"working no PR", NodeFacts{Session: wfSession(StatusWorking, ActivityActive)}, NodeWorking},
		{"PR open ci pending", NodeFacts{Session: wfSession(StatusPROpen, ActivityIdle), IssueBranch: issueBranch, PRs: subPR(func(*PRFacts) {})}, NodeWaitingCI},
		{"ci failed and active", NodeFacts{Session: wfSession(StatusCIFailed, ActivityActive), IssueBranch: issueBranch, PRs: subPR(func(p *PRFacts) { p.CI = CIFailing })}, NodeFixing},
		{"changes requested and active", NodeFacts{Session: wfSession(StatusChangesRequested, ActivityActive), IssueBranch: issueBranch, ChangesRequested: true, PRs: subPR(func(p *PRFacts) { p.CI = CIPassing })}, NodeFixing},
		{"review running", NodeFacts{Session: wfSession(StatusReviewPending, ActivityIdle), IssueBranch: issueBranch, ReviewRunning: true, PRs: subPR(func(p *PRFacts) { p.CI = CIPassing })}, NodeInReview},
		{"needs input", NodeFacts{Session: wfSession(StatusNeedsInput, ActivityWaitingInput)}, NodeWaitingHuman},
		{"ready to integrate", NodeFacts{Session: wfSession(StatusApproved, ActivityIdle), IssueBranch: issueBranch, ChecksRan: true, PRs: subPR(func(p *PRFacts) {
			p.CI, p.Review, p.Mergeability = CIPassing, ReviewApproved, MergeMergeable
		})}, NodeReadyToIntegrate},
		{"approved but no checks ran", NodeFacts{Session: wfSession(StatusApproved, ActivityIdle), IssueBranch: issueBranch, PRs: subPR(func(p *PRFacts) {
			p.CI, p.Review, p.Mergeability = CIPassing, ReviewApproved, MergeMergeable
		})}, NodeInReview},
		{"CI passed and mergeable needs no review", NodeFacts{Session: wfSession(StatusPROpen, ActivityIdle), IssueBranch: issueBranch, ChecksRan: true, PRs: subPR(func(p *PRFacts) {
			p.CI, p.Mergeability = CIPassing, MergeMergeable
		})}, NodeReadyToIntegrate},
		{"changes requested blocks integration", NodeFacts{Session: wfSession(StatusChangesRequested, ActivityIdle), IssueBranch: issueBranch, ChecksRan: true, ChangesRequested: true, PRs: subPR(func(p *PRFacts) {
			p.CI, p.Mergeability = CIPassing, MergeMergeable
		})}, NodeInReview},
		{"changes requested on another PR do not hold a ready part", NodeFacts{Session: wfSession(StatusChangesRequested, ActivityIdle), IssueBranch: issueBranch, ChecksRan: true, PRs: subPR(func(p *PRFacts) {
			p.CI, p.Review, p.Mergeability = CIPassing, ReviewApproved, MergeMergeable
		})}, NodeReadyToIntegrate},
		{"changes requested on the sub-PR itself hold it", NodeFacts{Session: wfSession(StatusChangesRequested, ActivityIdle), IssueBranch: issueBranch, ChecksRan: true, PRs: subPR(func(p *PRFacts) {
			p.CI, p.Review, p.Mergeability = CIPassing, ReviewChangesRequest, MergeMergeable
		})}, NodeInReview},
		{"correction PR reopens a merged part", NodeFacts{Session: wfSession(StatusPROpen, ActivityIdle), IssueBranch: issueBranch, PRs: []PRFacts{
			{URL: "first", TargetBranch: issueBranch, Merged: true}, {URL: "fix", TargetBranch: issueBranch, CI: CIPending}}}, NodeWaitingCI},
		{"merged correction is integrated again", NodeFacts{Session: wfSession(StatusMerged, ActivityIdle), IssueBranch: issueBranch, PRs: []PRFacts{
			{URL: "first", TargetBranch: issueBranch, Merged: true}, {URL: "fix", TargetBranch: issueBranch, Merged: true}}}, NodeIntegrated},
		{"abandoned correction leaves the part integrated", NodeFacts{Session: wfSession(StatusMerged, ActivityIdle), IssueBranch: issueBranch, PRs: []PRFacts{
			{URL: "first", TargetBranch: issueBranch, Merged: true}, {URL: "fix", TargetBranch: issueBranch, Closed: true}}}, NodeIntegrated},
		{"merged into issue branch", NodeFacts{Session: wfSession(StatusMerged, ActivityIdle), IssueBranch: issueBranch, PRs: subPR(func(p *PRFacts) { p.Merged = true })}, NodeIntegrated},
		{"merged into another branch", NodeFacts{Session: wfSession(StatusMerged, ActivityIdle), IssueBranch: issueBranch, PRs: []PRFacts{{TargetBranch: "main", Merged: true}}}, NodeWorking},
		{"terminated", NodeFacts{Session: term}, NodeTerminated},
		{"exited", NodeFacts{Session: wfSession(StatusExited, ActivityExited)}, NodeFailed},
		{"terminated after merge is integrated", NodeFacts{Session: term, IssueBranch: issueBranch, PRs: subPR(func(p *PRFacts) { p.Merged = true })}, NodeIntegrated},
		{"reported done without a PR", NodeFacts{Session: wfSession(StatusIdle, ActivityIdle), IssueBranch: issueBranch, ReportedDone: true}, NodeDone},
		{"reported done then session terminated", NodeFacts{Session: term, IssueBranch: issueBranch, ReportedDone: true}, NodeDone},
		{"reported done then agent exited", NodeFacts{Session: wfSession(StatusExited, ActivityExited), IssueBranch: issueBranch, ReportedDone: true}, NodeDone},
		{"reported done but still working", NodeFacts{Session: wfSession(StatusWorking, ActivityActive), IssueBranch: issueBranch, ReportedDone: true}, NodeWorking},
		{"reported done but waiting on a background task", NodeFacts{Session: &Session{Status: StatusIdle, DisplayStatus: contract.DisplayBackgroundTask}, ReportedDone: true}, NodeWorking},
		{"reported done but asking the person", NodeFacts{Session: wfSession(StatusNeedsInput, ActivityWaitingInput), ReportedDone: true}, NodeWaitingHuman},
		{"reported done with a PR is not done", NodeFacts{Session: wfSession(StatusPROpen, ActivityIdle), IssueBranch: issueBranch, ReportedDone: true, PRs: subPR(func(*PRFacts) {})}, NodeWaitingCI},
		{"reported done with a PR elsewhere is not done", NodeFacts{Session: wfSession(StatusPROpen, ActivityIdle), IssueBranch: issueBranch, ReportedDone: true, PRs: []PRFacts{{TargetBranch: "main"}}}, NodeWorking},
		{"closed without reporting stays terminated", NodeFacts{Session: term, IssueBranch: issueBranch}, NodeTerminated},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DeriveNodeState(tc.facts); got != tc.want {
				t.Fatalf("state = %q, want %q", got, tc.want)
			}
		})
	}
}

func seg(state string, startSec int, endSec *int) WorkflowSegment {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := WorkflowSegment{NodeID: "n1", SubjectKind: SegmentSubjectWorker, State: state, StartedAt: base.Add(time.Duration(startSec) * time.Second)}
	if endSec != nil {
		e := base.Add(time.Duration(*endSec) * time.Second)
		s.EndedAt = &e
	}
	return s
}

func ip(v int) *int { return &v }

func TestAggregateTime(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(500 * time.Second)
	got := AggregateTime([]WorkflowSegment{
		seg("queued", 0, ip(10)),
		seg("working", 10, ip(110)),
		seg("waiting_ci", 110, ip(150)),
		seg("fixing", 150, ip(200)),
		seg("in_review", 200, nil),
	}, now)
	want := TimeAggregate{WorkSeconds: 150, WaitSeconds: 10 + 40 + 300, ReworkSeconds: 50, ElapsedSeconds: 500}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
	clamped := AggregateTime([]WorkflowSegment{seg("working", 100, ip(50))}, now)
	if clamped != (TimeAggregate{}) {
		t.Fatalf("backwards segment must clamp to 0, got %+v", clamped)
	}
}

func TestStoppedSegmentExcludedFromTotals(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(1000 * time.Second)
	segs := []WorkflowSegment{
		seg("working", 0, ip(100)),
		seg(SegmentStopped, 100, ip(700)),
		seg("working", 700, ip(800)),
		seg("in_review", 800, nil),
	}
	node := AggregateTime(segs, now)
	if node.WorkSeconds != 200 || node.WaitSeconds != 200 || node.ElapsedSeconds != 400 {
		t.Fatalf("node = %+v", node)
	}
	plan := AggregatePlanTime(segs, now)
	if plan.ElapsedSeconds != 400 || plan.WorkSeconds != 200 {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestPlannedRestartKeepsCounting(t *testing.T) {
	// A planned update replaces the daemon while agents keep running: the tracker
	// records no stopped segment, so one continuous working segment counts fully.
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(900 * time.Second)
	got := AggregateTime([]WorkflowSegment{seg("working", 0, nil)}, now)
	if got.WorkSeconds != 900 || got.ElapsedSeconds != 900 {
		t.Fatalf("got %+v", got)
	}
}

func TestAggregatePlanTimeParallel(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(100 * time.Second)
	a := seg("working", 0, ip(100))
	b := seg("working", 0, ip(100))
	b.NodeID = "n2"
	got := AggregatePlanTime([]WorkflowSegment{a, b}, now)
	if got.WorkSeconds != 200 || got.ElapsedSeconds != 100 {
		t.Fatalf("got %+v", got)
	}
}

func TestOverrun(t *testing.T) {
	est := int64(60)
	if Overrun(119, &est) {
		t.Fatal("119s of a 60s estimate is below 2x")
	}
	if !Overrun(120, &est) {
		t.Fatal("120s reaches 2x of 60s")
	}
	if Overrun(1000, nil) {
		t.Fatal("nil estimate never overruns")
	}
	zero := int64(0)
	if Overrun(1000, &zero) {
		t.Fatal("zero estimate never overruns")
	}
}

func TestParseIssueNumber(t *testing.T) {
	for in, want := range map[IssueID]int{"41": 41, "#41": 41, "https://github.com/o/r/issues/41": 41} {
		if got, ok := ParseIssueNumber(in); !ok || got != want {
			t.Fatalf("%q = %d,%v", in, got, ok)
		}
	}
	for _, in := range []IssueID{"", "abc", "#", "0"} {
		if _, ok := ParseIssueNumber(in); ok {
			t.Fatalf("%q should not parse", in)
		}
	}
}

func TestValidateWorkflowPlanInput(t *testing.T) {
	node := func(n int, deps ...int) WorkflowNodeInput {
		return WorkflowNodeInput{Kind: WorkflowNodeWorker, SubIssueNumber: n, DependsOn: deps}
	}
	neg := int64(-1)
	cases := map[string]WorkflowPlanInput{
		"cycle":            {Nodes: []WorkflowNodeInput{node(1, 2), node(2, 1)}},
		"self":             {Nodes: []WorkflowNodeInput{node(1, 1)}},
		"unknown dep":      {Nodes: []WorkflowNodeInput{node(1, 9)}},
		"duplicate":        {Nodes: []WorkflowNodeInput{node(1), node(1)}},
		"bad kind":         {Nodes: []WorkflowNodeInput{{Kind: "x", SubIssueNumber: 1}}},
		"negative est":     {Nodes: []WorkflowNodeInput{{Kind: WorkflowNodeWorker, SubIssueNumber: 1, EstimateSeconds: &neg}}},
		"two sync":         {Nodes: []WorkflowNodeInput{{Kind: WorkflowNodeSync, SubIssueNumber: 1}, {Kind: WorkflowNodeSync, SubIssueNumber: 2}}},
		"long cycle":       {Nodes: []WorkflowNodeInput{node(1, 3), node(2, 1), node(3, 2)}},
		"negative plan es": {EstimateSeconds: &neg, Nodes: []WorkflowNodeInput{node(1)}},
	}
	for name, in := range cases {
		in.ProjectID, in.IssueNumber = "p", 7
		if err := ValidateWorkflowPlanInput(in); !errors.Is(err, ErrWorkflowPlanInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	ok := WorkflowPlanInput{ProjectID: "p", IssueNumber: 7, Nodes: []WorkflowNodeInput{node(1), node(2, 1), node(3, 1, 2)}}
	if err := ValidateWorkflowPlanInput(ok); err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
}
