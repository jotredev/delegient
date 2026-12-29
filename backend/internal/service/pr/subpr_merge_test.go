package pr

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/caller"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func subMerge(ctx context.Context, svc *ActionService, pr domain.PullRequest) (MergeResult, error) {
	return svc.MergeSubPR(ctx, SubPRMergeRequest{PRID: "42", PRURL: pr.URL, ExpectedHeadSHA: pr.HeadSHA})
}

func TestMergeSubPR_MergesWithMergeCommitWhenAllConditionsHold(t *testing.T) {
	pr, scm := subPRFixture(issueBranch)
	verdicts := &fakeVerdicts{}
	svc := guardedService(pr, scm, defaultProject(), verdicts, nil)
	result, err := subMerge(orchCtx(), svc, pr)
	if err != nil {
		t.Fatal(err)
	}
	if scm.mergeCalls != 1 || scm.request.Method != ports.SCMMergeMerge || scm.request.ExpectedHeadSHA != pr.HeadSHA {
		t.Fatalf("request = %#v, calls = %d", scm.request, scm.mergeCalls)
	}
	if result.Method != "merge" || result.State != domain.PRStateMerged || len(verdicts.prURLs) != 1 || verdicts.prURLs[0] != pr.URL {
		t.Fatalf("result = %#v, review reads = %v", result, verdicts.prURLs)
	}
}

