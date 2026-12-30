package pr_test

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	prsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/pr"
)

const (
	orchBranch   = "orchestrator/mer-1/root"
	workerBranch = "orchestrator/mer-2/root"
)

// discardWorld is the cleanup world with a bare repository as the provider:
// orchestrator mer-1 and its worker mer-2 pushed branches that are not in main.
type discardWorld struct {
	*cleanupWorld
	bare      string
	down      bool
	noSCM     bool
	protected map[string]bool
	baseOf    map[string][]string // branch -> heads of open PRs into it
	asked     int                 // questions to the provider
	merged    []string            // heads of pull requests already in main
	children  []domain.WorkspaceRepoRecord
	bares     map[string]string // repository name -> its bare repository
}

func newDiscardWorld(t *testing.T) *discardWorld {
	t.Helper()
	w := &discardWorld{cleanupWorld: newCleanupWorld(t), protected: map[string]bool{}, baseOf: map[string][]string{}}
	w.bare = filepath.Join(t.TempDir(), "origin.git")
	w.git(w.repo, "init", "--bare", "-b", "main", w.bare)
	w.git(w.repo, "remote", "set-url", "origin", w.bare)
	for _, branch := range []string{workerBranch, orchBranch} {
		w.commitOn(w.repo, branch)
	}
	w.git(w.repo, "push", "origin", "main", issueBranchName, "fix/part", workerBranch, orchBranch, "mine")
	// The open pull requests of this work.
	for i := range w.prs["mer-2"] {
		w.prs["mer-2"][i].Merged = false
	}
	for i := range w.prs["mer-1"] {
		w.prs["mer-1"][i].Merged = false
	}
	for id, list := range w.prs {
		for i := range list {
			w.prs[id][i].HeadSHA = w.tip(w.repo, list[i].SourceBranch)
		}
	}
	return w
}

// commitOn adds one commit to a branch nothing has checked out.
func (w *discardWorld) commitOn(repo, branch string) string {
	w.t.Helper()
	tree := w.git(repo, "rev-parse", "refs/heads/"+branch+"^{tree}")
	sha := w.git(repo, "commit-tree", tree, "-p", "refs/heads/"+branch, "-m", "work on "+branch)
	w.git(repo, "update-ref", "refs/heads/"+branch, sha)
	return sha
}

func (w *discardWorld) tip(repo, branch string) string {
	w.t.Helper()
	return w.git(repo, "for-each-ref", "--format=%(objectname)", "refs/heads/"+branch)
}

func (w *discardWorld) ListProjects(ctx context.Context) ([]domain.ProjectRecord, error) {
	projects, err := w.cleanupWorld.ListProjects(ctx)
	if w.children != nil {
		projects[0].Kind = domain.ProjectKindWorkspace
	}
	return projects, err
}

func (w *discardWorld) ListWorkspaceRepos(context.Context, string) ([]domain.WorkspaceRepoRecord, error) {
	return w.children, nil
}

// ParseRepository reads a child repository's origin URL as its name; the
// project's own is o/r.
func (w *discardWorld) ParseRepository(origin string) (ports.SCMRepo, bool) {
	name := "r"
	if _, child := w.bares[origin]; child {
		name = origin
	}
	return ports.SCMRepo{Provider: "github", Host: "github.com", Owner: "o", Name: name, Repo: "o/" + name}, true
}

func (w *discardWorld) bareOf(repo ports.SCMRepo) string {
	if bare, ok := w.bares[repo.Name]; ok {
		return bare
	}
	return w.bare
}

func (w *discardWorld) InspectBranch(_ context.Context, repo ports.SCMRepo, branch string) (ports.SCMBranch, error) {
	w.asked++
	if w.down {
		return ports.SCMBranch{}, &net.OpError{Op: "dial", Err: errors.New("no network")}
	}
	return ports.SCMBranch{Tip: w.tip(w.bareOf(repo), branch), Default: branch == "main", Protected: w.protected[branch], BasePRs: w.baseOf[branch]}, nil
}

func (w *discardWorld) DeleteBranchAt(_ context.Context, repo ports.SCMRepo, branch, tip string) (string, error) {
	w.git(w.bareOf(repo), "update-ref", "-d", "refs/heads/"+branch, tip)
	return "", nil
}

