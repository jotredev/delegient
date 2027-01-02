package flow

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	prsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/pr"
)

const (
	finalURL    = "https://github.com/o/r/pull/9"
	issueBranch = "issue/1"
)

// world is every stored fact and outside effect of one project.
type world struct {
	reviewErr error
	now       time.Time
	project   domain.ProjectRecord
	sessions  []domain.SessionRecord
	prs       map[domain.SessionID][]domain.PullRequest
	checks    []domain.PullRequestCheck
	runs      []domain.ReviewRun
	plans     []domain.WorkflowPlan
	queued    []domain.QueuedSpawn
	reports   map[domain.SessionID]domain.ReportRecord
	flows     map[string]domain.WorkFlow

	reviews  []string
	launched []ports.SpawnConfig
	issues   map[string]int
	bodies   []string
	told     []string
	notices  []ports.NotificationIntent
	merged   []string
	synced   int
	syncErr  error
	mergeErr error
	noChecks bool
	comments []domain.PullRequestComment
	feedback []domain.PullRequestReview
	// integrations records each automatic merge asked for.
	integrations []prsvc.AutoIntegrateRequest
	integrateErr error
	// launchErr simulates a cut between the recorded intent and the launch.
	launchErr error
}

func (w *world) ListAllSessions(context.Context) ([]domain.SessionRecord, error) {
	return slices.Clone(w.sessions), nil
}

func (w *world) GetSession(_ context.Context, id domain.SessionID) (domain.SessionRecord, bool, error) {
	for _, s := range w.sessions {
		if s.ID == id {
			return s, true, nil
		}
	}
	return domain.SessionRecord{}, false, nil
}

func (w *world) GetSessionByClientRequestID(_ context.Context, id string) (domain.SessionRecord, bool, error) {
	for _, s := range w.sessions {
		if s.ClientRequestID == id {
			return s, true, nil
		}
	}
	return domain.SessionRecord{}, false, nil
}

func (w *world) GetProject(context.Context, string) (domain.ProjectRecord, bool, error) {
	return w.project, true, nil
}

func (w *world) ListPRsBySession(_ context.Context, id domain.SessionID) ([]domain.PullRequest, error) {
	return slices.Clone(w.prs[id]), nil
}

func (w *world) ListChecks(context.Context, string) ([]domain.PullRequestCheck, error) {
	return w.checks, nil
}

func (w *world) ListPRComments(context.Context, string) ([]domain.PullRequestComment, error) {
	return w.comments, nil
}

func (w *world) ListPRReviews(context.Context, string) ([]domain.PullRequestReview, error) {
	return w.feedback, nil
}

func (w *world) ListReviewRunsBySession(context.Context, domain.SessionID) ([]domain.ReviewRun, error) {
	return slices.Clone(w.runs), nil
}

func (w *world) ListActiveWorkflowPlans(context.Context) ([]domain.WorkflowPlan, error) {
	out := slices.Clone(w.plans)
	for i := range out {
		out[i].Nodes = slices.Clone(out[i].Nodes)
	}
	return out, nil
}

func (w *world) ListQueuedSpawns(context.Context, domain.ProjectID) ([]domain.QueuedSpawn, error) {
	return w.queued, nil
}

func (w *world) LatestReportsForSessions(context.Context, []domain.SessionID) (map[domain.SessionID]domain.ReportRecord, error) {
	return w.reports, nil
}

func (w *world) GetWorkFlow(_ context.Context, url string) (domain.WorkFlow, bool, error) {
	f, ok := w.flows[url]
	return f, ok, nil
}

func (w *world) SaveWorkFlow(_ context.Context, f domain.WorkFlow) error {
	w.flows[f.PRURL] = f
	return nil
}

func (w *world) AddDelegientWorkflowNode(_ context.Context, plan domain.WorkflowPlanID, number int, url, title string) error {
	for i := range w.plans {
		if w.plans[i].ID != plan || slices.ContainsFunc(w.plans[i].Nodes, func(n domain.WorkflowNode) bool { return n.SubIssueNumber == number }) {
			continue
		}
		w.plans[i].Nodes = append(w.plans[i].Nodes, domain.WorkflowNode{
			Kind: domain.WorkflowNodeWorker, SubIssueNumber: number, SubIssueURL: url, SubIssueTitle: title, AddedByDelegient: true,
		})
	}
	return nil
}

