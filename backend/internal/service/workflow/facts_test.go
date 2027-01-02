package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

type srcFake struct {
	sessions    map[domain.SessionID]domain.Session
	prs         map[domain.SessionID][]domain.PRFacts
	checks      map[string][]domain.PullRequestCheck
	review      map[domain.SessionID]domain.Review
	runs        map[domain.SessionID][]domain.ReviewRun
	records     []domain.SessionRecord
	reports     map[domain.SessionID]domain.ReportState
	reportReads int
	stored      map[string]domain.PullRequest
}

func (s *srcFake) LatestReportState(_ context.Context, id domain.SessionID) (domain.ReportState, bool, error) {
	s.reportReads++
	state, ok := s.reports[id]
	return state, ok, nil
}
func (s *srcFake) GetPR(_ context.Context, url string) (domain.PullRequest, bool, error) {
	v, ok := s.stored[url]
	return v, ok, nil
}

func (s *srcFake) GetSession(_ context.Context, id domain.SessionID) (domain.Session, bool, error) {
	v, ok := s.sessions[id]
	return v, ok, nil
}
func (s *srcFake) ListSessions(context.Context, domain.ProjectID) ([]domain.SessionRecord, error) {
	return s.records, nil
}
func (s *srcFake) ListPRFactsForSession(_ context.Context, id domain.SessionID) ([]domain.PRFacts, error) {
	return s.prs[id], nil
}
func (s *srcFake) ListChecks(_ context.Context, url string) ([]domain.PullRequestCheck, error) {
	return s.checks[url], nil
}
func (s *srcFake) GetReviewBySession(_ context.Context, id domain.SessionID) (domain.Review, bool, error) {
	v, ok := s.review[id]
	return v, ok, nil
}
func (s *srcFake) ListReviewRunsBySession(_ context.Context, id domain.SessionID) ([]domain.ReviewRun, error) {
	return s.runs[id], nil
}

func workerSession(id domain.SessionID, status domain.SessionStatus) domain.Session {
	s := domain.Session{Status: status}
	s.ID, s.Kind = id, domain.KindWorker
	return s
}

func TestSnapshotDependenciesAndStaleChangesRequest(t *testing.T) {
	plan := domain.WorkflowPlan{IssueBranch: "feat/19", Nodes: []domain.WorkflowNode{
		{ID: "a", WorkerSessionID: "wa"},
		{ID: "b", WorkerSessionID: "wb", DependsOn: []domain.WorkflowNodeID{"a"}},
	}}
	src := &srcFake{
		sessions: map[domain.SessionID]domain.Session{"wa": workerSession("wa", domain.StatusMerged), "wb": workerSession("wb", domain.StatusReviewPending)},
		prs: map[domain.SessionID][]domain.PRFacts{
			"wa": {{URL: "pa", TargetBranch: "feat/19", Merged: true}},
			"wb": {{URL: "pb", TargetBranch: "feat/19", HeadSHA: "new", CI: domain.CIPassing}},
		},
		checks: map[string][]domain.PullRequestCheck{"pb": {{Name: "ci"}}},
		review: map[domain.SessionID]domain.Review{"wb": {ID: "rev"}},
		runs: map[domain.SessionID][]domain.ReviewRun{"wb": {
			{ID: "r2", ReviewID: "rev", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictChangesRequested, TargetSHA: "old"},
			{ID: "r1", ReviewID: "other-reviewer", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictApproved, TargetSHA: "older"},
		}},
	}
	snap, err := NewSnapshotReader(src).Snapshot(context.Background(), plan.Nodes[1], plan, false)
	if err != nil {
		t.Fatal(err)
	}
	if !snap.Facts.DepsIntegrated || !snap.Facts.ChecksRan {
		t.Fatalf("facts = %+v", snap.Facts)
	}
	if snap.Facts.ChangesRequested {
		t.Fatal("a changes request on an older commit is stale until the next review")
	}
	// The earlier reviewer agent's run stays in the node's history.
	if snap.Facts.ReviewRunning || len(snap.Runs) != 2 {
		t.Fatalf("every reviewer's runs count: running=%v runs=%d", snap.Facts.ReviewRunning, len(snap.Runs))
	}
	if got := snap.State(); got != domain.NodeInReview {
		t.Fatalf("state = %s", got)
	}
	// Dependency not merged yet.
	src.prs["wa"] = []domain.PRFacts{{URL: "pa", TargetBranch: "main", Merged: true}}
	snap, _ = NewSnapshotReader(src).Snapshot(context.Background(), plan.Nodes[1], plan, false)
	if snap.Facts.DepsIntegrated {
		t.Fatal("a merge into another branch is not integration")
	}
}