// plan settles the deletion of the orchestrator and the given workers, or of
// its one worker when none are named.
func (w *discardWorld) plan(workers ...domain.SessionRecord) domain.BranchDiscardPlan {
	w.t.Helper()
	discard := &prsvc.BranchDiscard{
		Store: w, Git: w.ws, SCM: w, Logger: slog.New(slog.DiscardHandler),
		DefaultBranch: func(context.Context, domain.ProjectRecord) (string, error) { return "main", nil },
		SessionBranches: func(_ domain.ProjectRecord, rec domain.SessionRecord) []string {
			return []string{"orchestrator/" + string(rec.ID) + "/root"}
		},
	}
	if w.noSCM {
		discard.SCM = nil
	}
	// The worker is stopped and its folder released before this runs.
	if _, err := os.Stat(w.worktree); err == nil {
		w.git(w.repo, "worktree", "remove", "--force", w.worktree)
	}
	if workers == nil {
		workers = w.sessions[1:2]
	}
	plan, err := discard.PlanDiscard(context.Background(), w.sessions[0], workers, w.merged)
	if err != nil {
		w.t.Fatal(err)
	}
	return plan
}

func (w *discardWorld) discard() []domain.KeptBranch {
	w.t.Helper()
	return w.plan().Run(context.Background())
}

// listed maps each branch the person is told about to its commit and session.
func listed(plan domain.BranchDiscardPlan) map[string]string {
	out := map[string]string{}
	for _, b := range plan.Unmerged {
		out[strings.TrimPrefix(b.Repo+"/"+b.Branch, "/")] += b.HeadSHA + " " + string(b.SessionID)
	}
	return out
}

func (w *discardWorld) gone(branches ...string) {
	w.t.Helper()
	for _, branch := range branches {
		if w.tip(w.repo, branch) != "" {
			w.t.Errorf("%s is still on this computer", branch)
		}
		if w.tip(w.bare, branch) != "" {
			w.t.Errorf("%s is still at the provider", branch)
		}
	}
}

func keptFor(kept []domain.KeptBranch, branch string) []string {
	var reasons []string
	for _, k := range kept {
		if k.Branch == branch {
			reasons = append(reasons, k.Reason)
		}
	}
	return reasons
}

func TestDiscardDeletesEveryBranchTheOrchestratorAndItsWorkersCreated(t *testing.T) {
	w := newDiscardWorld(t)

	kept := w.discard()

	// fix/second is the worker's local copy, and orchestrator/mer-2/flaky is named after it.
	w.gone(issueBranchName, "fix/part", workerBranch, orchBranch, "fix/second", "orchestrator/mer-2/flaky")
	if len(kept) != 0 {
		t.Fatalf("kept = %+v", kept)
	}
	for _, branch := range []string{"main", "mine"} {
		if w.tip(w.bare, branch) == "" || w.tip(w.repo, branch) == "" {
			t.Errorf("%s must stay", branch)
		}
	}
	if w.tip(w.repo, "theirs") == "" {
		t.Error("the person's own branch must stay")
	}
}

func TestDiscardKeepsWhatIsNotProvenOrIsInUse(t *testing.T) {
	cases := map[string]struct {
		branch string
		reason string
		setup  func(*discardWorld)
	}{
		"claimed pull request of someone else": {"feat/theirs", domain.KeptNotCreated, func(w *discardWorld) {
			w.git(w.repo, "branch", "feat/theirs", "mine")
			w.git(w.repo, "push", "origin", "feat/theirs")
			claimed := w.pr(99, "feat/theirs", "main")
			claimed.Merged = false
			w.prs["mer-2"] = append(w.prs["mer-2"], claimed)
		}},
		"the default branch": {"main", domain.KeptDefault, func(w *discardWorld) {
			w.plans[0].IssueBranch = "main"
		}},
		"protected at the provider": {workerBranch, domain.KeptProtected, func(w *discardWorld) {
			w.protected[workerBranch] = true
		}},
		"used by another session": {workerBranch, domain.KeptInUse, func(w *discardWorld) {
			w.sessions = append(w.sessions, domain.SessionRecord{ID: "mer-9", ProjectID: "mer", Kind: domain.KindWorker,
				Metadata: domain.SessionMetadata{Branch: workerBranch}})
		}},
		"another session's pull request comes from it": {workerBranch, domain.KeptOtherPR, func(w *discardWorld) {
			w.sessions = append(w.sessions, domain.SessionRecord{ID: "mer-9", ProjectID: "mer", Kind: domain.KindWorker})
			other := w.pr(98, workerBranch, "main")
			other.Merged = false
			w.prs["mer-9"] = []domain.PullRequest{other}
		}},
		"another pull request targets it": {issueBranchName, domain.KeptOtherPR, func(w *discardWorld) {
			w.baseOf[issueBranchName] = []string{"feat/someone"}
		}},
		"another orchestrator's plan records it": {issueBranchName, domain.KeptInUse, func(w *discardWorld) {
			w.plans = append(w.plans, domain.WorkflowPlan{ProjectID: "mer", OrchestratorSessionID: "mer-7", IssueBranch: issueBranchName})
		}},
		"checked out by the person": {workerBranch, domain.KeptCheckedOut, func(w *discardWorld) {
			w.git(w.repo, "checkout", workerBranch)
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := newDiscardWorld(t)
			tc.setup(w)
			before := [2]string{w.tip(w.repo, tc.branch), w.tip(w.bare, tc.branch)}

			kept := w.discard()

			if after := [2]string{w.tip(w.repo, tc.branch), w.tip(w.bare, tc.branch)}; after != before {
				t.Fatalf("%s changed: %v -> %v", tc.branch, before, after)
			}
			if !slices.Contains(keptFor(kept, tc.branch), tc.reason) {
				t.Fatalf("kept = %+v, want %s: %s", kept, tc.branch, tc.reason)
			}
		})
	}
}