func (w *world) RequestFinalReview(_ context.Context, _ domain.SessionID, url string) error {
	w.reviews = append(w.reviews, url)
	return w.reviewErr
}

func (w *world) MergeIssuePart(_ context.Context, r prsvc.SubPRMergeRequest) (prsvc.MergeResult, error) {
	if w.mergeErr == nil {
		w.merged = append(w.merged, r.PRURL)
	}
	return prsvc.MergeResult{}, w.mergeErr
}

func (w *world) SyncIssueBranch(context.Context, prsvc.SyncBranchRequest) error {
	w.synced++
	return w.syncErr
}

func (w *world) ChangeState(context.Context, prsvc.StateRequest) (prsvc.StateResult, error) {
	pr := w.prs["orch"][0]
	pr.Draft = false
	w.prs["orch"][0] = pr
	return prsvc.StateResult{}, nil
}

func (w *world) HeadHasNoChecks(context.Context, string) (bool, error) { return w.noChecks, nil }

func (w *world) EnsureSubIssue(_ context.Context, _ domain.ProjectID, _ int, marker, _, body string) (int, string, error) {
	n, ok := w.issues[marker]
	if !ok {
		n = 100 + len(w.issues)
		w.issues[marker] = n
		w.bodies = append(w.bodies, body)
	}
	return n, "https://github.com/o/r/issues/x", nil
}

func (w *world) Launch(_ context.Context, cfg ports.SpawnConfig, _ int) error {
	if w.launchErr != nil {
		return w.launchErr
	}
	w.launched = append(w.launched, cfg)
	w.sessions = append(w.sessions, domain.SessionRecord{
		ID: domain.SessionID("fix-" + cfg.ClientRequestID), ProjectID: "p", Kind: domain.KindWorker, ClientRequestID: cfg.ClientRequestID,
		AutoInjectCI: true, AutoInjectReview: true, Activity: domain.Activity{State: domain.ActivityActive, LastActivityAt: w.now},
	})
	return nil
}

func (w *world) Tell(_ context.Context, _ domain.SessionID, message string) (bool, error) {
	w.told = append(w.told, message)
	return true, nil
}

func (w *world) Notify(_ context.Context, n ports.NotificationIntent) error {
	w.notices = append(w.notices, n)
	return nil
}

func (w *world) AutoIntegrate(_ context.Context, r prsvc.AutoIntegrateRequest) error {
	w.integrations = append(w.integrations, r)
	if w.integrateErr == nil {
		pr := w.prs["orch"][0]
		pr.Merged = true
		w.prs["orch"][0] = pr
	}
	return w.integrateErr
}

// pass runs one reconcile with a fresh coordinator, as after a restart.
func (w *world) pass(t *testing.T) {
	t.Helper()
	reconcile(t, w.coordinator())
}

func reconcile(t *testing.T, c *Coordinator) {
	t.Helper()
	if err := c.Reconcile(context.Background()); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
}

func (w *world) coordinator() *Coordinator {
	return New(Deps{
		Store: w, Reviews: w, PRs: w, Issues: w, Workers: w, Orchestrators: w, Notifier: w,
		DefaultBranch: func(context.Context, domain.ProjectRecord) (string, error) { return "main", nil },
		Clock:         func() time.Time { return w.now },
	})
}

// newSplit is a two-part issue with both parts joined and a final PR open.
func newSplit(rounds int) *world {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	worker := func(id domain.SessionID) domain.SessionRecord {
		return domain.SessionRecord{ID: id, ProjectID: "p", Kind: domain.KindWorker, OrchestratorSessionID: "orch", AutoInjectCI: true, AutoInjectReview: true}
	}
	part := func(n int) []domain.PullRequest {
		return []domain.PullRequest{{URL: "part", Number: n, HeadSHA: "x", TargetBranch: issueBranch, Merged: true}}
	}
	w := &world{
		now:     now,
		project: domain.ProjectRecord{ID: "p", Config: domain.ProjectConfig{AutoReview: true, ReviewRounds: &rounds}},
		sessions: []domain.SessionRecord{
			{ID: "orch", ProjectID: "p", Kind: domain.KindOrchestrator, AutoInjectCI: true, AutoInjectReview: true},
			worker("a"), worker("b"),
		},
		prs: map[domain.SessionID][]domain.PullRequest{
			"orch": {{URL: finalURL, Number: 9, HeadSHA: "h1", SourceBranch: issueBranch, TargetBranch: "main", CI: domain.CIPassing, Mergeability: domain.MergeMergeable}},
			"a":    part(2),
			"b":    part(3),
		},
		plans: []domain.WorkflowPlan{{
			ID: "plan", ProjectID: "p", OrchestratorSessionID: "orch", IssueNumber: 1, IssueBranch: issueBranch,
			Nodes: []domain.WorkflowNode{
				{Kind: domain.WorkflowNodeWorker, SubIssueNumber: 2, WorkerSessionID: "a"},
				{Kind: domain.WorkflowNodeWorker, SubIssueNumber: 3, WorkerSessionID: "b"},
			},
		}},
		flows:  map[string]domain.WorkFlow{},
		issues: map[string]int{},
	}
	return w
}

