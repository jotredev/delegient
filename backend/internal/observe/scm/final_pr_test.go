package scm

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestPoll_AttributesFinalPRToTheOrchestratorOfItsPlan(t *testing.T) {
	const url = "https://github.com/o/r/pull/9"
	plan := domain.WorkflowPlan{ProjectID: "p", OrchestratorSessionID: "p-orch", IssueBranch: "feat/19-x", DefaultBranch: "main"}
	withURL := plan
	withURL.FinalPRURL = url
	noDefault := plan
	noDefault.DefaultBranch = ""
	orch := domain.SessionRecord{ID: "p-orch", ProjectID: "p", Kind: domain.KindOrchestrator, Metadata: domain.SessionMetadata{Branch: "orchestrator/p-orch"}}
	worker := domain.SessionRecord{ID: "p-1", ProjectID: "p", Kind: domain.KindWorker, Metadata: domain.SessionMetadata{Branch: "feat"}}

	final := ports.SCMPRObservation{URL: url, Number: 9, Draft: true, SourceBranch: "feat/19-x", HeadRepo: "o/r", TargetBranch: "main", HeadSHA: "sha9"}
	other := final
	other.URL, other.Number = "https://github.com/o/r/pull/8", 8
	toBranch := final
	toBranch.TargetBranch = "release"
	fork := final
	fork.HeadRepo = "someone/r"
	ordinary := final
	ordinary.SourceBranch = "feat"

	tests := []struct {
		name    string
		plans   []domain.WorkflowPlan
		pr      ports.SCMPRObservation
		tracked bool
		want    domain.SessionID // "" means the PR is not attributed
	}{
		{name: "issue branch into the default branch", plans: []domain.WorkflowPlan{plan}, pr: final, want: "p-orch"},
		{name: "project default branch when the plan names none", plans: []domain.WorkflowPlan{noDefault}, pr: final, want: "p-orch"},
		{name: "registered URL beats a branch-name match", plans: []domain.WorkflowPlan{withURL}, pr: final, want: "p-orch"},
		{name: "plan beats the worker that owns the branch name", plans: []domain.WorkflowPlan{plan}, pr: final, want: "p-orch"},
		{name: "another PR of the branch when the plan names one", plans: []domain.WorkflowPlan{withURL}, pr: other, want: "p-1"},
		{name: "issue branch into another branch", plans: []domain.WorkflowPlan{plan}, pr: toBranch, want: "p-1"},
		{name: "head in a fork", plans: []domain.WorkflowPlan{plan}, pr: fork},
		{name: "PR without a plan", plans: []domain.WorkflowPlan{plan}, pr: ordinary, want: "p-1"},
		{name: "no plans at all", pr: final, want: "p-1"},
		{name: "PR a live session already claimed stays with it", plans: []domain.WorkflowPlan{plan}, pr: final, tracked: true, want: "p-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := testStoreWithSession()
			// The worker's branch namespace also covers the issue branch.
			store.sessions = []domain.SessionRecord{worker, orch}
			store.projects["p"] = domain.ProjectRecord{ID: "p", RepoOriginURL: "https://github.com/o/r.git", Config: domain.ProjectConfig{DefaultBranch: "main"}}
			store.plans = tt.plans
			if tt.tracked {
				store.prs["p-1"] = []domain.PullRequest{{URL: url, Number: 9, SessionID: "p-1", Provider: "github", Host: "github.com", Repo: "o/r", SourceBranch: "feat/19-x", TargetBranch: "main"}}
			}
			provider := &fakeProvider{
				repoGuards: map[string]ports.SCMGuardResult{prKey(testRepo, 0): {ETag: "v2"}},
				openPRs:    map[string][]ports.SCMPRObservation{prKey(testRepo, 0): {tt.pr}},
			}
			if err := newTestObserver(store, provider, &fakeLifecycle{}, time.Unix(1, 0).UTC()).Poll(context.Background()); err != nil {
				t.Fatal(err)
			}
			var got domain.SessionID
			for _, write := range store.writes {
				if write.pr.Number == tt.pr.Number {
					got = write.pr.SessionID
					break
				}
			}
			if got != tt.want {
				t.Fatalf("attributed to %q, want %q", got, tt.want)
			}
		})
	}
}

