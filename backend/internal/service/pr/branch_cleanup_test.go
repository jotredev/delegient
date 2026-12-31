package pr_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/workspace/gitworktree"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	prsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/pr"
)

const issueBranchName = "feat/1-thing"

var workerStarted = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// cleanupWorld is a temporary repository with a merged final PR: the worker
// mer-2 built one part in its own folder, and the orchestrator mer-1 owns the
// final PR. Its methods stand in for the store, GitHub and the session manager.
type cleanupWorld struct {
	created      map[domain.SessionID]string
	renamedFrom  map[domain.SessionID]string
	savedNotices map[string]string
	saveErr      error
	messageIDs   []string
	t            *testing.T
	repo         string
	worktree     string
	ws           *gitworktree.Workspace
	head         string
	heads        map[int]string // last commit of a pull request other than head

	sessions []domain.SessionRecord
	prs      map[domain.SessionID][]domain.PullRequest
	plans    []domain.WorkflowPlan
	progress map[string][2]bool

	remote    map[string]string // branches on GitHub -> why they cannot be deleted
	githubErr error
	killed    []domain.SessionID
	notices   []string
	onList    func()                        // what happens right after the pass read the sessions
	reported  map[domain.SessionID][]string // pull requests a session reported creating
}

func (w *cleanupWorld) git(dir string, args ...string) string {
	w.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=a@b.c", "-c", "user.name=a", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		w.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (w *cleanupWorld) localBranches() []string {
	return strings.Fields(w.git(w.repo, "for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads"))
}

func newCleanupWorld(t *testing.T) *cleanupWorld {
	t.Helper()
	tmp := t.TempDir()
	w := &cleanupWorld{t: t, repo: filepath.Join(tmp, "repo"), prs: map[domain.SessionID][]domain.PullRequest{}, progress: map[string][2]bool{}}
	managed := filepath.Join(tmp, "managed")
	w.worktree = filepath.Join(managed, "mer", "mer-2")
	if err := os.MkdirAll(w.repo, 0o755); err != nil {
		t.Fatal(err)
	}
	ws, err := gitworktree.New(gitworktree.Options{ManagedRoot: managed, RepoResolver: gitworktree.StaticRepoResolver{"mer": w.repo}})
	if err != nil {
		t.Fatal(err)
	}
	w.ws = ws

	w.git(w.repo, "init", "-b", "main")
	w.git(w.repo, "commit", "--allow-empty", "-m", "seed")
	w.git(w.repo, "branch", issueBranchName)
	// The worker pushed two branches, and its session records a local copy
	// that follows one of them.
	w.git(w.repo, "worktree", "add", "-b", "fix/part", w.worktree, issueBranchName)
	w.git(w.worktree, "commit", "--allow-empty", "-m", "part")
	w.git(w.repo, "branch", "fix/second", "fix/part")
	w.git(w.repo, "remote", "add", "origin", w.repo)
	w.git(w.repo, "config", "branch.fix/second.remote", "origin")
	w.git(w.repo, "branch", "orchestrator/mer-2/flaky", "fix/part")
	w.git(w.repo, "config", "branch.fix/second.merge", "refs/heads/orchestrator/mer-2/flaky")
	w.git(w.repo, "branch", "orchestrator/mer-2/root", "main")
	w.git(w.repo, "branch", "-f", issueBranchName, "fix/part")
	w.head = w.git(w.repo, "rev-parse", issueBranchName)
	// Branches that are nobody's to delete.
	w.git(w.repo, "branch", "mine", "main")
	// The person's own copy of the issue branch.
	w.git(w.repo, "branch", "theirs", "fix/part")
	w.git(w.repo, "config", "branch.theirs.remote", "origin")
	w.git(w.repo, "config", "branch.theirs.merge", "refs/heads/"+issueBranchName)
	w.git(w.repo, "branch", "orchestrator/mer-1/root", "main")

	w.sessions = []domain.SessionRecord{
		{ID: "mer-1", ProjectID: "mer", Kind: domain.KindOrchestrator, Metadata: domain.SessionMetadata{Branch: "orchestrator/mer-1/root"}},
		{ID: "mer-2", ProjectID: "mer", Kind: domain.KindWorker, CreatedAt: workerStarted, TerminateOnPRMerge: true, AutoInjectCI: true, AutoInjectReview: true,
			Activity: domain.Activity{State: domain.ActivityIdle},
			Metadata: domain.SessionMetadata{Branch: "fix/second", WorkspacePath: w.worktree}},
	}
	w.prs["mer-1"] = []domain.PullRequest{w.pr(10, issueBranchName, "main")}
	w.prs["mer-2"] = []domain.PullRequest{w.pr(11, "fix/part", issueBranchName)}
	w.plans = []domain.WorkflowPlan{{FinalPRURL: "https://github.com/o/r/pull/" + issueBranchName, ProjectID: "mer", OrchestratorSessionID: "mer-1", IssueBranch: issueBranchName,
		Nodes: []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker, WorkerSessionID: "mer-2"}}}}
	w.remote = map[string]string{issueBranchName: "", "fix/part": ""}
	w.reportCreated()
	// Spawning mer-2 created its local branch.
	w.created = map[domain.SessionID]string{"mer-2": "fix/second"}
	w.renamedFrom = map[domain.SessionID]string{}
	return w
}