func TestMergeSubPR_Rejections(t *testing.T) {
	noChecks := func(pr domain.PullRequest, scm *fakeSCMAction) {
		scm.observation.CI = ports.SCMCIObservation{Summary: string(domain.CIUnknown), HeadSHA: pr.HeadSHA}
	}
	cases := []struct {
		name    string
		ctx     context.Context
		target  string
		project func(*SubPRProject)
		scm     func(domain.PullRequest, *fakeSCMAction)
		blocked bool
		running bool
		checks  ports.SCMHeadChecksReader
		wantErr error
	}{
		{name: "desktop caller", ctx: context.Background(), target: issueBranch, wantErr: ErrSubPRNotOrchestrator},
		{name: "worker caller", ctx: caller.With(context.Background(), workerSession), target: issueBranch, wantErr: ErrSubPRNotOrchestrator},
		{name: "default branch target", ctx: orchCtx(), target: "main", wantErr: ErrPRDefaultBranchForbidden},
		{name: "other project", ctx: orchCtx(), target: issueBranch, project: func(p *SubPRProject) { p.ProjectID = "other" }, wantErr: ErrSubPRNotOrchestrator},
		{name: "auto merge off", ctx: orchCtx(), target: issueBranch, project: func(p *SubPRProject) { p.AutoMerge = false }, wantErr: ErrSubPRAutoMergeOff},
		{name: "no repo", ctx: orchCtx(), target: issueBranch, project: func(p *SubPRProject) { p.HasRepo = false }, wantErr: ErrPRPreconditions},
		{name: "no checks ran and settled", ctx: orchCtx(), target: issueBranch, scm: noChecks, checks: settledNoChecks(), wantErr: ErrSubPRNoChecks},
		{name: "empty rollup still settling", ctx: orchCtx(), target: issueBranch, scm: noChecks,
			checks: &fakeHeadChecks{facts: ports.SCMHeadChecks{Suites: 1, Since: mergeNow.Add(-5 * time.Second)}}, wantErr: ErrSubPRNotReady},
		{name: "empty rollup without provider", ctx: orchCtx(), target: issueBranch, scm: noChecks, wantErr: ErrSubPRNotReady},
		{name: "ci failing", ctx: orchCtx(), target: issueBranch, wantErr: ErrSubPRNotReady,
			scm: func(_ domain.PullRequest, scm *fakeSCMAction) { scm.observation.CI.Summary = string(domain.CIFailing) }},
		{name: "ci pending", ctx: orchCtx(), target: issueBranch, wantErr: ErrSubPRNotReady,
			scm: func(_ domain.PullRequest, scm *fakeSCMAction) { scm.observation.CI.Summary = string(domain.CIPending) }},
		{name: "ci unknown with checks", ctx: orchCtx(), target: issueBranch, wantErr: ErrSubPRNotReady,
			scm: func(_ domain.PullRequest, scm *fakeSCMAction) {
				scm.observation.CI.Summary = string(domain.CIUnknown)
				scm.observation.CI.Checks = []ports.SCMCheckObservation{{Name: "test", Status: "skipped"}}
			}},
		{name: "review asked for changes", ctx: orchCtx(), target: issueBranch, blocked: true, wantErr: ErrSubPRNotReady},
		{name: "review is running", ctx: orchCtx(), target: issueBranch, running: true, wantErr: ErrSubPRNotReady},
		{name: "conflicting", ctx: orchCtx(), target: issueBranch, wantErr: ErrSubPRNotReady,
			scm: func(_ domain.PullRequest, scm *fakeSCMAction) {
				scm.observation.Mergeability = ports.SCMMergeabilityObservation{State: string(domain.MergeConflicting)}
			}},
		{name: "head moved after the read", ctx: orchCtx(), target: issueBranch, wantErr: ErrPRHeadChanged,
			scm: func(_ domain.PullRequest, scm *fakeSCMAction) {
				scm.observation.PR.HeadSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
			}},
		{name: "retargeted to the default branch after the read", ctx: orchCtx(), target: issueBranch, wantErr: ErrPRDefaultBranchForbidden,
			scm: func(_ domain.PullRequest, scm *fakeSCMAction) { scm.observation.PR.TargetBranch = "main" }},
		{name: "retargeted to another branch after the read", ctx: orchCtx(), target: issueBranch, wantErr: ErrSubPRNotReady,
			scm: func(_ domain.PullRequest, scm *fakeSCMAction) { scm.observation.PR.TargetBranch = "release" }},
		{name: "provider reports no base", ctx: orchCtx(), target: issueBranch, wantErr: ErrPRDefaultBranchForbidden,
			scm: func(_ domain.PullRequest, scm *fakeSCMAction) { scm.observation.PR.TargetBranch = "" }},
		{name: "provider reports no head branch", ctx: orchCtx(), target: issueBranch, wantErr: ErrSubPRBaseNotIssueBranch,
			scm: func(_ domain.PullRequest, scm *fakeSCMAction) { scm.observation.PR.SourceBranch = "" }},
		{name: "head branch differs on the provider", ctx: orchCtx(), target: issueBranch, wantErr: ErrSubPRNotReady,
			scm: func(_ domain.PullRequest, scm *fakeSCMAction) { scm.observation.PR.SourceBranch = "feat/other" }},
		{name: "head branch is now the default", ctx: orchCtx(), target: issueBranch, wantErr: ErrSubPRBaseNotIssueBranch,
			scm: func(_ domain.PullRequest, scm *fakeSCMAction) { scm.observation.PR.SourceBranch = "main" }},
		{name: "provider flags the head as the default branch", ctx: orchCtx(), target: issueBranch, wantErr: ErrSubPRBaseNotIssueBranch,
			scm: func(_ domain.PullRequest, scm *fakeSCMAction) { scm.observation.PR.HeadIsDefaultBranch = true }},
		{name: "outside a plan without approval", ctx: orchCtx(), target: issueBranch, project: func(p *SubPRProject) { p.IssuePart = false }, wantErr: ErrSubPRNotReady},
		{name: "merge queue required", ctx: orchCtx(), target: issueBranch, wantErr: ErrSubPRNotReady,
			scm: func(_ domain.PullRequest, scm *fakeSCMAction) { scm.observation.PR.MergeQueueRequired = true }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pr, scm := subPRFixture(tc.target)
			if tc.scm != nil {
				tc.scm(pr, scm)
			}
			project := defaultProject()
			if tc.project != nil {
				tc.project(&project)
			}
			svc := guardedService(pr, scm, project, &fakeVerdicts{blocked: tc.blocked, running: tc.running}, tc.checks)
			_, err := subMerge(tc.ctx, svc, pr)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if scm.mergeCalls != 0 {
				t.Fatalf("merge calls = %d, want 0", scm.mergeCalls)
			}
		})
	}
}