func TestDiscardKeepsABranchSomeoneElsePushedTo(t *testing.T) {
	w := newDiscardWorld(t)
	other := filepath.Join(t.TempDir(), "other")
	w.git(w.repo, "clone", w.bare, other)
	w.git(other, "checkout", workerBranch)
	w.git(other, "commit", "--allow-empty", "-m", "pushed by someone else")
	run := w.plan().Run
	w.git(other, "push", "origin", workerBranch)
	pushed := w.tip(w.bare, workerBranch)

	kept := run(context.Background())

	if w.tip(w.bare, workerBranch) != pushed || w.tip(w.repo, workerBranch) == "" {
		t.Fatal("a branch with new commits must stay on both sides")
	}
	if !slices.Contains(keptFor(kept, workerBranch), domain.KeptNewCommits) {
		t.Fatalf("kept = %+v", kept)
	}
	w.gone(orchBranch, "fix/part")
	// Its issue branch is not held back by that one.
	w.gone(issueBranchName)
}

func TestDiscardWithoutConnectionFreesTheComputerAndSaysWhatStayed(t *testing.T) {
	for name, setup := range map[string]func(*discardWorld){
		"the provider does not answer": func(w *discardWorld) { w.down = true },
		"no provider is connected":     func(w *discardWorld) { w.noSCM = true },
	} {
		t.Run(name, func(t *testing.T) {
			w := newDiscardWorld(t)
			w.git(w.repo, "branch", "orchestrator/mer-2/never-pushed", "main")
			setup(w)

			kept := w.discard()

			for _, branch := range []string{issueBranchName, "fix/part", workerBranch, orchBranch, "orchestrator/mer-2/never-pushed"} {
				if w.tip(w.repo, branch) != "" {
					t.Errorf("%s is still on this computer", branch)
				}
			}
			var remote []string
			for _, k := range kept {
				if !k.Remote || k.Reason != domain.KeptUnreachable && k.Reason != domain.KeptNoProvider {
					t.Errorf("unexpected kept %+v", k)
				}
				remote = append(remote, k.Branch)
			}
			slices.Sort(remote)
			want := []string{issueBranchName, "fix/part", orchBranch, workerBranch}
			slices.Sort(want)
			if !slices.Equal(remote, want) {
				t.Fatalf("left at the provider = %v, want %v", remote, want)
			}
		})
	}
}

func TestDiscardCanBeRepeated(t *testing.T) {
	w := newDiscardWorld(t)
	run := w.plan().Run
	run(context.Background())

	if kept := run(context.Background()); len(kept) != 0 {
		t.Fatalf("the same plan again kept %+v", kept)
	}
	if kept := w.discard(); len(kept) != 0 {
		t.Fatalf("a new plan kept %+v", kept)
	}
	if w.tip(w.repo, "mine") == "" || w.tip(w.bare, "mine") == "" {
		t.Fatal("repeating deleted too much")
	}
}

func TestDiscardListsEveryUnintegratedBranchItWouldDelete(t *testing.T) {
	w := newDiscardWorld(t)

	got := listed(w.plan())

	want := map[string]string{}
	for branch, session := range map[string]string{
		issueBranchName: "mer-1", orchBranch: "mer-1",
		"fix/part": "mer-2", "fix/second": "mer-2", workerBranch: "mer-2", "orchestrator/mer-2/flaky": "mer-2",
	} {
		want[branch] = w.tip(w.repo, branch) + " " + session
	}
	if !maps.Equal(got, want) {
		t.Fatalf("listed = %v\nwant %v", got, want)
	}
}