func (w *cleanupWorld) pr(number int, source, target string) domain.PullRequest {
	return domain.PullRequest{URL: "https://github.com/o/r/pull/" + source, Number: number, Merged: true,
		Provider: "github", Host: "github.com", Repo: "o/r", SourceBranch: source, TargetBranch: target,
		CreatedAtProvider: workerStarted.Add(time.Hour),
		MergedAtProvider:  workerStarted.Add(2 * time.Hour)}
}

// direct turns the world into a lone worker whose pull requests go straight
// into the default branch.
func (w *cleanupWorld) direct(sources ...string) {
	w.plans, w.prs["mer-1"], w.prs["mer-2"] = nil, nil, nil
	w.remote = map[string]string{}
	for i, source := range sources {
		w.prs["mer-2"] = append(w.prs["mer-2"], w.pr(11+i, source, "main"))
		w.remote[source] = ""
	}
}

func (w *cleanupWorld) reportCreated() {
	w.reported = map[domain.SessionID][]string{}
	for _, pr := range w.prs["mer-2"] {
		w.reported["mer-2"] = append(w.reported["mer-2"], pr.URL)
	}
}

func (w *cleanupWorld) cleaner() *prsvc.BranchCleanup {
	return &prsvc.BranchCleanup{
		Store: w, SCM: w, Git: w.ws, Sessions: w, Messenger: w,
		DefaultBranch: func(context.Context, domain.ProjectRecord) (string, error) { return "main", nil },
		Logger:        slog.New(slog.DiscardHandler),
		SessionBranch: func(id domain.SessionID) string { return "orchestrator/" + string(id) + "/root" },
	}
}

func (w *cleanupWorld) run() { w.cleaner().Run(context.Background()) }

