package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

const finalURL = "https://github.com/o/r/pull/115"

// planOf106 is shaped like the plan of issue #106: it was made before the final
// PR was reviewed once, so its parts carry their own review rounds, one part
// only tested and ended without a PR, and the final PR is known by URL.
func planOf106() (*planStore, *fakeFacts) {
	st := &planStore{fakeStore: newFakeStore(
		domain.WorkflowNode{ID: "a", Position: 0, SubIssueNumber: 112, WorkerSessionID: "w1", Kind: domain.WorkflowNodeWorker},
		domain.WorkflowNode{ID: "e", Position: 1, SubIssueNumber: 120, WorkerSessionID: "w2", Kind: domain.WorkflowNodeE2E},
	)}
	st.plan.Status, st.plan.OrchestratorSessionID, st.plan.FinalPRURL = domain.WorkflowPlanRunning, "orch", finalURL
	part := sessionSnap(domain.StatusMerged, domain.ActivityIdle, func(s *Snapshot) {
		s.Facts.PRs = []domain.PRFacts{{URL: "sub", Number: 116, TargetBranch: "feat/19", Merged: true}}
		s.Review = &domain.Review{ID: "rev1", Harness: "codex"}
		s.Runs = []domain.ReviewRun{{ID: "r1", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictApproved, CreatedAt: t0}}
	})
	tests := sessionSnap(domain.StatusExited, domain.ActivityExited, func(s *Snapshot) { s.Facts.ReportedDone = true })
	return st, &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": part, "e": tests}}
}

func viewOf(t *testing.T, st *planStore, ff *fakeFacts) PlanView {
	t.Helper()
	view, err := newService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func TestPlanMadeBeforeTheSingleReview(t *testing.T) {
	st, ff := planOf106()
	merged := t0.Add(time.Hour)
	ff.finalPR, ff.hasFinal = domain.PRFacts{URL: finalURL, Number: 115, Merged: true, StateChangedAt: merged}, true
	view := viewOf(t, st, ff)
	if view.Status != "integrated" {
		t.Fatalf("status = %q, want integrated once the final PR is merged", view.Status)
	}
	if view.FinishedAt == nil || !view.FinishedAt.Equal(merged) {
		t.Fatalf("finished = %v, want the merge time", view.FinishedAt)
	}
	if rv := view.Nodes[0].Reviewer; rv == nil || len(rv.Rounds) != 1 {
		t.Fatalf("the part keeps its own review rounds: %+v", rv)
	}
	if view.Nodes[1].State != "done" {
		t.Fatalf("tests-only part = %q, want done", view.Nodes[1].State)
	}
}

func TestPlanStaysOpenWhileTheFinalPRIs(t *testing.T) {
	for _, pr := range []domain.PRFacts{{}, {URL: finalURL, Number: 115}, {URL: finalURL, Number: 115, Closed: true}} {
		st, ff := planOf106()
		ff.finalPR, ff.hasFinal = pr, pr.URL != ""
		if view := viewOf(t, st, ff); view.Status != "running" {
			t.Fatalf("final PR %+v: status = %q, want running", pr, view.Status)
		}
	}
}

func TestFinalReviewState(t *testing.T) {
	run := func(id string, at int, status domain.ReviewRunStatus, verdict domain.ReviewVerdict, sha, url string) domain.ReviewRun {
		return domain.ReviewRun{ID: id, ReviewID: "rev", Harness: "claude-code", PRURL: url, TargetSHA: sha, Status: status, Verdict: verdict,
			CreatedAt: t0.Add(time.Duration(at) * time.Minute)}
	}
	asked := run("r1", 1, domain.ReviewRunCompleted, domain.VerdictChangesRequested, "head", finalURL)
	cases := []struct {
		name   string
		runs   []domain.ReviewRun // newest first, as the store returns them
		want   string
		rounds int
		failed int
	}{
		{name: "never requested", want: "no_pr"},
		{name: "another PR's review is not the final one", runs: []domain.ReviewRun{run("x", 1, domain.ReviewRunCompleted, domain.VerdictApproved, "head", "other")}, want: "no_pr"},
		{name: "reviewing", runs: []domain.ReviewRun{run("r2", 2, domain.ReviewRunRunning, domain.VerdictNone, "head", finalURL), asked}, want: "reviewing", rounds: 1},
		{name: "changes requested", runs: []domain.ReviewRun{asked}, want: "changes_requested", rounds: 1},
		{name: "approved", runs: []domain.ReviewRun{run("r2", 2, domain.ReviewRunCompleted, domain.VerdictApproved, "head", finalURL), asked}, want: "approved", rounds: 2},
		{name: "failed", runs: []domain.ReviewRun{run("r2", 2, domain.ReviewRunFailed, domain.VerdictNone, "head", finalURL)}, want: "failed", failed: 1},
		{name: "cancelled", runs: []domain.ReviewRun{run("r2", 2, domain.ReviewRunCancelled, domain.VerdictNone, "head", finalURL)}, want: "cancelled"},
		{name: "a pass still running on the old commit is not reviewing the new one", runs: []domain.ReviewRun{run("r1", 1, domain.ReviewRunRunning, domain.VerdictNone, "old", finalURL)}, want: "no_pr"},
		{name: "the new commit's own verdict wins over an older pass still running", runs: []domain.ReviewRun{run("r2", 2, domain.ReviewRunCompleted, domain.VerdictApproved, "head", finalURL), run("r1", 1, domain.ReviewRunRunning, domain.VerdictNone, "old", finalURL)}, want: "approved", rounds: 1},
		{name: "an old commit's failure is not the new one's", runs: []domain.ReviewRun{run("r1", 1, domain.ReviewRunFailed, domain.VerdictNone, "old", finalURL)}, want: "no_pr"},
		{name: "a verdict on an older commit says nothing about the new one", runs: []domain.ReviewRun{run("r1", 1, domain.ReviewRunCompleted, domain.VerdictApproved, "old", finalURL)}, want: "no_pr", rounds: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, ff := planOf106()
			ff.finalPR, ff.hasFinal = domain.PRFacts{URL: finalURL, Number: 115, HeadSHA: "head"}, true
			ff.finalRuns = tc.runs
			rv := viewOf(t, st, ff).FinalReview
			if rv == nil || rv.Status != tc.want || len(rv.Rounds) != tc.rounds || rv.FailedAttempts != tc.failed {
				t.Fatalf("final review = %+v, want status %s, %d rounds, %d failed", rv, tc.want, tc.rounds, tc.failed)
			}
		})
	}
}