// review records a finished pass on the final PR's current head.
func (w *world) review(trigger domain.ReviewTriggerSource, verdict domain.ReviewVerdict, body string) {
	ended := w.now
	w.runs = append(w.runs, domain.ReviewRun{
		ID: "run" + string(rune('a'+len(w.runs))), PRURL: finalURL, TargetSHA: w.prs["orch"][0].HeadSHA, Status: domain.ReviewRunCompleted,
		Verdict: verdict, Body: body, TriggerSource: trigger, CreatedAt: w.now.Add(time.Duration(len(w.runs)) * time.Second), EndedAt: &ended,
	})
}

func (w *world) reject(body string) {
	w.review(domain.ReviewTriggerAgent, domain.VerdictChangesRequested, body)
}

// deliver merges the running correction and moves the final PR's head.
func (w *world) deliver(head string) {
	last := w.launched[len(w.launched)-1]
	w.prs[domain.SessionID("fix-"+last.ClientRequestID)] = []domain.PullRequest{{URL: "fixpart", Number: 50, HeadSHA: "y", TargetBranch: issueBranch, Merged: true}}
	w.prs["orch"][0].HeadSHA = head
}

func (w *world) wantCounts(t *testing.T, launched, told int) {
	t.Helper()
	if len(w.launched) != launched || len(w.told) != told {
		t.Fatalf("launched %d want %d; told %d want %d: %q", len(w.launched), launched, len(w.told), told, w.told)
	}
}

func TestFinalReviewIsRequestedOnceThePartsAreJoined(t *testing.T) {
	w := newSplit(3)
	w.prs["b"][0] = domain.PullRequest{URL: "part-b", Number: 3, HeadSHA: "x", TargetBranch: issueBranch, CI: domain.CIPassing, Mergeability: domain.MergeMergeable}
	w.pass(t)
	if len(w.reviews) != 0 || len(w.merged) != 1 {
		t.Fatalf("reviews %v, joined %v: the open part is joined first and nothing is reviewed", w.reviews, w.merged)
	}
	w.prs["b"][0].Merged = true
	w.pass(t)
	if !slices.Equal(w.reviews, []string{finalURL}) {
		t.Fatalf("reviews = %v", w.reviews)
	}
}

func TestAReviewThatCannotStartIsReportedOnceAndStillRetried(t *testing.T) {
	w := newSplit(3)
	w.prs["b"][0] = domain.PullRequest{URL: "part-b", Number: 3, HeadSHA: "x", TargetBranch: issueBranch, Merged: true}
	w.reviewErr = errors.New("commit not available")
	c := w.coordinator()
	for range 2 {
		reconcile(t, c)
	}
	w.wantCounts(t, 0, 0)
	for range 3 {
		reconcile(t, c)
	}
	w.wantCounts(t, 0, 1)
	if len(w.reviews) != 5 || !strings.Contains(w.told[0], "the review could not start") {
		t.Fatalf("reviews %d, told %q", len(w.reviews), w.told)
	}
}

func TestCorrectionsGoToOneNewWorkerWithItsOwnSubIssue(t *testing.T) {
	w := newSplit(3)
	w.prs["orch"][0].CI = domain.CIFailing
	w.checks = []domain.PullRequestCheck{{Name: "unit", Status: domain.PRCheckFailed, CommitHash: "h1"}}
	w.reject("- [severe] loses data\n- [minor] typo")
	w.pass(t)
	w.pass(t)
	w.wantCounts(t, 1, 0)
	got := w.launched[0]
	if got.Kind != domain.KindWorker || got.IssueID != "100" || got.BaseBranch != issueBranch {
		t.Fatalf("spawn = %+v", got)
	}
	for _, want := range []string{"loses data", "typo", "unit", "Closes #100"} {
		if !strings.Contains(got.Prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, got.Prompt)
		}
	}
	if len(w.bodies) != 1 {
		t.Fatalf("sub-issues opened = %d", len(w.bodies))
	}
}