func (w *cleanupWorld) ListProjects(context.Context) ([]domain.ProjectRecord, error) {
	return []domain.ProjectRecord{{ID: "mer", Path: w.repo}}, nil
}
func (w *cleanupWorld) ListAllSessions(context.Context) ([]domain.SessionRecord, error) {
	read := slices.Clone(w.sessions)
	if w.onList != nil {
		w.onList()
	}
	return read, nil
}
func (w *cleanupWorld) GetSession(_ context.Context, id domain.SessionID) (domain.SessionRecord, bool, error) {
	return *w.session(id), true, nil
}
func (w *cleanupWorld) ListReportedPRURLs(_ context.Context, id domain.SessionID) ([]string, error) {
	return w.reported[id], nil
}
func (w *cleanupWorld) GetSessionCreatedBranch(_ context.Context, id domain.SessionID) (string, error) {
	return w.created[id], nil
}
func (w *cleanupWorld) GetSessionRenamedBranch(_ context.Context, id domain.SessionID) (string, error) {
	return w.renamedFrom[id], nil
}
func (w *cleanupWorld) ListPRsBySession(_ context.Context, id domain.SessionID) ([]domain.PullRequest, error) {
	return w.prs[id], nil
}
func (w *cleanupWorld) ListWorkflowPlans(context.Context, domain.ProjectID) ([]domain.WorkflowPlan, error) {
	return w.plans, nil
}
func (w *cleanupWorld) GetBranchCleanup(_ context.Context, url string) (bool, bool, string, error) {
	return w.progress[url][0], w.progress[url][1], w.savedNotices[url], nil
}
func (w *cleanupWorld) SaveBranchCleanupNotice(_ context.Context, url, notice string, _ time.Time) error {
	if w.savedNotices == nil {
		w.savedNotices = map[string]string{}
	}
	w.savedNotices[url] = notice
	return nil
}
func (w *cleanupWorld) SaveBranchCleanup(_ context.Context, url string, done, notified bool, _ time.Time) error {
	if err := w.saveErr; err != nil {
		w.saveErr = nil
		return err
	}
	w.progress[url] = [2]bool{done, notified}
	return nil
}

func (w *cleanupWorld) MergedPR(_ context.Context, ref ports.SCMPRRef) (ports.SCMMergedPR, error) {
	for _, prs := range w.prs {
		for _, pr := range prs {
			if pr.Number == ref.Number {
				head := w.head
				if other := w.heads[pr.Number]; other != "" {
					head = other
				}
				return ports.SCMMergedPR{Merged: pr.Merged, HeadSHA: head, BaseBranch: pr.TargetBranch}, w.githubErr
			}
		}
	}
	return ports.SCMMergedPR{}, errors.New("unknown pull request")
}
func (w *cleanupWorld) DeleteMergedBranch(_ context.Context, _ ports.SCMRepo, branch, _ string) (string, error) {
	if w.githubErr != nil {
		return "", w.githubErr
	}
	kept := w.remote[branch]
	if kept == "" {
		delete(w.remote, branch)
	}
	return kept, nil
}

func (w *cleanupWorld) session(id domain.SessionID) *domain.SessionRecord {
	i := slices.IndexFunc(w.sessions, func(s domain.SessionRecord) bool { return s.ID == id })
	return &w.sessions[i]
}
func (w *cleanupWorld) Kill(ctx context.Context, id domain.SessionID) (bool, error) {
	w.killed = append(w.killed, id)
	w.session(id).IsTerminated = true
	_, err := w.CleanupSession(ctx, id)
	return true, err
}
func (w *cleanupWorld) CleanupSession(ctx context.Context, id domain.SessionID) (string, error) {
	rec := w.session(id)
	if _, err := os.Stat(rec.Metadata.WorkspacePath); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return "", w.ws.Destroy(ctx, ports.WorkspaceInfo{Path: rec.Metadata.WorkspacePath, ProjectID: rec.ProjectID, SessionID: id})
}
func (w *cleanupWorld) Send(ctx context.Context, id domain.SessionID, message string) error {
	w.messageIDs = append(w.messageIDs, ports.ClientMessageIDFromContext(ctx))
	w.notices = append(w.notices, string(id)+": "+message)
	return nil
}

func (w *cleanupWorld) wantBranches(local []string, remote []string) {
	w.t.Helper()
	got := w.localBranches()
	slices.Sort(got)
	slices.Sort(local)
	if !slices.Equal(got, local) {
		w.t.Errorf("local branches = %v, want %v", got, local)
	}
	gotRemote := []string{}
	for branch := range w.remote {
		gotRemote = append(gotRemote, branch)
	}
	slices.Sort(gotRemote)
	slices.Sort(remote)
	if !slices.Equal(gotRemote, remote) {
		w.t.Errorf("GitHub branches = %v, want %v", gotRemote, remote)
	}
}