func TestMergeSubPR_RejectsPRFromTheDefaultBranch(t *testing.T) {
	pr, scm := subPRFixture(issueBranch)
	pr.SourceBranch = "main"
	svc := guardedService(pr, scm, defaultProject(), &fakeVerdicts{}, nil)
	if _, err := subMerge(orchCtx(), svc, pr); !errors.Is(err, ErrSubPRBaseNotIssueBranch) || scm.mergeCalls != 0 {
		t.Fatalf("err = %v, calls = %d", err, scm.mergeCalls)
	}
}

func TestMergeSubPR_StoredHeadMustMatchExpected(t *testing.T) {
	pr, scm := subPRFixture(issueBranch)
	svc := guardedService(pr, scm, defaultProject(), &fakeVerdicts{}, nil)
	_, err := svc.MergeSubPR(orchCtx(), SubPRMergeRequest{PRID: "42", PRURL: pr.URL, ExpectedHeadSHA: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"})
	if !errors.Is(err, ErrPRHeadChanged) || scm.mergeCalls != 0 {
		t.Fatalf("err = %v, calls = %d", err, scm.mergeCalls)
	}
}

func TestMergeSubPR_OnlyTheOwningOrchestratorMerges(t *testing.T) {
	for owner, want := range map[string]error{"orch-2": ErrSubPRNotOwner, orchSession: nil, "": nil} {
		pr, scm := subPRFixture(issueBranch)
		svc := guardedService(pr, scm, defaultProject(), &fakeVerdicts{approved: true}, nil)
		svc.callers = fakeCallers{orchestrators: map[string]string{orchSession: "proj"}, owner: owner}
		if _, err := subMerge(orchCtx(), svc, pr); !errors.Is(err, want) {
			t.Fatalf("owner %q: merge err = %v, want %v", owner, err, want)
		}
		if _, err := svc.Merge(orchCtx(), MergeRequest{PRID: "42", PRURL: pr.URL, ExpectedHeadSHA: pr.HeadSHA}); want != nil && !errors.Is(err, want) {
			t.Fatalf("owner %q: plain merge err = %v, want %v", owner, err, want)
		}
		if want != nil && scm.mergeCalls != 0 {
			t.Fatalf("owner %q: merge calls = %d, want 0", owner, scm.mergeCalls)
		}
	}
}

type fakeUpdater struct {
	err      error
	requests []ports.SCMBranchUpdateRequest
}

func (f *fakeUpdater) UpdatePullRequestBranch(_ context.Context, r ports.SCMBranchUpdateRequest) error {
	f.requests = append(f.requests, r)
	return f.err
}

type openPRsStore struct {
	*fakeActionStore
	open []domain.PullRequest
}

func (s openPRsStore) ListOpenPRsTargeting(_ context.Context, _ string) ([]domain.PullRequest, error) {
	return s.open, nil
}

func syncService(pr domain.PullRequest, upd *fakeUpdater, open []domain.PullRequest) *ActionService {
	return NewActionService(ActionDeps{
		Store:    openPRsStore{fakeActionStore: &fakeActionStore{pr: pr, ok: true}, open: open},
		Callers:  fakeCallers{orchestrators: map[string]string{orchSession: "proj"}},
		Projects: fakeProjects{project: defaultProject()},
		Updater:  upd,
	})
}

func syncRequest(pr domain.PullRequest) SyncBranchRequest {
	return SyncBranchRequest{PRID: "42", PRURL: pr.URL, ExpectedHeadSHA: pr.HeadSHA}
}

func finalPR() domain.PullRequest {
	pr, _ := subPRFixture("main")
	pr.SourceBranch = issueBranch
	return pr
}

func TestSyncBranch_MergesDefaultIntoIssueBranch(t *testing.T) {
	pr := finalPR()
	pr.Draft = true
	upd := &fakeUpdater{}
	if err := syncService(pr, upd, nil).SyncBranch(orchCtx(), syncRequest(pr)); err != nil {
		t.Fatal(err)
	}
	if len(upd.requests) != 1 || upd.requests[0].ExpectedHeadSHA != pr.HeadSHA || upd.requests[0].PR.Number != 42 {
		t.Fatalf("requests = %#v", upd.requests)
	}
}

func TestSyncBranch_ConflictReturnsErrSyncConflicts(t *testing.T) {
	pr := finalPR()
	upd := &fakeUpdater{err: ports.ErrSCMNotMergeable}
	if err := syncService(pr, upd, nil).SyncBranch(orchCtx(), syncRequest(pr)); !errors.Is(err, ErrSyncConflicts) {
		t.Fatalf("err = %v", err)
	}
}

func TestSyncBranch_RefusesWhileReadySubPRsTargetTheIssueBranch(t *testing.T) {
	pr := finalPR()
	upd := &fakeUpdater{}
	open := []domain.PullRequest{{Number: 50, TargetBranch: issueBranch}}
	if err := syncService(pr, upd, open).SyncBranch(orchCtx(), syncRequest(pr)); !errors.Is(err, ErrSyncSubPRsPending) || len(upd.requests) != 0 {
		t.Fatalf("err = %v, updates = %d", err, len(upd.requests))
	}
	draft := []domain.PullRequest{{Number: 50, TargetBranch: issueBranch, Draft: true}}
	if err := syncService(pr, upd, draft).SyncBranch(orchCtx(), syncRequest(pr)); err != nil {
		t.Fatalf("draft sub-PRs must not block: %v", err)
	}
}

func TestSyncBranch_RefusesPRThatIsNotTheFinalPR(t *testing.T) {
	pr, _ := subPRFixture(issueBranch)
	upd := &fakeUpdater{}
	if err := syncService(pr, upd, nil).SyncBranch(orchCtx(), syncRequest(pr)); !errors.Is(err, ErrSyncNotFinalPR) || len(upd.requests) != 0 {
		t.Fatalf("err = %v", err)
	}
}

func TestSyncBranch_RequiresOrchestratorCaller(t *testing.T) {
	pr := finalPR()
	upd := &fakeUpdater{}
	if err := syncService(pr, upd, nil).SyncBranch(context.Background(), syncRequest(pr)); !errors.Is(err, ErrSubPRNotOrchestrator) || len(upd.requests) != 0 {
		t.Fatalf("err = %v", err)
	}
}

func TestSyncBranch_HeadMovedIsReported(t *testing.T) {
	pr := finalPR()
	upd := &fakeUpdater{err: ports.ErrSCMHeadChanged}
	if err := syncService(pr, upd, nil).SyncBranch(orchCtx(), syncRequest(pr)); !errors.Is(err, ErrPRHeadChanged) {
		t.Fatalf("err = %v", err)
	}
}

// A PR into a branch no workflow plan owns keeps needing an approval.
func TestMergeSubPR_OutsideAPlanMergesWithAnApproval(t *testing.T) {
	pr, scm := subPRFixture(issueBranch)
	project := defaultProject()
	project.IssuePart = false
	if _, err := subMerge(orchCtx(), guardedService(pr, scm, project, &fakeVerdicts{approved: true}, nil), pr); err != nil || scm.mergeCalls != 1 {
		t.Fatalf("err = %v, merge calls = %d", err, scm.mergeCalls)
	}
}