func TestDiscardListsBranchesNoSessionHasOpen(t *testing.T) {
	cases := map[string]struct {
		branch, session string
		setup           func(*discardWorld)
		workers         []domain.SessionRecord
	}{
		// Its pieces are in it, no final pull request, and its workers are gone.
		"the issue branch": {issueBranchName, "mer-1", func(w *discardWorld) {
			w.prs["mer-1"] = nil
			w.sessions = w.sessions[:1]
		}, []domain.SessionRecord{}},
		"a second branch of a worker": {"orchestrator/mer-2/second", "mer-2", func(w *discardWorld) {
			w.git(w.repo, "branch", "orchestrator/mer-2/second", workerBranch)
		}, nil},
		"a pull request closed without merging": {"feat/closed", "mer-2", func(w *discardWorld) {
			w.git(w.repo, "branch", "feat/closed", workerBranch)
			closed := w.pr(30, "feat/closed", "main")
			closed.Merged, closed.Closed, closed.HeadSHA = false, true, w.tip(w.repo, "feat/closed")
			w.prs["mer-2"] = append(w.prs["mer-2"], closed)
			w.reported["mer-2"] = append(w.reported["mer-2"], closed.URL)
		}, nil},
		// Known only as origin's: it was never shown, so it is not taken as seen.
		"a branch only at the provider": {"orchestrator/mer-2/pushed", "mer-2", func(w *discardWorld) {
			w.git(w.repo, "push", "origin", workerBranch+":refs/heads/orchestrator/mer-2/pushed")
		}, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := newDiscardWorld(t)
			tc.setup(w)
			tip := w.tip(w.repo, tc.branch)
			if tip == "" {
				tip = w.tip(w.bare, tc.branch)
			}

			plan := w.plan(tc.workers...)

			if got := listed(plan)[tc.branch]; got != tip+" "+tc.session {
				t.Fatalf("listed %s = %q, want %s %s", tc.branch, got, tip, tc.session)
			}
			plan.Run(context.Background())
			w.gone(tc.branch)
		})
	}
}

func TestDiscardDeletesAnIntegratedBranchWithoutAskingAboutIt(t *testing.T) {
	for name, integrate := range map[string]func(*discardWorld, string){
		"merged": func(w *discardWorld, tip string) {
			w.git(w.repo, "update-ref", "refs/heads/main", tip)
			w.git(w.repo, "push", "origin", "main")
		},
		"squashed": func(w *discardWorld, tip string) { w.merged = []string{tip} },
	} {
		t.Run(name, func(t *testing.T) {
			w := newDiscardWorld(t)
			integrate(w, w.tip(w.repo, workerBranch))

			plan := w.plan()

			if got := listed(plan)[workerBranch]; got != "" {
				t.Fatalf("an integrated branch was listed: %s", got)
			}
			plan.Run(context.Background())
			w.gone(workerBranch)
		})
	}
}

func TestDiscardKeepsACommitMadeAfterTheList(t *testing.T) {
	w := newDiscardWorld(t)
	plan := w.plan()
	after := w.commitOn(w.repo, workerBranch)

	kept := plan.Run(context.Background())

	if w.tip(w.repo, workerBranch) != after || w.tip(w.bare, workerBranch) == "" {
		t.Fatal("a commit nobody was told about was deleted")
	}
	if !slices.Contains(keptFor(kept, workerBranch), domain.KeptNewCommits) {
		t.Fatalf("kept = %+v", kept)
	}
}

func TestDiscardStopsAskingAProviderItCannotReach(t *testing.T) {
	w := newDiscardWorld(t)
	w.down = true

	kept := w.discard()

	if w.asked != 1 || len(kept) != 4 {
		t.Fatalf("asked %d times, kept = %+v", w.asked, kept)
	}
}

func TestDiscardInAProjectOfSeveralRepositories(t *testing.T) {
	w := newDiscardWorld(t)
	child := filepath.Join(w.repo, "api")
	bare := filepath.Join(t.TempDir(), "api.git")
	w.git(w.repo, "init", "--bare", "-b", "main", bare)
	w.git(w.repo, "init", "-b", "main", child)
	w.git(child, "commit", "--allow-empty", "-m", "seed")
	w.git(child, "remote", "add", "origin", bare)
	w.children = []domain.WorkspaceRepoRecord{{Name: "api", RelativePath: "api", RepoOriginURL: "api", DefaultBranch: "main"}}
	w.bares = map[string]string{"api": bare}
	// The worker's branch of the same name in both; fix/part only in the root
	// is theirs, and the child's is somebody else's.
	for _, branch := range []string{workerBranch, "fix/part"} {
		w.git(child, "branch", branch)
		w.commitOn(child, branch)
		w.git(child, "push", "origin", branch)
	}

	w.discard()

	w.gone(workerBranch, "fix/part")
	for _, repo := range []string{child, bare} {
		if w.tip(repo, workerBranch) != "" {
			t.Errorf("the worker's branch stayed in %s", repo)
		}
		if w.tip(repo, "fix/part") == "" {
			t.Errorf("a branch of nobody's was deleted in %s", repo)
		}
	}
}
