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

const (
	orchSession   = "orch-1"
	workerSession = "worker-1"
	issueBranch   = "feat/19-orchestrator"
)

type fakeCallers struct {
	orchestrators map[string]string // session -> project
	err           error
	owner         string // live orchestrator that owns the PR
}

func (f fakeCallers) PROwnerOrchestrator(context.Context, string) (string, error) {
	return f.owner, f.err
}

func (f fakeCallers) OrchestratorProject(_ context.Context, sessionID string) (string, bool, error) {
	if f.err != nil {
		return "", false, f.err
	}
	project, ok := f.orchestrators[sessionID]
	return project, ok, nil
}

type fakeProjects struct {
	project SubPRProject
	err     error
}

func (f fakeProjects) ProjectForPR(context.Context, string) (SubPRProject, error) {
	return f.project, f.err
}

type fakeVerdicts struct {
	blocked  bool
	running  bool
	approved bool
	err      error
	prURLs   []string
}

func (f *fakeVerdicts) ReviewStanding(_ context.Context, _ domain.SessionID, prURL, _ string) (domain.ReviewStanding, error) {
	f.prURLs = append(f.prURLs, prURL)
	return domain.ReviewStanding{Running: f.running, ChangesRequested: f.blocked, Approved: f.approved}, f.err
}

func orchCtx() context.Context { return caller.With(context.Background(), orchSession) }

func defaultProject() SubPRProject {
	return SubPRProject{ProjectID: "proj", DefaultBranch: "main", AutoMerge: true, HasRepo: true, IssuePart: true}
}

// subPRFixture is a mergeable sub-PR from a worker branch into target.
func subPRFixture(target string) (domain.PullRequest, *fakeSCMAction) {
	pr, scm := mergeableActionFixture()
	pr.SourceBranch = "feat/29-worker"
	pr.TargetBranch = target
	pr.SessionID = workerSession
	scm.observation.PR.TargetBranch = target
	scm.observation.PR.SourceBranch = pr.SourceBranch
	return pr, scm
}

func guardedService(pr domain.PullRequest, scm *fakeSCMAction, project SubPRProject, verdicts *fakeVerdicts, headChecks ports.SCMHeadChecksReader) *ActionService {
	return NewActionService(ActionDeps{
		Store:      &fakeActionStore{pr: pr, ok: true},
		Reader:     scm,
		Merger:     scm,
		Callers:    fakeCallers{orchestrators: map[string]string{orchSession: "proj"}},
		Projects:   fakeProjects{project: project},
		Verdicts:   verdicts,
		HeadChecks: headChecks,
		Clock:      func() time.Time { return mergeNow },
	})
}

func TestMerge_OrchestratorCallerCannotMergeIntoDefaultBranch(t *testing.T) {
	pr, scm := subPRFixture("main")
	svc := guardedService(pr, scm, defaultProject(), &fakeVerdicts{}, nil)
	_, err := svc.Merge(orchCtx(), MergeRequest{PRID: "42", PRURL: pr.URL, ExpectedHeadSHA: pr.HeadSHA})
	if !errors.Is(err, ErrPRDefaultBranchForbidden) || scm.mergeCalls != 0 {
		t.Fatalf("err = %v, merge calls = %d", err, scm.mergeCalls)
	}
}

// The project's configured branch is "auto"; the lookup resolves the real git
// default, and that is what the guard compares against.
func TestMerge_OrchestratorCallerCannotMergeIntoDefaultBranch_WhenConfigIsAuto(t *testing.T) {
	pr, scm := subPRFixture("trunk")
	project := defaultProject()
	project.DefaultBranch = "trunk"
	svc := guardedService(pr, scm, project, &fakeVerdicts{}, nil)
	_, err := svc.Merge(orchCtx(), MergeRequest{PRID: "42", PRURL: pr.URL, ExpectedHeadSHA: pr.HeadSHA})
	if !errors.Is(err, ErrPRDefaultBranchForbidden) || scm.mergeCalls != 0 {
		t.Fatalf("err = %v, merge calls = %d", err, scm.mergeCalls)
	}
}

func TestMerge_OrchestratorCallerFailsClosedWhenDefaultBranchUnknown(t *testing.T) {
	pr, scm := subPRFixture("main")
	project := defaultProject()
	project.DefaultBranch = ""
	svc := guardedService(pr, scm, project, &fakeVerdicts{}, nil)
	if _, err := svc.Merge(orchCtx(), MergeRequest{PRID: "42", PRURL: pr.URL, ExpectedHeadSHA: pr.HeadSHA}); !errors.Is(err, ErrPRDefaultBranchForbidden) || scm.mergeCalls != 0 {
		t.Fatalf("err = %v, merge calls = %d", err, scm.mergeCalls)
	}
	svc = NewActionService(ActionDeps{
		Store: &fakeActionStore{pr: pr, ok: true}, Reader: scm, Merger: scm,
		Callers:  fakeCallers{orchestrators: map[string]string{orchSession: "proj"}},
		Projects: fakeProjects{err: errors.New("lookup failed")},
	})
	if _, err := svc.Merge(orchCtx(), MergeRequest{PRID: "42", PRURL: pr.URL, ExpectedHeadSHA: pr.HeadSHA}); err == nil || scm.mergeCalls != 0 {
		t.Fatalf("err = %v, merge calls = %d; want fail closed", err, scm.mergeCalls)
	}
}

func TestMerge_HumanOrWorkerCallerStillMergesIntoDefaultBranch(t *testing.T) {
	for name, ctx := range map[string]context.Context{
		"desktop": context.Background(),
		"worker":  caller.With(context.Background(), workerSession),
	} {
		t.Run(name, func(t *testing.T) {
			pr, scm := subPRFixture("main")
			svc := guardedService(pr, scm, defaultProject(), &fakeVerdicts{}, nil)
			if _, err := svc.Merge(ctx, MergeRequest{PRID: "42", PRURL: pr.URL, ExpectedHeadSHA: pr.HeadSHA}); err != nil {
				t.Fatal(err)
			}
			if scm.mergeCalls != 1 {
				t.Fatalf("merge calls = %d, want 1", scm.mergeCalls)
			}
		})
	}
}

func TestMerge_OrchestratorCallerMayMergeIntoNonDefaultBranch(t *testing.T) {
	pr, scm := subPRFixture(issueBranch)
	svc := guardedService(pr, scm, defaultProject(), &fakeVerdicts{}, nil)
	if _, err := svc.Merge(orchCtx(), MergeRequest{PRID: "42", PRURL: pr.URL, ExpectedHeadSHA: pr.HeadSHA}); err != nil {
		t.Fatal(err)
	}
	if scm.mergeCalls != 1 {
		t.Fatalf("merge calls = %d, want 1", scm.mergeCalls)
	}
}
