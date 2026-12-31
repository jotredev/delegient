package scm

import (
	"context"
	"errors"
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

// backfillStore is a store that also knows which PRs are already recorded.
type backfillStore struct{ *fakeStore }

func (s backfillStore) GetPR(_ context.Context, url string) (domain.PullRequest, bool, error) {
	for _, write := range s.writes {
		if write.pr.URL == url {
			return write.pr, true, nil
		}
	}
	for _, prs := range s.prs {
		for _, pr := range prs {
			if pr.URL == url {
				return pr, true, nil
			}
		}
	}
	return domain.PullRequest{}, false, nil
}

func TestPoll_RecordsAMergedFinalPRThatWasNeverTracked(t *testing.T) {
	const url = "https://github.com/o/r/pull/9"
	merged := ports.SCMObservation{Fetched: true, Provider: "github", Host: "github.com", Repo: "o/r",
		PR: ports.SCMPRObservation{URL: url, Number: 9, Merged: true, SourceBranch: "feat/19-x", TargetBranch: "main", HeadSHA: "sha9"}}
	open := merged
	open.PR.Merged = false
	closed := open
	closed.PR.Closed = true
	tests := []struct {
		name       string
		obs        ports.SCMObservation
		url        string
		terminated bool
		noLive     bool // every session is closed
		archived   bool
		recorded   bool
		want       bool
	}{
		{name: "merged final PR", obs: merged, url: url, want: true},
		{name: "orchestrator already closed", obs: merged, url: url, terminated: true, want: true},
		{name: "no live session at all", obs: merged, url: url, terminated: true, noLive: true, want: true},
		{name: "closed without merging", obs: closed, url: url, want: true},
		{name: "still open is left to discovery", obs: open, url: url},
		{name: "already recorded", obs: merged, url: url, recorded: true},
		{name: "archived project", obs: merged, url: url, terminated: true, noLive: true, archived: true},
		{name: "another repository", obs: merged, url: "https://github.com/x/y/pull/9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := testStoreWithSession()
			store.sessions = []domain.SessionRecord{
				{ID: "p-orch", ProjectID: "p", Kind: domain.KindOrchestrator, IsTerminated: tt.terminated, TerminateOnPRMerge: true, Metadata: domain.SessionMetadata{Branch: "orchestrator/p-orch"}},
				{ID: "p-1", ProjectID: "p", Kind: domain.KindWorker, IsTerminated: tt.noLive, Metadata: domain.SessionMetadata{Branch: "other"}},
			}
			project := domain.ProjectRecord{ID: "p", RepoOriginURL: "https://github.com/o/r.git"}
			if tt.archived {
				project.ArchivedAt = time.Unix(1, 0).UTC()
			}
			store.projects["p"] = project
			store.plans = []domain.WorkflowPlan{{ProjectID: "p", OrchestratorSessionID: "p-orch", IssueBranch: "feat/19-x", DefaultBranch: "main", FinalPRURL: tt.url}}
			if tt.recorded {
				store.prs["p-1"] = []domain.PullRequest{{URL: url, Number: 9, SessionID: "p-1", Merged: true, Provider: "github", Host: "github.com", Repo: "o/r"}}
			}
			provider := &fakeProvider{
				repoGuards:   map[string]ports.SCMGuardResult{prKey(testRepo, 0): {ETag: "v2"}},
				observations: map[string]ports.SCMObservation{prKey(testRepo, 9): tt.obs},
			}
			lc := &fakeLifecycle{}
			observer := newTestObserver(store, provider, lc, time.Unix(1, 0).UTC())
			observer.store = backfillStore{store}
			for range 2 {
				if err := observer.Poll(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			var written []fakeWrite
			for _, w := range store.writes {
				if w.pr.Number == 9 {
					written = append(written, w)
				}
			}
			if tt.archived && len(provider.fetchBatches) != 0 {
				t.Fatalf("fetches = %d, want none for an archived project", len(provider.fetchBatches))
			}
			if !tt.want {
				if len(written) != 0 {
					t.Fatalf("writes = %+v, want none", written)
				}
				return
			}
			if len(written) != 1 || written[0].pr.SessionID != "p-orch" || written[0].pr.Merged != tt.obs.PR.Merged || written[0].pr.Closed != tt.obs.PR.Closed {
				t.Fatalf("writes = %+v, want the settled PR once under the orchestrator", written)
			}
			if len(provider.fetchBatches) != 1 {
				t.Fatalf("fetches = %d, want one", len(provider.fetchBatches))
			}
			if len(lc.observed) != 0 {
				t.Fatalf("lifecycle saw %+v, want silence", lc.observed)
			}
		})
	}
}

func TestPoll_PastFinalPRsBackOffWhenRateLimited(t *testing.T) {
	limited := &testRateLimitError{retryAfter: 2 * time.Minute}
	for name, provider := range map[string]*fakeProvider{
		"batch error": {fetchErr: limited},
		"per-observation error": {observations: map[string]ports.SCMObservation{
			prKey(testRepo, 9):  {Provider: "github", Error: limited},
			prKey(testRepo, 10): {Provider: "github", Error: limited},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			store := testStoreWithSession()
			store.sessions = []domain.SessionRecord{{ID: "p-orch", ProjectID: "p", Kind: domain.KindOrchestrator, IsTerminated: true}}
			store.projects["p"] = domain.ProjectRecord{ID: "p", RepoOriginURL: "https://github.com/o/r.git"}
			for _, url := range []string{"https://github.com/o/r/pull/9", "https://github.com/o/r/pull/10"} {
				store.plans = append(store.plans, domain.WorkflowPlan{ProjectID: "p", OrchestratorSessionID: "p-orch", FinalPRURL: url})
			}
			observer := newTestObserver(store, provider, &fakeLifecycle{}, time.Unix(1, 0).UTC())
			observer.store = backfillStore{store}
			for range 2 {
				if err := observer.Poll(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			if len(provider.fetchBatches) != 1 {
				t.Fatalf("fetches = %d, want one until the cooldown ends", len(provider.fetchBatches))
			}
		})
	}
}

func TestPoll_PastFinalPRIsAskedForAgainAfterAFailedRead(t *testing.T) {
	const url = "https://github.com/o/r/pull/9"
	store := testStoreWithSession()
	store.sessions = []domain.SessionRecord{{ID: "p-orch", ProjectID: "p", Kind: domain.KindOrchestrator, IsTerminated: true}}
	store.projects["p"] = domain.ProjectRecord{ID: "p", RepoOriginURL: "https://github.com/o/r.git"}
	store.plans = []domain.WorkflowPlan{{ProjectID: "p", OrchestratorSessionID: "p-orch", FinalPRURL: url}}
	provider := &fakeProvider{
		fetchErr: errors.New("transient fetch failure"),
		observations: map[string]ports.SCMObservation{prKey(testRepo, 9): {Fetched: true, Provider: "github", Host: "github.com", Repo: "o/r",
			PR: ports.SCMPRObservation{URL: url, Number: 9, Merged: true, HeadSHA: "sha9"}}},
	}
	observer := newTestObserver(store, provider, &fakeLifecycle{}, time.Unix(1, 0).UTC())
	observer.store = backfillStore{store}
	if err := observer.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.writes) != 0 {
		t.Fatalf("writes after a failed read = %+v, want none", store.writes)
	}
	provider.mu.Lock()
	provider.fetchErr = nil
	provider.mu.Unlock()
	if err := observer.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.writes) != 1 || store.writes[0].pr.URL != url || !store.writes[0].pr.Merged {
		t.Fatalf("writes = %+v, want the merged PR recorded on the later poll", store.writes)
	}
}

// The orchestrator's one-worker steps: register the plan with no issue branch,
// let the worker's PR be listed, then name it as finalPrUrl. A PR already
// recorded is not rediscovered, so it stays with the worker.
func TestPoll_NamingAWorkersPRAsFinalPRLaterLeavesItWithTheWorker(t *testing.T) {
	const url = "https://github.com/o/r/pull/9"
	store, fake := finalPRFixture("main")
	store.sessions = append(store.sessions, domain.SessionRecord{ID: "p-1", ProjectID: "p", Kind: domain.KindWorker, Metadata: domain.SessionMetadata{Branch: "feat/19-x"}})
	plan := domain.WorkflowPlan{ProjectID: "p", OrchestratorSessionID: "p-orch", DefaultBranch: "main"}
	store.plans = []domain.WorkflowPlan{plan}
	observer := newTestObserver(store, fake, &fakeLifecycle{}, time.Unix(1, 0).UTC())
	if err := observer.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := attributedTo(store); got != "p-1" {
		t.Fatalf("attributed to %q, want the worker", got)
	}
	store.prs["p-1"] = []domain.PullRequest{store.writes[len(store.writes)-1].pr}
	plan.FinalPRURL = url
	store.plans = []domain.WorkflowPlan{plan}
	store.writes = nil
	observer.store = backfillStore{store}
	if err := observer.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, write := range store.writes {
		if write.pr.Number == 9 && write.pr.SessionID != "p-1" {
			t.Fatalf("PR moved to %q", write.pr.SessionID)
		}
	}
}