var (
	everyLocal = []string{"main", "mine", "theirs", "orchestrator/mer-1/root", "orchestrator/mer-2/root",
		"orchestrator/mer-2/flaky", "fix/part", "fix/second", issueBranchName}
	keptLocal   = []string{"main", "mine", "theirs", "orchestrator/mer-1/root"}
	everyRemote = []string{"fix/part", issueBranchName}
)

func TestBranchCleanup_MergedFinalPRDeletesIssueAndWorkerBranchesAndFolder(t *testing.T) {
	w := newCleanupWorld(t)
	w.run()

	w.wantBranches(keptLocal, []string{})
	if _, err := os.Stat(w.worktree); !os.IsNotExist(err) {
		t.Errorf("worker folder still there: %v", err)
	}
	if !slices.Equal(w.killed, []domain.SessionID{"mer-2"}) {
		t.Errorf("closed = %v, want the finished worker", w.killed)
	}
	if len(w.notices) != 0 {
		t.Errorf("notices = %v", w.notices)
	}
}

func TestBranchCleanup_DirectWorkerPR(t *testing.T) {
	w := newCleanupWorld(t)
	w.direct("fix/part")
	w.reportCreated()
	// Switching the automatic fixes off says nothing about who made the branch.
	w.session("mer-2").AutoInjectCI, w.session("mer-2").AutoInjectReview = false, false
	w.run()

	// The issue branch is not this worker's.
	w.wantBranches([]string{"main", "mine", "theirs", "orchestrator/mer-1/root", issueBranchName}, []string{})
}

func TestBranchCleanup_DeletesNothingWithoutAMergeIntoTheDefaultBranch(t *testing.T) {
	for name, change := range map[string]func(w *cleanupWorld){
		"part merged into the issue branch": func(w *cleanupWorld) { w.prs["mer-1"] = nil },
		"final PR closed without merging": func(w *cleanupWorld) {
			w.prs["mer-1"][0].Merged, w.prs["mer-1"][0].Closed = false, true
		},
		"GitLab": func(w *cleanupWorld) { w.prs["mer-1"][0].Provider = "gitlab" },
	} {
		t.Run(name, func(t *testing.T) {
			w := newCleanupWorld(t)
			change(w)
			w.run()
			w.wantBranches(everyLocal, everyRemote)
			if len(w.killed) != 0 || len(w.notices) != 0 {
				t.Errorf("closed = %v, notices = %v", w.killed, w.notices)
			}
		})
	}
}

// Each block leaves the worker's folder and branches, still cleans the issue
// branch, and tells the orchestrator once.
func TestBranchCleanup_LeavesAWorkerThatIsNotDone(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(w *cleanupWorld)
		reason string
	}{
		"unsaved changes": {func(w *cleanupWorld) {
			if err := os.WriteFile(filepath.Join(w.worktree, "draft.txt"), []byte("x"), 0o644); err != nil {
				w.t.Fatal(err)
			}
		}, "unsaved changes"},
		"still working":    {func(w *cleanupWorld) { w.session("mer-2").Activity.State = domain.ActivityActive }, "still working"},
		"set to stay open": {func(w *cleanupWorld) { w.session("mer-2").TerminateOnPRMerge = false }, "stay open"},
		"open PR": {func(w *cleanupWorld) {
			open := w.pr(12, "fix/next", issueBranchName)
			open.Merged = false
			w.prs["mer-2"] = append(w.prs["mer-2"], open)
		}, "open pull request"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newCleanupWorld(t)
			tc.change(w)
			w.run()
			w.run()

			w.wantBranches([]string{"main", "mine", "theirs", "orchestrator/mer-1/root", "orchestrator/mer-2/root",
				"orchestrator/mer-2/flaky", "fix/part", "fix/second"}, []string{"fix/part"})
			if _, err := os.Stat(w.worktree); err != nil || len(w.killed) != 0 {
				t.Errorf("worker touched: folder err = %v, closed = %v", err, w.killed)
			}
			if len(w.notices) != 1 || !strings.HasPrefix(w.notices[0], "mer-1: ") || !strings.Contains(w.notices[0], tc.reason) {
				t.Errorf("notices = %q", w.notices)
			}
		})
	}
}