// A force push back to an older commit: the newest pass overall is another commit's.
func TestFinalReviewNamesTheCurrentCommitsReviewer(t *testing.T) {
	st, ff := planOf106()
	ff.finalPR, ff.hasFinal = domain.PRFacts{URL: finalURL, Number: 115, HeadSHA: "a"}, true
	ff.finalRuns = []domain.ReviewRun{ // newest first
		{ID: "r2", ReviewID: "rev-claude", Harness: "claude-code", PRURL: finalURL, TargetSHA: "b", Status: domain.ReviewRunCompleted, Verdict: domain.VerdictApproved, CreatedAt: t0.Add(time.Minute)},
		{ID: "r1", ReviewID: "rev-codex", Harness: "codex", PRURL: finalURL, TargetSHA: "a", Status: domain.ReviewRunFailed, CreatedAt: t0},
	}
	rv := viewOf(t, st, ff).FinalReview
	if rv == nil || rv.Status != "failed" || rv.Agent != "codex" || rv.ReviewID != "rev-codex" || len(rv.Rounds) != 1 {
		t.Fatalf("final review = %+v, want codex's failure with the whole history", rv)
	}
}

func TestSnapshotReadsTheWorkersDoneReport(t *testing.T) {
	plan := domain.WorkflowPlan{ID: "p1", IssueBranch: "feat/19"}
	node := domain.WorkflowNode{ID: "e", WorkerSessionID: "w"}
	cases := []struct {
		name  string
		state domain.ReportState // the latest state report, empty when none
		prs   []domain.PRFacts
		want  bool
		reads int
	}{
		{name: "no report", reads: 1},
		{name: "latest is done", state: domain.ReportDone, want: true, reads: 1},
		{name: "a later checkpoint reopens it", state: domain.ReportCheckpoint, reads: 1},
		{name: "a worker with a PR is never asked", state: domain.ReportDone, prs: []domain.PRFacts{{URL: "sub", Number: 3}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := &srcFake{
				sessions: map[domain.SessionID]domain.Session{"w": workerSession("w", domain.StatusIdle)},
				reports:  map[domain.SessionID]domain.ReportState{},
				prs:      map[domain.SessionID][]domain.PRFacts{"w": tc.prs},
			}
			if tc.state != "" {
				src.reports["w"] = tc.state
			}
			snap, err := NewSnapshotReader(src).Snapshot(context.Background(), node, plan, false)
			if err != nil {
				t.Fatal(err)
			}
			if snap.Facts.ReportedDone != tc.want || src.reportReads != tc.reads {
				t.Fatalf("reported done = %v after %d reads, want %v after %d", snap.Facts.ReportedDone, src.reportReads, tc.want, tc.reads)
			}
		})
	}
}