func TestACutCorrectionLaunchIsResumedNotDoubled(t *testing.T) {
	w := newSplit(3)
	w.reject("- [severe] loses data")
	w.launchErr = context.Canceled
	w.pass(t)
	w.wantCounts(t, 0, 0)
	w.launchErr = nil
	w.pass(t)
	w.pass(t)
	w.wantCounts(t, 1, 0)
	if len(w.bodies) != 1 || w.flows[finalURL].FixNumber != 1 {
		t.Fatalf("sub-issues %d, number %d", len(w.bodies), w.flows[finalURL].FixNumber)
	}
}

// A changes-requested review stays active until the person looks again.
func TestAPersonsFeedbackGoesToOneCorrection(t *testing.T) {
	w := newSplit(3)
	w.sessions[0].AutoInjectReview = true
	w.prs["orch"][0].Review = domain.ReviewChangesRequest
	w.comments = []domain.PullRequestComment{{ID: "c1", Body: "rename it", AutoInjectReview: true, Author: "reviewer"}}
	w.feedback = []domain.PullRequestReview{{ID: "r1", State: domain.ReviewChangesRequest, Body: "handle the empty case", AutoInjectReview: true}}
	w.reject("- [severe] loses data")
	// A cut launch is repeated with the same feedback.
	w.launchErr = context.Canceled
	w.pass(t)
	w.launchErr = nil
	w.pass(t)
	w.wantCounts(t, 1, 0)
	for _, want := range []string{"rename it", "handle the empty case"} {
		if !strings.Contains(w.launched[0].Prompt, want) {
			t.Fatalf("prompt lacks %q:\n%s", want, w.launched[0].Prompt)
		}
	}
	w.deliver("h2")
	w.review(domain.ReviewTriggerAgent, domain.VerdictApproved, "")
	w.pass(t)
	w.pass(t)
	if len(w.launched) != 1 {
		t.Fatalf("launched %d workers for feedback already carried", len(w.launched))
	}
	w.feedback = append(w.feedback, domain.PullRequestReview{ID: "r2", State: domain.ReviewChangesRequest, Body: "still broken", AutoInjectReview: true})
	w.pass(t)
	if len(w.launched) != 2 || !strings.Contains(w.launched[1].Prompt, "still broken") || strings.Contains(w.launched[1].Prompt, "rename it") {
		t.Fatalf("launched = %+v", w.launched)
	}
}

func TestAQueuedCorrectionIsNotLaunchedAgain(t *testing.T) {
	w := newSplit(3)
	w.reject("- [severe] loses data")
	w.flows[finalURL] = domain.WorkFlow{PRURL: finalURL, FixNumber: 1, FixHeadSHA: "h1"}
	w.queued = []domain.QueuedSpawn{{IssueNumber: 100, Request: domain.QueuedSpawnRequest{ClientRequestID: fixRequestID("plan", 1)}}}
	w.pass(t)
	w.wantCounts(t, 0, 0)
}

func TestRoundLimitStopsAtTheExactRound(t *testing.T) {
	for _, limit := range []int{1, 3, 5, 0} {
		w := newSplit(limit)
		corrections := limit
		if limit == 0 {
			corrections = 8
		}
		for i := range corrections {
			w.reject("- [severe] still wrong")
			w.pass(t)
			w.wantCounts(t, i+1, 0)
			w.deliver("head" + string(rune('a'+i)))
			w.pass(t)
		}
		w.reject("- [severe] still wrong")
		w.pass(t)
		w.pass(t)
		if limit == 0 {
			w.wantCounts(t, corrections+1, 0)
			continue
		}
		w.wantCounts(t, limit, 1)
		if len(w.notices) != 1 || w.notices[0].Type != domain.NotificationReviewChangesRequested {
			t.Fatalf("limit %d notices = %+v", limit, w.notices)
		}
	}
}