func TestBranchCleanup_CleansAWorkerOnceItStopsWorking(t *testing.T) {
	w := newCleanupWorld(t)
	w.session("mer-2").Activity.State = domain.ActivityActive
	w.run()
	w.session("mer-2").Activity.State = domain.ActivityIdle
	w.run()

	w.wantBranches(keptLocal, []string{})
	if len(w.notices) != 1 {
		t.Errorf("notices = %q", w.notices)
	}
}

func TestBranchCleanup_KeptBranchesAreReportedInOneNotice(t *testing.T) {
	w := newCleanupWorld(t)
	w.git(w.worktree, "commit", "--allow-empty", "-m", "never merged")
	w.remote[issueBranchName] = "an open pull request uses it"
	w.run()
	w.run()

	// fix/second follows a branch that was deleted, and has nothing of its own.
	w.wantBranches([]string{"main", "mine", "theirs", "orchestrator/mer-1/root", "fix/part", issueBranchName}, []string{"fix/part", issueBranchName})
	if len(w.notices) != 1 {
		t.Fatalf("notices = %q", w.notices)
	}
	for _, want := range []string{"fix/part: the local branch has commits", issueBranchName + ": an open pull request uses it"} {
		if !strings.Contains(w.notices[0], want) {
			t.Errorf("notice lacks %q: %s", want, w.notices[0])
		}
	}
}

// A worker folder can have anyone's branch checked out.
func TestBranchCleanup_KeepsABranchTheWorkerOnlyCheckedOut(t *testing.T) {
	w := newCleanupWorld(t)
	w.session("mer-2").Metadata.Branch = "mine"
	w.run()

	// Without being recorded, fix/second is not known to be the worker's.
	w.wantBranches([]string{"main", "mine", "theirs", "orchestrator/mer-1/root", "fix/second"}, []string{})
}

// The recorded branch that follows one of the worker's branches is its copy;
// the person's branch that follows the issue branch is not.
func TestBranchCleanup_LocalCopiesNeedProofOfOwnership(t *testing.T) {
	w := newCleanupWorld(t)
	w.run()

	got := w.localBranches()
	if slices.Contains(got, "fix/second") || !slices.Contains(got, "theirs") {
		t.Errorf("local branches = %v, want fix/second gone and theirs kept", got)
	}
}

// A worker spawned on an existing base follows the issue branch with its copy.
// The person's copy follows it too, and no worker session records it.
func TestBranchCleanup_DeletesTheRecordedCopyThatFollowsTheIssueBranch(t *testing.T) {
	w := newCleanupWorld(t)
	w.git(w.repo, "config", "branch.fix/second.merge", "refs/heads/"+issueBranchName)
	w.run()

	w.wantBranches([]string{"main", "mine", "theirs", "orchestrator/mer-1/root"}, []string{})
}

func TestBranchCleanup_ComparesEachBranchWithThePRThatMergedIt(t *testing.T) {
	w := newCleanupWorld(t)
	w.git(w.repo, "switch", "-c", "fix/other", "main")
	w.git(w.repo, "commit", "--allow-empty", "-m", "other")
	w.heads = map[int]string{12: w.git(w.repo, "rev-parse", "HEAD")}
	w.git(w.repo, "switch", "main")
	w.direct("fix/part", "fix/other")
	w.reportCreated()
	w.run()

	w.wantBranches([]string{"main", "mine", "theirs", "orchestrator/mer-1/root", issueBranchName}, []string{})
	if len(w.notices) != 0 {
		t.Errorf("notices = %q", w.notices)
	}
}