func TestFinalPRRecordedUnderAnotherSession(t *testing.T) {
	src := &srcFake{stored: map[string]domain.PullRequest{finalURL: {URL: finalURL, Number: 82, SessionID: "w4", Merged: true}}}
	pr, ok, err := NewSnapshotReader(src).FinalPR(context.Background(), domain.WorkflowPlan{OrchestratorSessionID: "orch", FinalPRURL: finalURL})
	if err != nil || !ok || pr.Number != 82 || !pr.Merged {
		t.Fatalf("final PR = %+v ok=%v err=%v", pr, ok, err)
	}
}

func TestFinalReviewRunsAreTheFinalPRsOnly(t *testing.T) {
	src := &srcFake{runs: map[domain.SessionID][]domain.ReviewRun{"orch": {{ID: "a", PRURL: finalURL}, {ID: "b", PRURL: "other"}}}}
	runs, _, err := NewSnapshotReader(src).ReviewRuns(context.Background(), "orch", finalURL)
	if err != nil || len(runs) != 1 || runs[0].ID != "a" {
		t.Fatalf("runs = %+v err=%v", runs, err)
	}
}

// The real Workflow says which round the correction is on and who integrates.
func TestPlanViewCarriesTheWorkflowSettings(t *testing.T) {
	run := func(id, sha string, verdict domain.ReviewVerdict, trigger domain.ReviewTriggerSource) domain.ReviewRun {
		return domain.ReviewRun{ID: id, ReviewID: "rev", PRURL: finalURL, TargetSHA: sha, TriggerSource: trigger, Status: domain.ReviewRunCompleted, Verdict: verdict}
	}
	rejected := domain.VerdictChangesRequested
	one := 1
	cases := []struct {
		name         string
		cfg          domain.ProjectConfig
		runs         []domain.ReviewRun
		round, limit int
	}{
		{name: "no review yet", limit: 3},
		{name: "first rejection", runs: []domain.ReviewRun{run("r1", "a", rejected, domain.ReviewTriggerAuto)}, round: 1, limit: 3},
		{name: "a person's pass spends no round", runs: []domain.ReviewRun{run("r1", "a", rejected, domain.ReviewTriggerManual)}, limit: 3},
		{name: "capped at the limit", cfg: domain.ProjectConfig{ReviewRounds: &one, AutoReview: true, AutoMerge: true},
			runs: []domain.ReviewRun{run("r2", "b", rejected, domain.ReviewTriggerAuto), run("r1", "a", rejected, domain.ReviewTriggerAuto)}, round: 1, limit: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, ff := planOf106()
			st.plan.ProjectID = "p"
			ff.finalPR, ff.hasFinal = domain.PRFacts{URL: finalURL, Number: 115, HeadSHA: "a"}, true
			ff.finalRuns = tc.runs
			svc := newService(st, ff, nil)
			svc.d.Projects = projectConfigs{"p": tc.cfg}
			view, err := svc.PlanByID(context.Background(), "plan1")
			if err != nil {
				t.Fatal(err)
			}
			if view.AutoReview != tc.cfg.AutoReview || view.AutoMerge != tc.cfg.AutoMerge {
				t.Fatalf("settings = review %v, merge %v", view.AutoReview, view.AutoMerge)
			}
			if rv := view.FinalReview; rv.CorrectionRound != tc.round || rv.CorrectionLimit != tc.limit {
				t.Fatalf("round %d of %d, want %d of %d", rv.CorrectionRound, rv.CorrectionLimit, tc.round, tc.limit)
			}
		})
	}
}