// etagProvider answers the PR-list guard the way GitHub does: NotModified when
// the caller already holds the current ETag.
type etagProvider struct{ *fakeProvider }

func (p etagProvider) RepoPRListGuard(ctx context.Context, repo ports.SCMRepo, etag string) (ports.SCMGuardResult, error) {
	res, err := p.fakeProvider.RepoPRListGuard(ctx, repo, etag)
	res.NotModified = etag == res.ETag
	return res, err
}

func finalPRFixture(defaultBranch string) (*fakeStore, *fakeProvider) {
	store := testStoreWithSession()
	store.sessions = []domain.SessionRecord{{ID: "p-orch", ProjectID: "p", Kind: domain.KindOrchestrator, Metadata: domain.SessionMetadata{Branch: "orchestrator/p-orch"}}}
	store.projects["p"] = domain.ProjectRecord{ID: "p", RepoOriginURL: "https://github.com/o/r.git", Config: domain.ProjectConfig{DefaultBranch: defaultBranch}}
	pr := ports.SCMPRObservation{URL: "https://github.com/o/r/pull/9", Number: 9, Draft: true, SourceBranch: "feat/19-x", HeadRepo: "o/r", TargetBranch: "main", HeadSHA: "sha9"}
	provider := &fakeProvider{
		repoGuards: map[string]ports.SCMGuardResult{prKey(testRepo, 0): {ETag: "v2"}},
		openPRs:    map[string][]ports.SCMPRObservation{prKey(testRepo, 0): {pr}},
	}
	return store, provider
}

func attributedTo(store *fakeStore) domain.SessionID {
	for _, write := range store.writes {
		if write.pr.Number == 9 {
			return write.pr.SessionID
		}
	}
	return ""
}

func TestPoll_LinksAnAlreadyListedFinalPRWhenItsPlanIsRegistered(t *testing.T) {
	store, fake := finalPRFixture("main")
	observer := newTestObserver(store, fake, &fakeLifecycle{}, time.Unix(1, 0).UTC())
	observer.provider = etagProvider{fake}
	poll := func() {
		t.Helper()
		if err := observer.Poll(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	poll()
	poll()
	if got := attributedTo(store); got != "" {
		t.Fatalf("attributed to %q before the plan exists", got)
	}
	if fake.listCalls != 1 {
		t.Fatalf("list calls = %d, want the unchanged list skipped", fake.listCalls)
	}
	store.plans = []domain.WorkflowPlan{{ProjectID: "p", OrchestratorSessionID: "p-orch", IssueBranch: "feat/19-x", FinalPRURL: "https://github.com/o/r/pull/9"}}
	poll()
	if got := attributedTo(store); got != "p-orch" {
		t.Fatalf("attributed to %q after the plan was registered", got)
	}
	calls := fake.listCalls
	poll()
	if fake.listCalls != calls {
		t.Fatalf("an unchanged plan listed again: %d -> %d", calls, fake.listCalls)
	}
}

func TestPoll_ResolvesAnAutomaticDefaultBranchForTheFinalPR(t *testing.T) {
	store, fake := finalPRFixture("auto")
	store.plans = []domain.WorkflowPlan{{ProjectID: "p", OrchestratorSessionID: "p-orch", IssueBranch: "feat/19-x"}}
	observer := newTestObserver(store, fake, &fakeLifecycle{}, time.Unix(1, 0).UTC())
	observer.defaultBranch = func(context.Context, domain.ProjectRecord) (string, error) { return "main", nil }
	if err := observer.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := attributedTo(store); got != "p-orch" {
		t.Fatalf("attributed to %q, want the orchestrator", got)
	}
}