func TestBranchCleanup_DoesNotCloseAWorkerThatStartedWorking(t *testing.T) {
	w := newCleanupWorld(t)
	w.onList = func() { w.session("mer-2").Activity.State = domain.ActivityActive }
	w.run()

	if len(w.killed) != 0 || !slices.Contains(w.localBranches(), "fix/part") {
		t.Errorf("closed = %v, branches = %v", w.killed, w.localBranches())
	}
}

// A claimed pull request leaves the automatic fixes on and no trace that the
// worker made the branch.
func TestBranchCleanup_KeepsADirectPRTheWorkerDidNotCreate(t *testing.T) {
	w := newCleanupWorld(t)
	w.direct("fix/part")
	w.reported = nil
	w.run()
	w.run()

	w.wantBranches(everyLocal, []string{"fix/part"})
	if len(w.killed) != 0 {
		t.Errorf("closed = %v", w.killed)
	}
	if len(w.notices) != 1 || !strings.Contains(w.notices[0], "fix/part: nothing shows") {
		t.Errorf("notices = %q", w.notices)
	}
}

// Claiming someone's pull request into the issue branch, even one opened after
// the worker started, does not make its branch the worker's.
func TestBranchCleanup_KeepsAPartTheWorkerOnlyClaimed(t *testing.T) {
	w := newCleanupWorld(t)
	w.reported = nil
	w.run()

	if !slices.Contains(w.localBranches(), "fix/part") || w.remote["fix/part"] != "" || len(w.remote) != 1 {
		t.Errorf("local = %v, GitHub = %v", w.localBranches(), w.remote)
	}
	if len(w.notices) != 1 || !strings.Contains(w.notices[0], "fix/part: nothing shows") {
		t.Errorf("notices = %q", w.notices)
	}
}

// Another installation sharing the clone names its branches under its own
// namespace, with the same session ids.
func TestBranchCleanup_KeepsBranchesOfAnotherNamespace(t *testing.T) {
	w := newCleanupWorld(t)
	w.git(w.repo, "branch", "orchestrator/dev/mer-2/root", "main")
	w.run()

	w.wantBranches(append(slices.Clone(keptLocal), "orchestrator/dev/mer-2/root"), []string{})
}

func TestBranchCleanup_WaitsForAnotherSessionOnTheIssueBranch(t *testing.T) {
	w := newCleanupWorld(t)
	w.sessions = append(w.sessions, domain.SessionRecord{ID: "mer-3", ProjectID: "mer", Kind: domain.KindWorker,
		Metadata: domain.SessionMetadata{Branch: issueBranchName}})
	w.run()
	w.run()

	if !slices.Contains(w.localBranches(), issueBranchName) {
		t.Fatalf("local branches = %v", w.localBranches())
	}
	if len(w.notices) != 1 || !strings.Contains(w.notices[0], issueBranchName+": session mer-3") {
		t.Fatalf("notices = %q", w.notices)
	}

	w.session("mer-3").IsTerminated = true
	w.run()
	w.wantBranches(keptLocal, []string{})
	if len(w.notices) != 1 {
		t.Errorf("notices = %q", w.notices)
	}
}

// A new daemon keeps only what was stored, here w.progress.
func TestBranchCleanup_RetriesAfterAGitHubFailure(t *testing.T) {
	w := newCleanupWorld(t)
	w.remote[issueBranchName] = "an open pull request uses it"
	w.githubErr = errors.New("bad gateway")
	w.run()
	w.wantBranches(everyLocal, everyRemote)
	if len(w.notices) != 0 {
		t.Fatalf("notices during the failure = %q", w.notices)
	}

	w.githubErr = nil
	w.run()
	w.run()
	w.wantBranches([]string{"main", "mine", "theirs", "orchestrator/mer-1/root", issueBranchName}, []string{issueBranchName})
	if len(w.notices) != 1 {
		t.Errorf("notices = %q", w.notices)
	}
}