func TestSnapshotStoppedKeepsDerivedState(t *testing.T) {
	released := workerSession("w1", domain.StatusExited)
	released.Activity.State = domain.ActivityExited
	released.Activity.LastActivityAt = t0
	released.Metadata.RuntimeLaunchID = "L1"
	released.Metadata.RuntimeReleasedLaunchID = "L1"
	src := &srcFake{sessions: map[domain.SessionID]domain.Session{"w1": released}}
	node := domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"}
	snap, err := NewSnapshotReader(src).Snapshot(context.Background(), node, domain.WorkflowPlan{IssueBranch: "feat/19"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !snap.Stopped || !snap.StoppedAt.Equal(t0) {
		t.Fatalf("stopped = %v at %v", snap.Stopped, snap.StoppedAt)
	}
	if got := snap.State(); got != domain.NodeWorking {
		t.Fatalf("a stopped agent must not read as failed, got %s", got)
	}
	// A crash (exited without a release) is a failure.
	crashed := workerSession("w1", domain.StatusExited)
	crashed.Activity.State = domain.ActivityExited
	src.sessions["w1"] = crashed
	snap, _ = NewSnapshotReader(src).Snapshot(context.Background(), node, domain.WorkflowPlan{IssueBranch: "feat/19"}, false)
	if snap.Stopped || snap.State() != domain.NodeFailed {
		t.Fatalf("crash: stopped=%v state=%s", snap.Stopped, snap.State())
	}
}

func TestSnapshotDeletedWorkerRowIsTerminated(t *testing.T) {
	src := &srcFake{sessions: map[domain.SessionID]domain.Session{}}
	node := domain.WorkflowNode{ID: "a", WorkerSessionID: "gone"}
	snap, err := NewSnapshotReader(src).Snapshot(context.Background(), node, domain.WorkflowPlan{}, false)
	if err != nil || snap.State() != domain.NodeTerminated {
		t.Fatalf("state = %s err=%v", snap.State(), err)
	}
}

func TestFindWorkerByIssuePrefersNewestLiveWorker(t *testing.T) {
	rec := func(id string, issue domain.IssueID, term bool, age time.Duration) domain.SessionRecord {
		return domain.SessionRecord{ID: domain.SessionID(id), Kind: domain.KindWorker, IssueID: issue, IsTerminated: term, CreatedAt: t0.Add(age)}
	}
	src := &srcFake{records: []domain.SessionRecord{
		rec("old", "#41", false, 0), rec("new", "https://github.com/o/r/issues/41", false, time.Hour),
		rec("dead", "41", true, 2*time.Hour), rec("other", "#42", false, 3*time.Hour),
	}}
	id, ok, err := NewSnapshotReader(src).FindWorkerByIssue(context.Background(), "p1", "", 41)
	if err != nil || !ok || id != "new" {
		t.Fatalf("got %q %v %v", id, ok, err)
	}
	if _, ok, _ := NewSnapshotReader(src).FindWorkerByIssue(context.Background(), "p1", "", 99); ok {
		t.Fatal("no worker for issue 99")
	}
}

func TestCorrectionPRReopensItsPartWithoutBlockingDependents(t *testing.T) {
	plan := domain.WorkflowPlan{IssueBranch: "feat/19", Status: domain.WorkflowPlanRunning, Nodes: []domain.WorkflowNode{
		{ID: "a", SubIssueNumber: 20, WorkerSessionID: "wa"},
		{ID: "b", SubIssueNumber: 21, WorkerSessionID: "wb", DependsOn: []domain.WorkflowNodeID{"a"}},
	}}
	src := &srcFake{
		sessions: map[domain.SessionID]domain.Session{"wa": workerSession("wa", domain.StatusPROpen), "wb": workerSession("wb", domain.StatusPROpen)},
		prs: map[domain.SessionID][]domain.PRFacts{"wa": {
			{URL: "pa", TargetBranch: "feat/19", Merged: true},
			{URL: "pa-fix", TargetBranch: "feat/19", CI: domain.CIPending},
		}},
	}
	reader := NewSnapshotReader(src)
	part, err := reader.Snapshot(context.Background(), plan.Nodes[0], plan, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := part.State(); got != domain.NodeWaitingCI {
		t.Fatalf("corrected part = %s, want waiting_ci", got)
	}
	dependent, err := reader.Snapshot(context.Background(), plan.Nodes[1], plan, false)
	if err != nil {
		t.Fatal(err)
	}
	if !dependent.Facts.DepsIntegrated {
		t.Fatal("a correction PR must not undo the dependency")
	}
	waiting, _, err := reader.WaitingOn(context.Background(), []domain.WorkflowPlan{plan}, 21)
	if err != nil || len(waiting) != 0 {
		t.Fatalf("waiting on = %v, err = %v", waiting, err)
	}
}

// After the reviewer agent changes, the newest review row has no verdict yet.
// The rounds the previous agent gave must stay on the node (issue #107).
func TestSnapshotKeepsRoundsWhenTheReviewerAgentChanges(t *testing.T) {
	src := &srcFake{
		sessions: map[domain.SessionID]domain.Session{"w1": workerSession("w1", domain.StatusReviewPending)},
		review:   map[domain.SessionID]domain.Review{"w1": {ID: "rev-codex", Harness: "codex"}},
		runs: map[domain.SessionID][]domain.ReviewRun{"w1": {
			{ID: "r3", ReviewID: "rev-codex", Status: domain.ReviewRunRunning, CreatedAt: t0.Add(2 * time.Hour)},
			{ID: "r2", ReviewID: "rev-claude", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictApproved, CreatedAt: t0.Add(time.Hour)},
			{ID: "r1", ReviewID: "rev-claude", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictChangesRequested, CreatedAt: t0},
		}},
	}
	node := domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"}
	snap, err := NewSnapshotReader(src).Snapshot(context.Background(), node, domain.WorkflowPlan{IssueBranch: "feat/19"}, false)
	if err != nil {
		t.Fatal(err)
	}
	rounds := domain.OrderReviewRounds(snap.Runs)
	if len(rounds) != 2 || rounds[0].ID != "r1" || rounds[1].ID != "r2" || !snap.Facts.ReviewRunning {
		t.Fatalf("rounds = %+v running=%v", rounds, snap.Facts.ReviewRunning)
	}
}

func TestFindWorkerByIssuePrefersThePlanOwnersWorker(t *testing.T) {
	orch := func(id domain.SessionID, ended bool) domain.SessionRecord {
		return domain.SessionRecord{ID: id, Kind: domain.KindOrchestrator, IsTerminated: ended}
	}
	worker := func(id, owner domain.SessionID, age time.Duration) domain.SessionRecord {
		return domain.SessionRecord{ID: id, Kind: domain.KindWorker, IssueID: "41", OrchestratorSessionID: owner, CreatedAt: t0.Add(age)}
	}
	find := func(records ...domain.SessionRecord) domain.SessionID {
		t.Helper()
		id, _, err := NewSnapshotReader(&srcFake{records: records}).FindWorkerByIssue(context.Background(), "p1", "o1", 41)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	live := []domain.SessionRecord{orch("o1", false), orch("o2", false)}
	with := func(workers ...domain.SessionRecord) []domain.SessionRecord { return append(workers, live...) }

	if got := find(with(worker("mine", "o1", 0), worker("manual", "", time.Hour), worker("theirs", "o2", 2*time.Hour))...); got != "mine" {
		t.Fatalf("got %q, want the owner's worker", got)
	}
	if got := find(with(worker("manual", "", 0), worker("theirs", "o2", time.Hour))...); got != "manual" {
		t.Fatalf("got %q, want the ownerless worker", got)
	}
	if got := find(with(worker("theirs", "o2", 0))...); got != "" {
		t.Fatalf("got %q, want none", got)
	}
	if got := find(worker("replacement", "o2", 0), orch("o1", true), orch("o2", false)); got != "replacement" {
		t.Fatalf("got %q: an ended plan owner keeps the old rule", got)
	}
}

// A one-worker plan has no issue branch and names the worker's PR as its final
// PR. The plan sees that PR under the worker; its node is never integrated,
// because only PRs into an issue branch count for a node.
func TestOneWorkerPlanFindsTheFinalPRButNeverIntegratesItsNode(t *testing.T) {
	plan := domain.WorkflowPlan{OrchestratorSessionID: "orch", DefaultBranch: "main", FinalPRURL: "pr", Nodes: []domain.WorkflowNode{{ID: "a", WorkerSessionID: "w"}}}
	src := &srcFake{
		sessions: map[domain.SessionID]domain.Session{"w": workerSession("w", domain.StatusMerged)},
		prs:      map[domain.SessionID][]domain.PRFacts{"w": {{URL: "pr", TargetBranch: "main", Merged: true}}},
		stored:   map[string]domain.PullRequest{"pr": {URL: "pr", SessionID: "w", TargetBranch: "main", Merged: true}},
	}
	reader := NewSnapshotReader(src)
	final, found, err := reader.FinalPR(context.Background(), plan)
	if err != nil || !found || !final.Merged {
		t.Fatalf("final PR = %+v, %v, %v", final, found, err)
	}
	snap, err := reader.Snapshot(context.Background(), plan.Nodes[0], plan, false)
	if err != nil {
		t.Fatal(err)
	}
	if snap.State() == domain.NodeIntegrated {
		t.Fatal("the node is integrated: update the orchestrator's one-worker rule")
	}
	t.Logf("node state = %s", snap.State())
}

func TestFinalPRDetailsShowOnlyTheLatestCommitsChecks(t *testing.T) {
	observed := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	src := &srcFake{
		stored: map[string]domain.PullRequest{"pr": {URL: "pr", HeadSHA: "new", CIObservedAt: observed}},
		checks: map[string][]domain.PullRequestCheck{"pr": {
			{Name: "build", CommitHash: "old", Status: domain.PRCheckFailed},
			{Name: "build", CommitHash: "new", Status: domain.PRCheckPassed},
		}},
	}
	details, found, err := NewSnapshotReader(src).FinalPRDetails(context.Background(), domain.PRFacts{URL: "pr"})
	if err != nil || !found {
		t.Fatalf("found = %v, err = %v", found, err)
	}
	if len(details.Checks) != 1 || details.Checks[0].CommitHash != "new" || !details.ChecksObservedAt.Equal(observed) {
		t.Fatalf("details = %+v", details)
	}
}