func TestPastTheLimitMinorErrorsGoInTheFinalNotice(t *testing.T) {
	for name, tc := range map[string]struct {
		body  string
		ready bool
	}{
		"severe": {"- [severe] broken", false},
		"minor":  {"- [minor] typo", true},
		"mixed":  {"- [minor] typo\n- [severe] broken", false},
	} {
		t.Run(name, func(t *testing.T) {
			w := newSplit(1)
			w.reject("- [severe] first")
			w.pass(t)
			w.deliver("h2")
			w.reject(tc.body)
			w.pass(t)
			w.pass(t)
			w.wantCounts(t, 1, 1)
			ready := w.notices[0].Type == domain.NotificationReadyToMerge
			if ready != tc.ready || ready && !strings.Contains(w.told[0], "typo") {
				t.Fatalf("ready = %v, told %q", ready, w.told[0])
			}
		})
	}
}

func TestManualReviewSpendsNoRound(t *testing.T) {
	w := newSplit(1)
	w.review(domain.ReviewTriggerManual, domain.VerdictChangesRequested, "- [severe] seen by hand")
	w.pass(t)
	w.deliver("h2")
	w.reject("- [severe] automatic")
	w.pass(t)
	w.wantCounts(t, 2, 0)
}

func TestReadyIsToldExactlyOnce(t *testing.T) {
	w := newSplit(3)
	w.review(domain.ReviewTriggerAgent, domain.VerdictApproved, "")
	w.prs["orch"][0].Draft = true
	for range 4 {
		w.pass(t)
	}
	w.wantCounts(t, 0, 1)
	if len(w.notices) != 1 || !strings.Contains(w.told[0], "You integrate it") {
		t.Fatalf("notices %+v told %q", w.notices, w.told)
	}
}

func TestACorrectionWorkerThatWillNotDeliverIsReportedOnce(t *testing.T) {
	for name, break_ := range map[string]func(*world, int){
		"stuck": func(w *world, i int) {
			w.reports = map[domain.SessionID]domain.ReportRecord{w.sessions[i].ID: {State: domain.ReportStuck}}
		},
		"finished without correcting": func(w *world, i int) {
			w.sessions[i].Activity = domain.Activity{State: domain.ActivityIdle, LastActivityAt: w.now}
			w.now = w.now.Add(stuckAfter + time.Minute)
		},
		"ended": func(w *world, i int) { w.sessions[i].IsTerminated = true },
	} {
		t.Run(name, func(t *testing.T) {
			w := newSplit(3)
			w.reject("- [severe] broken")
			w.pass(t)
			break_(w, len(w.sessions)-1)
			w.pass(t)
			w.pass(t)
			w.wantCounts(t, 1, 1)
		})
	}
}

func TestReviewOnlyPullRequestsAreLeftAlone(t *testing.T) {
	w := newSplit(3)
	w.sessions[0].AutoInjectCI, w.sessions[0].AutoInjectReview = false, false
	w.pass(t)
	if len(w.reviews) != 0 {
		t.Fatalf("reviews = %v", w.reviews)
	}
}

func TestAPartWithNoChecksIsReportedAndNotJoined(t *testing.T) {
	w := newSplit(3)
	w.prs["b"][0] = domain.PullRequest{URL: "part-b", Number: 3, HeadSHA: "x", TargetBranch: issueBranch, CI: domain.CIUnknown, Mergeability: domain.MergeMergeable}
	w.mergeErr = prsvc.ErrSubPRNoChecks
	w.pass(t)
	w.pass(t)
	w.wantCounts(t, 0, 1)
}

func TestAConflictingIssueBranchIsSyncedThenCorrected(t *testing.T) {
	w := newSplit(3)
	w.prs["orch"][0].Mergeability = domain.MergeConflicting
	w.pass(t)
	w.wantCounts(t, 0, 0)
	w.syncErr = prsvc.ErrSyncConflicts
	w.pass(t)
	w.pass(t)
	w.wantCounts(t, 1, 0)
	if w.synced < 2 || !strings.Contains(w.launched[0].Prompt, "merge `main`") {
		t.Fatalf("synced %d, prompt:\n%s", w.synced, w.launched[0].Prompt)
	}
}

// approved is a split issue whose final PR is approved and green.
func approved(autoMerge bool) *world {
	w := newSplit(3)
	w.project.Config.AutoMerge = autoMerge
	w.review(domain.ReviewTriggerAgent, domain.VerdictApproved, "")
	return w
}