// The person made this branch, and the worker was spawned on it.
func TestBranchCleanup_KeepsARecordedBranchTheSessionOnlyReused(t *testing.T) {
	w := newCleanupWorld(t)
	w.git(w.repo, "config", "branch.fix/second.merge", "refs/heads/"+issueBranchName)
	w.created = nil
	w.run()

	w.wantBranches([]string{"main", "mine", "theirs", "orchestrator/mer-1/root", "fix/second"}, []string{})
}

func TestBranchCleanup_WaitsForACheckedOutBranchToBeFree(t *testing.T) {
	w := newCleanupWorld(t)
	held := filepath.Join(t.TempDir(), "held")
	w.git(w.repo, "worktree", "add", held, issueBranchName)
	w.run()
	w.run()
	if !slices.Contains(w.localBranches(), issueBranchName) || len(w.remote) != 1 || len(w.notices) != 1 ||
		!strings.Contains(w.notices[0], issueBranchName+": ") || !strings.Contains(w.notices[0], "checked out") {
		t.Fatalf("local = %v, GitHub = %v, notices = %q", w.localBranches(), w.remote, w.notices)
	}

	w.git(held, "switch", "--detach")
	w.run()

	w.wantBranches(keptLocal, []string{})
	if len(w.notices) != 1 {
		t.Errorf("notices = %q", w.notices)
	}
}

// The notice was sent but saving that failed, as after a daemon stop. The next
// pass repeats the same delivery, which Chat takes only once.
func TestBranchCleanup_RepeatsTheSameNoticeDeliveryWhenSavingItFailed(t *testing.T) {
	w := newCleanupWorld(t)
	w.remote[issueBranchName] = "an open pull request uses it"
	w.saveErr = errors.New("database locked")
	w.run()
	w.remote[issueBranchName] = "it changed"
	w.run()

	if len(w.notices) != 2 || w.notices[0] != w.notices[1] {
		t.Fatalf("notices = %q", w.notices)
	}
	if w.messageIDs[0] == "" || w.messageIDs[0] != w.messageIDs[1] {
		t.Errorf("message ids = %q", w.messageIDs)
	}
	// A terminal orchestrator confirms the delivery by finding its id.
	if id, ok := domain.CoordinationDeliveryID(domain.WrapSessionDelivery(w.messageIDs[0], w.notices[0])); !ok || id != w.messageIDs[0] {
		t.Errorf("delivery id = %q, recognized = %v", id, ok)
	}
}

// A plan that has not recorded its final PR may reuse the branch of one that was
// merged before.
func TestBranchCleanup_LeavesAPlanWithoutARecordedFinalPRAlone(t *testing.T) {
	w := newCleanupWorld(t)
	w.plans[0].FinalPRURL = ""
	w.run()

	w.wantBranches(everyLocal, everyRemote)
	if len(w.killed) != 0 || len(w.notices) != 0 {
		t.Errorf("closed = %v, notices = %q", w.killed, w.notices)
	}
}

// The record follows a branch Delegient renames, so the copy rule still finds
// it under its new name.
func TestBranchCleanup_DeletesAWorkerCopyUnderItsRenamedRecord(t *testing.T) {
	w := newCleanupWorld(t)
	w.git(w.repo, "worktree", "remove", "--force", w.worktree)
	w.git(w.repo, "branch", "-m", "fix/second", "feat/renamed")
	w.session("mer-2").Metadata.Branch = "feat/renamed"
	w.created["mer-2"] = "feat/renamed"

	w.run()

	if slices.Contains(w.localBranches(), "feat/renamed") {
		t.Errorf("branches = %v, want the renamed copy deleted", w.localBranches())
	}
}