func TestAutoIntegrationMergesOnceAndTellsOnce(t *testing.T) {
	w := approved(true)
	for range 3 {
		w.pass(t)
	}
	if len(w.integrations) != 1 || w.integrations[0].ExpectedHeadSHA != "h1" {
		t.Fatalf("integrations = %+v", w.integrations)
	}
	w.wantCounts(t, 0, 1)
	if !strings.Contains(w.told[0], "Delegient integrated the work") {
		t.Fatalf("told %q", w.told[0])
	}
}

func TestAutoIntegrationOffNeverMerges(t *testing.T) {
	w := approved(false)
	w.pass(t)
	w.pass(t)
	if len(w.integrations) != 0 {
		t.Fatalf("integrations = %+v", w.integrations)
	}
}

func TestAutoIntegrationRefusedTellsWhyOnce(t *testing.T) {
	w := approved(true)
	w.integrateErr = &prsvc.IntegrationRefused{Reason: "no CI ran on it."}
	w.pass(t)
	w.pass(t)
	w.wantCounts(t, 0, 1)
	if !strings.Contains(w.told[0], "no CI ran on it.") || w.flows[finalURL].MergeAttemptSHA != "" {
		t.Fatalf("told %q, flow %+v", w.told[0], w.flows[finalURL])
	}
}

func TestAutoIntegrationWaitingIsSilent(t *testing.T) {
	w := approved(true)
	w.integrateErr = prsvc.ErrAutoIntegrateWait
	w.pass(t)
	w.wantCounts(t, 0, 0)
	w.integrateErr = nil
	w.pass(t)
	w.wantCounts(t, 0, 1)
}

// A restart between the merge and its notice still sends exactly one.
func TestAutoIntegrationCutAfterTheMergeStillReports(t *testing.T) {
	w := approved(true)
	w.prs["orch"][0].Merged = true
	w.flows[finalURL] = domain.WorkFlow{PRURL: finalURL, MergeAttemptSHA: "h1"}
	w.pass(t)
	w.pass(t)
	w.wantCounts(t, 0, 1)
	if len(w.integrations) != 0 {
		t.Fatalf("merged again: %+v", w.integrations)
	}
}

func TestIntegrationNamesDelegientsOwnReviews(t *testing.T) {
	w := approved(true)
	w.runs[0].GithubReviewID = "ours"
	w.pass(t)
	if len(w.integrations) != 1 || !slices.Equal(w.integrations[0].OwnReviewIDs, []string{"ours"}) {
		t.Fatalf("integrations = %+v", w.integrations)
	}
}

// With automatic integration off, the notice waits for the provider's blockers
// and for anyone's open comment.
func TestReadyIsNotAnnouncedWhileTheMergeIsBlocked(t *testing.T) {
	for name, block := range map[string]func(w *world){
		"required approval": func(w *world) { w.prs["orch"][0].Mergeability = domain.MergeBlocked },
		"a person's comment": func(w *world) {
			w.comments = []domain.PullRequestComment{{ID: "c1", ReviewID: "theirs", File: "a.go", Line: 3}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := approved(false)
			block(w)
			w.pass(t)
			w.wantCounts(t, 0, 0)
			w.prs["orch"][0].Mergeability, w.comments = domain.MergeMergeable, nil
			w.pass(t)
			w.pass(t)
			w.wantCounts(t, 0, 1)
		})
	}
}

// A tests-only worker reports done and opens no PR: nothing of it is missing.
func TestAPartFinishedWithoutAPRIsComplete(t *testing.T) {
	for name, end := range map[string]func(s *domain.SessionRecord){
		"idle":   func(s *domain.SessionRecord) { s.Activity.State = domain.ActivityIdle },
		"closed": func(s *domain.SessionRecord) { s.IsTerminated = true },
	} {
		t.Run(name, func(t *testing.T) {
			w := newSplit(3)
			w.prs["b"] = nil
			end(&w.sessions[2])
			w.reports = map[domain.SessionID]domain.ReportRecord{"b": {State: domain.ReportDone}}
			w.pass(t)
			if !slices.Equal(w.reviews, []string{finalURL}) || len(w.told) != 0 {
				t.Fatalf("reviews %v, told %q", w.reviews, w.told)
			}
		})
	}
}
