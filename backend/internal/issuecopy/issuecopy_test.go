package issuecopy

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/process"
)

const (
	projectID = domain.ProjectID("proj")
	orchA     = domain.SessionID("proj-1")
	orchB     = domain.SessionID("proj-2")
	workerA   = domain.SessionID("proj-3")
	workerB   = domain.SessionID("proj-4")
)

type fakeStore struct {
	mu       sync.Mutex
	project  domain.ProjectRecord
	sessions map[domain.SessionID]domain.SessionRecord
	plans    map[domain.SessionID]domain.WorkflowPlan
	prs      map[domain.SessionID][]domain.PullRequest
	replaced map[domain.SessionID][]domain.SessionID
	prsErr   error
	// hold, when set, runs before a session is read: it keeps an update open.
	hold func()
}

func (f *fakeStore) GetSession(_ context.Context, id domain.SessionID) (domain.SessionRecord, bool, error) {
	f.mu.Lock()
	hold := f.hold
	f.mu.Unlock()
	if hold != nil {
		hold()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	rec, ok := f.sessions[id]
	return rec, ok, nil
}

func (f *fakeStore) GetProject(context.Context, string) (domain.ProjectRecord, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.project, true, nil
}

func (f *fakeStore) GetWorkflowPlanByOrchestrator(_ context.Context, id domain.SessionID) (domain.WorkflowPlan, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	plan, ok := f.plans[id]
	if !ok {
		return domain.WorkflowPlan{}, domain.ErrWorkflowPlanNotFound
	}
	return plan, nil
}

func (f *fakeStore) OrchestratorPredecessors(_ context.Context, id domain.SessionID) ([]domain.SessionID, error) {
	return f.replaced[id], nil
}

func (f *fakeStore) ListSessions(context.Context, domain.ProjectID) ([]domain.SessionRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []domain.SessionRecord
	for _, rec := range f.sessions {
		out = append(out, rec)
	}
	return out, nil
}

func (f *fakeStore) ListPRsBySession(_ context.Context, id domain.SessionID) ([]domain.PullRequest, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.prs[id], f.prsErr
}

func (f *fakeStore) set(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

// fixture is the person's repository, its origin, and a second clone standing
// for whoever pushes the parts.
type fixture struct {
	t                      *testing.T
	origin, repo, uploader string
	data                   string
	store                  *fakeStore
	copies                 *Copies
	clock                  time.Time
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid", "GIT_CONFIG_GLOBAL="+os.DevNull)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	f := &fixture{t: t, origin: filepath.Join(root, "origin.git"), repo: filepath.Join(root, "repo"),
		uploader: filepath.Join(root, "uploader"), data: filepath.Join(root, "data"), clock: time.Now()}
	run(t, root, "init", "--bare", "-b", "main", f.origin)
	run(t, root, "clone", f.origin, f.uploader)
	run(t, f.uploader, "checkout", "-B", "main")
	write(t, f.uploader, "base.txt", "base\n")
	write(t, f.uploader, ".gitignore", "node_modules/\n")
	run(t, f.uploader, "add", ".")
	run(t, f.uploader, "commit", "-m", "base")
	run(t, f.uploader, "push", "origin", "main")
	run(t, root, "clone", f.origin, f.repo)
	// origin is a GitHub repository as far as its address says.
	originAs(t, f, "https://github.com/acme/repo.git")

	f.store = &fakeStore{
		project: domain.ProjectRecord{ID: string(projectID), Path: f.repo},
		sessions: map[domain.SessionID]domain.SessionRecord{
			orchA:   {ID: orchA, ProjectID: projectID, Kind: domain.KindOrchestrator},
			orchB:   {ID: orchB, ProjectID: projectID, Kind: domain.KindOrchestrator},
			workerA: {ID: workerA, ProjectID: projectID, Kind: domain.KindWorker, OrchestratorSessionID: orchA},
			workerB: {ID: workerB, ProjectID: projectID, Kind: domain.KindWorker, OrchestratorSessionID: orchB},
		},
		plans:    map[domain.SessionID]domain.WorkflowPlan{},
		prs:      map[domain.SessionID][]domain.PullRequest{},
		replaced: map[domain.SessionID][]domain.SessionID{},
	}
	f.copies = f.newCopies()
	return f
}

func (f *fixture) newCopies() *Copies {
	c := New(f.store, f.data, nil)
	c.now = func() time.Time { return f.clock }
	// Runs before the temporary folder goes: an update still writing there would
	// make its removal fail.
	f.t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := c.Stop(ctx); err != nil {
			f.t.Errorf("updates still running: %v", err)
		}
	})
	return c
}

func originAs(t *testing.T, f *fixture, url string) {
	t.Helper()
	run(t, f.repo, "config", "url."+f.origin+".insteadOf", url)
	run(t, f.repo, "remote", "set-url", "origin", url)
}

// pull is a pull request of origin's repository.
func pull(number int, sha string) domain.PullRequest {
	return domain.PullRequest{Number: number, HeadSHA: sha, Provider: "github", Host: "github.com", Repo: "acme/repo"}
}

// unplug makes origin unreachable without changing what its address says.
func (f *fixture) unplug() {
	f.t.Helper()
	if err := os.Rename(f.origin, f.origin+".gone"); err != nil {
		f.t.Fatal(err)
	}
}

// push commits files on branch in the uploader and pushes it, returning the tip.
func (f *fixture) push(branch, from string, files map[string]string) string {
	f.t.Helper()
	if from != "" {
		run(f.t, f.uploader, "checkout", "-B", branch, from)
	} else {
		run(f.t, f.uploader, "checkout", branch)
	}
	for name, content := range files {
		write(f.t, f.uploader, name, content)
	}
	run(f.t, f.uploader, "add", "-A", "-f")
	run(f.t, f.uploader, "commit", "--allow-empty", "-m", "part")
	run(f.t, f.uploader, "push", "origin", branch)
	return run(f.t, f.uploader, "rev-parse", "HEAD")
}

// issuePlan gives orch an issue branch with one part already integrated.
func (f *fixture) issuePlan(orch, worker domain.SessionID, branch, file string) {
	f.t.Helper()
	f.push(branch, "main", map[string]string{file: "one\n"})
	f.store.set(func() {
		f.store.plans[orch] = domain.WorkflowPlan{IssueBranch: branch, DefaultBranch: "main",
			Nodes: []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker, WorkerSessionID: worker}}}
		f.store.prs[worker] = []domain.PullRequest{{Number: 1, Merged: true, TargetBranch: branch}}
	})
}

func (f *fixture) rec(id domain.SessionID) domain.SessionRecord {
	rec, _, _ := f.store.GetSession(context.Background(), id)
	return rec
}

func (f *fixture) dir(id domain.SessionID) (string, bool) {
	f.clock = f.clock.Add(time.Minute)
	return f.copies.Dir(context.Background(), f.rec(id))
}

func (f *fixture) sync(id domain.SessionID) { f.copies.Sync(context.Background(), id) }

func wantFile(t *testing.T, dir, name, content string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || string(got) != content {
		t.Fatalf("%s = %q, %v; want %q", name, got, err, content)
	}
}

func wantNoFile(t *testing.T, dir, name string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s exists (%v)", name, err)
	}
}

func TestNothingToShowKeepsTheOrchestratorFolder(t *testing.T) {
	tests := []struct {
		name  string
		setup func(f *fixture)
	}{
		{"no plan", func(*fixture) {}},
		{"issue branch with nothing integrated", func(f *fixture) {
			f.push("feat/1", "main", nil)
			run(t, f.uploader, "push", "-f", "origin", "main:feat/1")
			f.store.plans[orchA] = domain.WorkflowPlan{IssueBranch: "feat/1", DefaultBranch: "main"}
		}},
		{"issue branch with only its empty start commit", func(f *fixture) {
			f.push("feat/1", "main", nil)
			f.store.plans[orchA] = domain.WorkflowPlan{IssueBranch: "feat/1", DefaultBranch: "main"}
		}},
		{"issue branch that does not exist", func(f *fixture) {
			f.store.plans[orchA] = domain.WorkflowPlan{IssueBranch: "feat/none", DefaultBranch: "main"}
		}},
		{"single worker without a pull request", func(f *fixture) {
			f.store.plans[orchA] = domain.WorkflowPlan{Nodes: []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker, WorkerSessionID: workerA}}}
		}},
		{"single worker whose pull request was closed", func(f *fixture) {
			f.store.plans[orchA] = domain.WorkflowPlan{Nodes: []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker, WorkerSessionID: workerA}}}
			f.store.prs[workerA] = []domain.PullRequest{{Number: 1, Closed: true}}
		}},
		{"several parts without an issue branch", func(f *fixture) {
			f.store.plans[orchA] = domain.WorkflowPlan{Nodes: []domain.WorkflowNode{
				{Kind: domain.WorkflowNodeWorker, WorkerSessionID: workerA}, {Kind: domain.WorkflowNodeWorker, WorkerSessionID: workerB}}}
			f.store.prs[workerA] = []domain.PullRequest{{Number: 1}}
		}},
		{"workspace project", func(f *fixture) {
			f.issuePlan(orchA, workerA, "feat/1", "a.txt")
			f.store.project.Kind = domain.ProjectKindWorkspace
		}},
		{"ended orchestrator", func(f *fixture) {
			f.issuePlan(orchA, workerA, "feat/1", "a.txt")
			rec := f.store.sessions[orchA]
			rec.IsTerminated = true
			f.store.sessions[orchA] = rec
		}},
		{"worker session", func(f *fixture) {
			f.issuePlan(orchA, workerA, "feat/1", "a.txt")
			rec := f.store.sessions[orchA]
			rec.Kind = domain.KindWorker
			f.store.sessions[orchA] = rec
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			tt.setup(f)
			if path, ok := f.dir(orchA); ok {
				t.Fatalf("got copy %s", path)
			}
		})
	}
}

func TestIssueBranchCopiesFollowTheirOwnOrchestrator(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	f.issuePlan(orchB, workerB, "feat/2", "b.txt")
	branches := run(t, f.repo, "for-each-ref", "refs/heads")

	a, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy for A")
	}
	b, ok := f.dir(orchB)
	if !ok {
		t.Fatal("no copy for B")
	}
	wantFile(t, a, "a.txt", "one\n")
	wantNoFile(t, a, "b.txt")
	wantFile(t, b, "b.txt", "one\n")
	wantNoFile(t, b, "a.txt")
	if got := run(t, f.repo, "for-each-ref", "refs/heads"); got != branches {
		t.Fatalf("branches changed:\n%s\n%s", branches, got)
	}
	if got := run(t, a, "rev-parse", "--abbrev-ref", "HEAD"); got != "HEAD" {
		t.Fatalf("copy is on branch %s", got)
	}
}

func TestIntegratedPartAppearsAndIgnoredFilesStay(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, _ := f.dir(orchA)
	write(t, path, "node_modules/x/index.js", "installed\n")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes := f.copies.Changes(ctx, orchA)
	var changed []domain.SessionID
	f.copies.OnChange(func(id domain.SessionID) { changed = append(changed, id) })

	f.push("feat/1", "", map[string]string{"second.txt": "two\n"})
	f.copies.UpdateAll(ctx)

	wantFile(t, path, "second.txt", "two\n")
	wantFile(t, path, "node_modules/x/index.js", "installed\n")
	select {
	case <-changes:
	default:
		t.Fatal("watcher not told")
	}
	if len(changed) != 1 || f.copies.Held(orchA) {
		t.Fatalf("changed=%v held=%v", changed, f.copies.Held(orchA))
	}
}

func TestUnsavedChangesAreNeitherOverwrittenNorLost(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, path string)
		// keep is the file that must still read want after the update.
		keep, want string
		unsaved    bool
	}{
		{"edited file", func(t *testing.T, p string) { write(t, p, "a.txt", "mine\n") }, "a.txt", "mine\n", true},
		{"new file", func(t *testing.T, p string) { write(t, p, "note.txt", "mine\n") }, "note.txt", "mine\n", true},
		{"commit made there", func(t *testing.T, p string) {
			write(t, p, "a.txt", "committed\n")
			run(t, p, "commit", "-am", "mine")
		}, "a.txt", "committed\n", true},
		{"ignored file in the way of a new one", func(t *testing.T, p string) {
			write(t, p, "node_modules/pinned.js", "mine\n")
		}, "node_modules/pinned.js", "mine\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.issuePlan(orchA, workerA, "feat/1", "a.txt")
			path, _ := f.dir(orchA)
			tt.change(t, path)
			f.push("feat/1", "", map[string]string{"second.txt": "two\n", "node_modules/pinned.js": "theirs\n"})

			f.sync(orchA)

			wantFile(t, path, tt.keep, tt.want)
			wantNoFile(t, path, "second.txt")
			if !f.copies.Held(orchA) {
				t.Fatal("not reported as held")
			}
			unsaved, err := f.copies.Unsaved(context.Background(), f.rec(orchA))
			if err != nil || unsaved != tt.unsaved {
				t.Fatalf("unsaved=%v err=%v", unsaved, err)
			}
		})
	}
}

func TestCleanedCopyUpdatesAgain(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, _ := f.dir(orchA)
	write(t, path, "a.txt", "mine\n")
	f.push("feat/1", "", map[string]string{"second.txt": "two\n"})
	f.sync(orchA)

	run(t, path, "checkout", "--", "a.txt")
	f.sync(orchA)

	wantFile(t, path, "second.txt", "two\n")
	if f.copies.Held(orchA) {
		t.Fatal("still held")
	}
}

func TestSingleWorkerFollowsItsPullRequest(t *testing.T) {
	tests := []struct{ provider, ref string }{
		{"github", "refs/pull/7/head"},
		{"gitlab", "refs/merge-requests/7/head"},
	}
	for _, tt := range tests {
		t.Run(tt.provider, func(t *testing.T) {
			f := newFixture(t)
			observed := pull(7, "")
			if tt.provider == "gitlab" {
				originAs(t, f, "https://gitlab.com/acme/repo.git")
				observed.Provider, observed.Host = "gitlab", "gitlab.com"
			}
			// Only the provider's ref holds it, as with a fork or a deleted branch.
			sha := f.push("work", "main", map[string]string{"w.txt": "uploaded\n"})
			run(t, f.uploader, "push", "origin", "work:"+tt.ref)
			run(t, f.uploader, "push", "origin", ":work")
			f.store.plans[orchA] = domain.WorkflowPlan{Nodes: []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker, WorkerSessionID: workerA}}}
			observed.HeadSHA = sha
			f.store.prs[workerA] = []domain.PullRequest{observed}

			path, ok := f.dir(orchA)
			if !ok {
				t.Fatal("no copy")
			}
			wantFile(t, path, "w.txt", "uploaded\n")

			f.push("work", "", map[string]string{"w.txt": "again\n"})
			run(t, f.uploader, "push", "origin", "work:"+tt.ref)
			f.sync(orchA)
			wantFile(t, path, "w.txt", "again\n")

			// Offline, the older head observed before must not win.
			f.unplug()
			f.sync(orchA)
			wantFile(t, path, "w.txt", "again\n")
			// Nor when that head is all that is left to read.
			for _, ref := range strings.Fields(run(t, f.repo, "for-each-ref", "--format=%(refname)", f.copies.ref(orchA, ""))) {
				if strings.Contains(ref, "/pull-") {
					run(t, f.repo, "update-ref", "-d", ref)
				}
			}
			f.sync(orchA)
			wantFile(t, path, "w.txt", "again\n")
		})
	}
}

func TestSingleWorkerWithoutBoundNodeAndReplacedOrchestrator(t *testing.T) {
	f := newFixture(t)
	sha := f.push("work", "main", map[string]string{"w.txt": "uploaded\n"})
	run(t, f.uploader, "push", "origin", "work:refs/pull/1/head")
	// The plan and the worker belong to the orchestrator this one replaced.
	f.store.plans[orchB] = domain.WorkflowPlan{IssueNumber: 1, Nodes: []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker}}}
	worker := f.store.sessions[workerB]
	worker.IssueID = "1"
	f.store.sessions[workerB] = worker
	f.store.prs[workerB] = []domain.PullRequest{pull(1, sha)}
	f.store.replaced[orchA] = []domain.SessionID{orchB}
	rec := f.store.sessions[workerA]
	rec.OrchestratorSessionID = "other"
	f.store.sessions[workerA] = rec

	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	wantFile(t, path, "w.txt", "uploaded\n")
}

func TestOfflineAndDeletedBranchKeepWhatIsKnown(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	run(t, f.repo, "fetch", "origin")
	run(t, f.repo, "remote", "set-url", "origin", filepath.Join(f.data, "nowhere"))

	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy offline")
	}
	wantFile(t, path, "a.txt", "one\n")

	run(t, f.repo, "remote", "set-url", "origin", f.origin)
	run(t, f.uploader, "push", "origin", ":feat/1")
	f.sync(orchA)
	wantFile(t, path, "a.txt", "one\n")
}

func TestCopyIsFoundAgainAfterARestart(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, _ := f.dir(orchA)
	f.push("feat/1", "", map[string]string{"second.txt": "two\n"})

	f.newCopies().UpdateAll(context.Background())

	wantFile(t, path, "second.txt", "two\n")
}

func TestWatchedCopyIsCreatedOnceSomethingIsDelivered(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes := f.copies.Changes(ctx, orchA)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")

	f.copies.UpdateAll(ctx)

	select {
	case <-changes:
	default:
		t.Fatal("watcher not told")
	}
}

func TestSimultaneousRequestsCreateOneCopy(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	rec := f.rec(orchA)
	paths := make([]string, 8)
	var wg sync.WaitGroup
	for i := range paths {
		wg.Add(1)
		go func() {
			defer wg.Done()
			paths[i], _ = f.copies.Dir(context.Background(), rec)
		}()
	}
	wg.Wait()
	for _, p := range paths {
		if p == "" || p != paths[0] {
			t.Fatalf("paths %v", paths)
		}
	}
	if got := strings.Count(run(t, f.repo, "worktree", "list"), "\n"); got != 1 {
		t.Fatalf("worktrees = %d extra", got)
	}
}

func TestCreatingACopyRunsNoHook(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell hook")
	}
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	hook := filepath.Join(f.repo, ".git", "hooks", "post-checkout")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ntouch hook-ran\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	wantNoFile(t, path, "hook-ran")
}

func TestRemove(t *testing.T) {
	tests := []struct {
		name    string
		change  map[string]string
		force   bool
		refused bool
	}{
		{"clean with installed files", map[string]string{"node_modules/x.js": "x"}, false, false},
		{"unsaved", map[string]string{"a.txt": "mine"}, false, true},
		{"unsaved, accepted", map[string]string{"a.txt": "mine"}, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.issuePlan(orchA, workerA, "feat/1", "a.txt")
			path, _ := f.dir(orchA)
			for name, content := range tt.change {
				write(t, path, name, content)
			}

			err := f.copies.Remove(context.Background(), f.rec(orchA), tt.force)

			if errors.Is(err, ports.ErrWorkspaceDirty) != tt.refused || (!tt.refused && err != nil) {
				t.Fatalf("err = %v", err)
			}
			_, statErr := os.Stat(path)
			if gone := errors.Is(statErr, os.ErrNotExist); gone == tt.refused {
				t.Fatalf("gone = %v", gone)
			}
			refs := run(t, f.repo, "for-each-ref", "refs/delegient")
			if (refs == "") == tt.refused {
				t.Fatalf("refs = %q", refs)
			}
			// The person's own checkout is untouched.
			wantFile(t, f.repo, "base.txt", "base\n")
		})
	}
}

func TestRemoveWithoutACopyDoesNothing(t *testing.T) {
	f := newFixture(t)
	if err := f.copies.Remove(context.Background(), f.rec(orchA), false); err != nil {
		t.Fatal(err)
	}
	if unsaved, err := f.copies.Unsaved(context.Background(), f.rec(orchA)); unsaved || err != nil {
		t.Fatalf("unsaved=%v err=%v", unsaved, err)
	}
}

func TestDefaultRefNamesTheMainBranch(t *testing.T) {
	f := newFixture(t)
	if got := f.copies.DefaultRef(context.Background(), f.rec(orchA)); got != "refs/remotes/origin/main" {
		t.Fatalf("ref = %q", got)
	}
	f.store.set(func() { f.store.project.Config.DefaultBranch = "gone" })
	if got := f.copies.DefaultRef(context.Background(), f.rec(orchA)); got != "" {
		t.Fatalf("ref = %q", got)
	}
}

// Requests that waited for a sync do not each repeat it.
func TestWaitingRequestsShareOneLook(t *testing.T) {
	f := newFixture(t)
	asked := f.clock
	f.sync(orchA)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")

	f.copies.sync(context.Background(), orchA, asked)
	wantNoFile(t, f.data, "issue-copies")

	f.copies.sync(context.Background(), orchA, asked.Add(time.Second))
	if _, err := os.Stat(filepath.Join(f.data, "issue-copies")); err != nil {
		t.Fatal(err)
	}
}

// A lost head ref proves nothing about the folder: it is left as it is.
func TestCopyWithoutItsHeadRefIsNeverForcedAway(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	write(t, path, "a.txt", "mine\n")
	run(t, f.repo, "update-ref", "-d", f.copies.ref(orchA, "head"))

	f.push("feat/1", "", map[string]string{"b.txt": "two\n"})
	f.sync(orchA)
	wantFile(t, path, "a.txt", "mine\n")
	if !f.copies.Held(orchA) {
		t.Fatal("not held")
	}
	if got, ok := f.dir(orchA); !ok || got != path {
		t.Fatalf("copy = %q, %v", got, ok)
	}
	if err := f.copies.Remove(context.Background(), f.rec(orchA), false); !errors.Is(err, ports.ErrWorkspaceDirty) {
		t.Fatalf("remove = %v", err)
	}
	wantFile(t, path, "a.txt", "mine\n")
}

func TestInterruptedCreationIsRedone(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	ref := strings.TrimSuffix(f.copies.ref(orchA, ""), "/")
	run(t, f.repo, "update-ref", ref+"/creating", ref+"/head")
	run(t, f.repo, "update-ref", "-d", ref+"/head")
	if err := os.Remove(filepath.Join(path, "a.txt")); err != nil {
		t.Fatal(err)
	}

	f.sync(orchA)
	wantFile(t, path, "a.txt", "one\n")
	if f.copies.Held(orchA) {
		t.Fatal("held")
	}
	if got := run(t, f.repo, "for-each-ref", "--format=%(refname)", ref+"/creating"); got != "" {
		t.Fatalf("marker left: %s", got)
	}
}

// Offline, a last known ref older than what the copy shows does not move it.
func TestOfflineIssueBranchNeverGoesBack(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	old := run(t, path, "rev-parse", "HEAD")
	f.push("feat/1", "", map[string]string{"b.txt": "two\n"})
	f.sync(orchA)

	run(t, f.repo, "update-ref", f.copies.ref(orchA, "branch-"+shortHash("refs/heads/feat/1")), old)
	run(t, f.repo, "update-ref", "refs/remotes/origin/feat/1", old)
	run(t, f.repo, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone"))
	f.sync(orchA)
	wantFile(t, path, "b.txt", "two\n")
	if f.copies.Held(orchA) {
		t.Fatal("held")
	}
}

// Without its head ref even a clean copy needs the person to confirm removal.
func TestUnverifiableCleanCopyNeedsConfirmation(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	run(t, f.repo, "update-ref", "-d", f.copies.ref(orchA, "head"))
	f.push("feat/1", "", map[string]string{"b.txt": "two\n"})
	f.sync(orchA)
	wantNoFile(t, path, "b.txt")
	ctx := context.Background()
	if err := f.copies.Remove(ctx, f.rec(orchA), false); !errors.Is(err, ports.ErrWorkspaceDirty) {
		t.Fatalf("remove = %v", err)
	}
	if err := f.copies.Remove(ctx, f.rec(orchA), true); err != nil {
		t.Fatal(err)
	}
	wantNoFile(t, path, "a.txt")
}

// A git that fails proves nothing either: the folder stays and counts as unsaved.
func TestFailingGitProtectsTheCopy(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	write(t, path, ".git", "not a git file\n")
	f.sync(orchA)
	if !f.copies.Held(orchA) {
		t.Fatal("not held")
	}
	ctx := context.Background()
	if unsaved, err := f.copies.Unsaved(ctx, f.rec(orchA)); !unsaved || err != nil {
		t.Fatalf("unsaved = %v, %v", unsaved, err)
	}
	if err := f.copies.Remove(ctx, f.rec(orchA), false); !errors.Is(err, ports.ErrWorkspaceDirty) {
		t.Fatalf("remove = %v", err)
	}
	wantFile(t, path, "a.txt", "one\n")
	if err := f.copies.Remove(ctx, f.rec(orchA), true); err != nil {
		t.Fatal(err)
	}
	wantNoFile(t, path, "a.txt")
}

// An open Files view hears the notice appear and disappear with no other change.
func TestHeldAloneSignalsAChange(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes := f.copies.Changes(ctx, orchA)
	for _, tt := range []struct {
		content string
		held    bool
	}{{"mine\n", true}, {"one\n", false}} {
		write(t, path, "a.txt", tt.content)
		f.sync(orchA)
		select {
		case <-changes:
		default:
			t.Fatalf("no signal for held=%v", tt.held)
		}
		if f.copies.Held(orchA) != tt.held {
			t.Fatalf("held = %v", !tt.held)
		}
	}
}

// Another installation on the same clone numbers its sessions alike.
func TestSecondInstallationCannotTouchTheFirstCopy(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	write(t, path, "a.txt", "mine\n")
	other := New(f.store, filepath.Join(t.TempDir(), "dev"), nil)
	// Its creation of the same session was cut short.
	run(t, f.repo, "update-ref", other.ref(orchA, "creating"), "HEAD")

	f.push("feat/1", "", map[string]string{"b.txt": "two\n"})
	f.sync(orchA)
	wantFile(t, path, "a.txt", "mine\n")
	mine := run(t, f.repo, "for-each-ref", f.copies.ref(orchA, ""))
	other.Sync(context.Background(), orchA)
	wantFile(t, path, "a.txt", "mine\n")
	if err := other.Remove(context.Background(), f.rec(orchA), true); err != nil {
		t.Fatal(err)
	}
	wantFile(t, path, "a.txt", "mine\n")
	if got := run(t, f.repo, "for-each-ref", f.copies.ref(orchA, "")); got != mine {
		t.Fatalf("refs = %q, want %q", got, mine)
	}
}

// origin is a fork with its own #7; the worker's #7 belongs to the upstream.
func TestPullRequestIsReadFromItsOwnRepository(t *testing.T) {
	f := newFixture(t)
	sha := f.push("work", "main", map[string]string{"w.txt": "upstream\n"})
	upstream := filepath.Join(filepath.Dir(f.origin), "upstream.git")
	run(t, f.uploader, "init", "--bare", "-b", "main", upstream)
	run(t, f.uploader, "push", upstream, "work:refs/pull/7/head")
	f.push("other", "main", map[string]string{"w.txt": "fork\n"})
	run(t, f.uploader, "push", "origin", "other:refs/pull/7/head")
	run(t, f.repo, "remote", "add", "upstream", "https://github.com/other/repo.git")
	run(t, f.repo, "config", "url."+upstream+".insteadOf", "https://github.com/other/repo.git")
	f.store.set(func() {
		f.store.plans[orchA] = domain.WorkflowPlan{Nodes: []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker, WorkerSessionID: workerA}}}
	})
	upstreamPull := pull(7, sha)
	upstreamPull.Repo = "other/repo"
	f.store.set(func() { f.store.prs[workerA] = []domain.PullRequest{upstreamPull} })

	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	wantFile(t, path, "w.txt", "upstream\n")

	// With no remote for it, nothing is read from the fork instead.
	run(t, f.repo, "remote", "remove", "upstream")
	f.sync(orchA)
	wantFile(t, path, "w.txt", "upstream\n")

	// Nor for a new orchestrator: without the known commit it has its own folder.
	f.store.set(func() {
		f.store.plans[orchB] = domain.WorkflowPlan{Nodes: []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker, WorkerSessionID: workerB}}}
	})
	unknown := pull(7, "")
	unknown.Repo = "other/repo"
	f.store.set(func() { f.store.prs[workerB] = []domain.PullRequest{unknown} })
	if got, ok := f.dir(orchB); ok {
		t.Fatalf("read the fork's pull request into %s", got)
	}
}

func TestSyncStepDoesNotCountAsAPart(t *testing.T) {
	f := newFixture(t)
	sha := f.push("work", "main", map[string]string{"w.txt": "uploaded\n"})
	run(t, f.uploader, "push", "origin", "work:refs/pull/1/head")
	f.store.plans[orchA] = domain.WorkflowPlan{Nodes: []domain.WorkflowNode{
		{Kind: domain.WorkflowNodeWorker, WorkerSessionID: workerA}, {Kind: domain.WorkflowNodeSync}}}
	f.store.prs[workerA] = []domain.PullRequest{pull(1, sha)}

	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	wantFile(t, path, "w.txt", "uploaded\n")
}

// Offline, a newer head already on this computer is still followed.
func TestOfflineAdvancesToANewerObservedHead(t *testing.T) {
	f := newFixture(t)
	old := f.push("work", "main", map[string]string{"w.txt": "uploaded\n"})
	run(t, f.uploader, "push", "origin", "work:refs/pull/1/head")
	f.store.plans[orchA] = domain.WorkflowPlan{Nodes: []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker, WorkerSessionID: workerA}}}
	f.store.prs[workerA] = []domain.PullRequest{pull(1, old)}
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	newer := f.push("work", "", map[string]string{"w.txt": "newer\n"})
	run(t, f.repo, "fetch", "origin", "work")
	f.store.set(func() { f.store.prs[workerA] = []domain.PullRequest{pull(1, newer)} })
	f.unplug()
	f.sync(orchA)
	wantFile(t, path, "w.txt", "newer\n")
}

// A scratch project is a plain folder: removing must not ask git about it.
func TestRemoveOfAScratchProjectRunsNoGit(t *testing.T) {
	f := newFixture(t)
	f.store.project = domain.ProjectRecord{ID: string(projectID), Path: t.TempDir(), Kind: domain.ProjectKindScratch}
	for _, force := range []bool{false, true} {
		if err := f.copies.Remove(context.Background(), f.rec(orchA), force); err != nil {
			t.Fatal(err)
		}
	}
}

// A repository that is gone from disk never leaves an orchestrator undeletable.
func TestRemoveWhenTheRepositoryIsGone(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	if err := os.RemoveAll(f.repo); err != nil {
		t.Fatal(err)
	}
	// What it holds can no longer be checked, so it takes a confirmation.
	if unsaved, err := f.copies.Unsaved(ctx, f.rec(orchA)); !unsaved || err != nil {
		t.Fatalf("unsaved = %v, %v", unsaved, err)
	}
	if err := f.copies.Remove(ctx, f.rec(orchA), true); err != nil {
		t.Fatal(err)
	}
	wantNoFile(t, path, "a.txt")
	if err := f.copies.Remove(ctx, f.rec(orchA), false); err != nil {
		t.Fatal(err)
	}
}

// A branch the plan no longer names must not stand in for the new one.
func TestOfflineNewIssueBranchDoesNotShowTheOldOne(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	f.issuePlan(orchA, workerA, "feat/2", "b.txt")
	run(t, f.repo, "fetch", "origin")
	f.unplug()
	f.sync(orchA)
	wantFile(t, path, "b.txt", "one\n")
}

func closedPull(number int, sha string) domain.PullRequest {
	pr := pull(number, sha)
	pr.Closed = true
	return pr
}

// Closing the only pull request gives the orchestrator its own folder back.
func TestClosedPullRequestRetiresACleanCopy(t *testing.T) {
	f := newFixture(t)
	sha := f.push("work", "main", map[string]string{"w.txt": "uploaded\n"})
	run(t, f.uploader, "push", "origin", "work:refs/pull/1/head")
	f.store.plans[orchA] = domain.WorkflowPlan{Nodes: []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker, WorkerSessionID: workerA}}}
	f.store.prs[workerA] = []domain.PullRequest{pull(1, sha)}
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes := f.copies.Changes(ctx, orchA)

	// A failed read proves nothing.
	f.store.set(func() { f.store.prsErr = errors.New("database is locked") })
	f.sync(orchA)
	if _, ok := f.dir(orchA); !ok {
		t.Fatal("retired without proof")
	}
	f.store.set(func() { f.store.prsErr = nil })

	f.store.set(func() { f.store.prs[workerA] = []domain.PullRequest{closedPull(1, sha)} })
	// With changes it stays in sight.
	write(t, path, "w.txt", "mine\n")
	f.sync(orchA)
	if _, ok := f.dir(orchA); !ok || !f.copies.Held(orchA) {
		t.Fatal("changes hidden")
	}
	write(t, path, "w.txt", "uploaded\n")
	select {
	case <-changes:
	default:
	}
	f.sync(orchA)
	select {
	case <-changes:
	default:
		t.Fatal("no signal")
	}
	if got, ok := f.dir(orchA); ok {
		t.Fatalf("still shows %s", got)
	}
	restarted := f.newCopies()
	if _, ok := restarted.Dir(context.Background(), f.rec(orchA)); ok {
		t.Fatal("shown again after a restart")
	}

	// A new pull request brings it back with its content.
	next := f.push("next", "main", map[string]string{"n.txt": "next\n"})
	run(t, f.uploader, "push", "origin", "next:refs/pull/2/head")
	f.store.set(func() { f.store.prs[workerA] = []domain.PullRequest{closedPull(1, sha), pull(2, next)} })
	f.sync(orchA)
	got, ok := f.dir(orchA)
	if !ok {
		t.Fatal("not shown again")
	}
	wantFile(t, got, "n.txt", "next\n")
}

// A fork's main lags the upstream's: only the pull request's files are changes.
func TestUpstreamPullRequestIsComparedWithItsOwnMain(t *testing.T) {
	f := newFixture(t)
	upstream := filepath.Join(filepath.Dir(f.origin), "upstream.git")
	run(t, f.uploader, "init", "--bare", "-b", "main", upstream)
	f.push("ahead", "main", map[string]string{"already.txt": "on upstream main\n"})
	run(t, f.uploader, "push", upstream, "ahead:refs/heads/main")
	sha := f.push("work", "ahead", map[string]string{"w.txt": "uploaded\n"})
	run(t, f.uploader, "push", upstream, "work:refs/pull/7/head")
	run(t, f.repo, "remote", "add", "upstream", "https://github.com/other/repo.git")
	run(t, f.repo, "config", "url."+upstream+".insteadOf", "https://github.com/other/repo.git")
	f.store.set(func() {
		f.store.plans[orchA] = domain.WorkflowPlan{DefaultBranch: "main", Nodes: []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker, WorkerSessionID: workerA}}}
	})
	upstreamPull := pull(7, sha)
	upstreamPull.Repo = "other/repo"
	f.store.set(func() { f.store.prs[workerA] = []domain.PullRequest{upstreamPull} })

	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	base := f.copies.DefaultRef(context.Background(), f.rec(orchA))
	if base != "refs/remotes/upstream/main" {
		t.Fatalf("base = %q", base)
	}
	if changed := run(t, path, "diff", "--name-only", run(t, path, "merge-base", base, "HEAD"), "HEAD"); changed != "w.txt" {
		t.Fatalf("changed = %q", changed)
	}
	// Dropping the private refs leaves the upstream's tracking ref alone.
	if err := f.copies.Remove(context.Background(), f.rec(orchA), false); err != nil {
		t.Fatal(err)
	}
	run(t, f.repo, "rev-parse", "--verify", "refs/remotes/upstream/main")
	if got := run(t, f.repo, "for-each-ref", f.copies.ref(orchA, "")); got != "" {
		t.Fatalf("refs left: %s", got)
	}
}

// A new issue never shows the previous one's code, whether its worker has no
// pull request yet or its branch is missing or empty.
func TestNewPlanWithNothingYetRetiresThePreviousIssue(t *testing.T) {
	tests := []struct {
		name string
		plan domain.WorkflowPlan
		push bool
	}{
		{name: "worker without a pull request", plan: domain.WorkflowPlan{IssueNumber: 2}},
		{name: "branch not pushed yet", plan: domain.WorkflowPlan{IssueNumber: 2, IssueBranch: "feat/two"}},
		{name: "branch with nothing on it", plan: domain.WorkflowPlan{IssueNumber: 2, IssueBranch: "feat/two"}, push: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.issuePlan(orchA, workerA, "feat/one", "one.txt")
			path, ok := f.dir(orchA)
			if !ok {
				t.Fatal("no copy")
			}
			first := f.store.plans[orchA]
			next := tt.plan
			next.DefaultBranch = "main"
			next.Nodes = []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker, WorkerSessionID: workerB}}
			if tt.push {
				run(t, f.uploader, "push", "origin", "main:refs/heads/feat/two")
			}
			f.store.set(func() { f.store.plans[orchA] = next })

			// Changes made on the previous issue stay where they are, with the notice.
			write(t, path, "one.txt", "mine\n")
			f.sync(orchA)
			if _, ok := f.dir(orchA); !ok || !f.copies.Held(orchA) {
				t.Fatal("changes hidden")
			}
			wantFile(t, path, "one.txt", "mine\n")
			write(t, path, "one.txt", "one\n")

			f.sync(orchA)
			if got, ok := f.dir(orchA); ok {
				t.Fatalf("still shows %s", got)
			}
			if _, ok := f.newCopies().Dir(context.Background(), f.rec(orchA)); ok {
				t.Fatal("shown again after a restart")
			}

			// Once the new issue delivers, the same copy shows it.
			if next.IssueBranch != "" {
				from := ""
				if !tt.push {
					from = "main"
				}
				f.push("feat/two", from, map[string]string{"two.txt": "two\n"})
			} else {
				sha := f.push("work", "main", map[string]string{"two.txt": "two\n"})
				run(t, f.uploader, "push", "origin", "work:refs/pull/2/head")
				f.store.set(func() { f.store.prs[workerB] = []domain.PullRequest{pull(2, sha)} })
			}
			f.sync(orchA)
			got, ok := f.dir(orchA)
			if !ok || got != path {
				t.Fatalf("copy = %q, %v", got, ok)
			}
			wantFile(t, got, "two.txt", "two\n")
			wantNoFile(t, got, "one.txt")

			// Back to the first issue, the copy follows it again.
			f.store.set(func() { f.store.plans[orchA] = first })
			f.sync(orchA)
			wantFile(t, path, "one.txt", "one\n")
		})
	}
}

// The same issue offline keeps what it has.
func TestOfflineKeepsTheSameIssueInSight(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/one", "one.txt")
	if _, ok := f.dir(orchA); !ok {
		t.Fatal("no copy")
	}
	f.unplug()
	f.sync(orchA)
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("retired while offline")
	}
	wantFile(t, path, "one.txt", "one\n")
}

// Without the upstream's main at hand, the pull request's base beats the fork's.
func TestUnreachableUpstreamComparesWithThePullRequestBase(t *testing.T) {
	f := newFixture(t)
	ahead := f.push("ahead", "main", map[string]string{"already.txt": "on upstream main\n"})
	sha := f.push("work", "ahead", map[string]string{"w.txt": "uploaded\n"})
	run(t, f.repo, "fetch", "origin", "work")
	run(t, f.repo, "remote", "add", "upstream", "https://github.com/other/repo.git")
	run(t, f.repo, "config", "url."+f.origin+".missing.insteadOf", "https://github.com/other/repo.git")
	f.store.plans[orchA] = domain.WorkflowPlan{DefaultBranch: "main", Nodes: []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker, WorkerSessionID: workerA}}}
	upstreamPull := pull(7, sha)
	upstreamPull.Repo, upstreamPull.BaseSHA = "other/repo", ahead
	f.store.prs[workerA] = []domain.PullRequest{upstreamPull}

	if _, ok := f.dir(orchA); !ok {
		t.Fatal("no copy")
	}
	base := f.copies.DefaultRef(context.Background(), f.rec(orchA))
	if got := run(t, f.repo, "rev-parse", base); got != ahead {
		t.Fatalf("base %q = %s, want %s", base, got, ahead)
	}
}

// An unbound worker left from the previous issue is not the new one's.
func TestUnboundWorkerOfAnEarlierIssueIsNotFollowed(t *testing.T) {
	f := newFixture(t)
	sha := f.push("work", "main", map[string]string{"one.txt": "one\n"})
	run(t, f.uploader, "push", "origin", "work:refs/pull/1/head")
	worker := f.store.sessions[workerA]
	worker.IssueID = "1"
	f.store.sessions[workerA] = worker
	merged := pull(1, sha)
	merged.Merged = true
	f.store.prs[workerA] = []domain.PullRequest{merged}
	plan := func(number int) domain.WorkflowPlan {
		return domain.WorkflowPlan{IssueNumber: number, Nodes: []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker, SubIssueNumber: number}}}
	}
	f.store.plans[orchA] = plan(1)
	if _, ok := f.dir(orchA); !ok {
		t.Fatal("no copy")
	}

	for name, next := range map[string]domain.WorkflowPlan{"one node": plan(2), "no nodes": {IssueNumber: 2}} {
		f.store.set(func() { f.store.plans[orchA] = next })
		f.sync(orchA)
		if got, ok := f.dir(orchA); ok {
			t.Fatalf("%s: still shows %s", name, got)
		}
	}
}

// An issue branch cut from a main this clone has not seen yet delivers nothing,
// and once a part arrives only that part is a change.
func TestIssueBranchAheadOfAStaleMainIsNotDelivery(t *testing.T) {
	f := newFixture(t)
	f.push("main", "", map[string]string{"elsewhere.txt": "on main\n"})
	run(t, f.uploader, "push", "origin", "main:refs/heads/feat/one")
	f.store.plans[orchA] = domain.WorkflowPlan{IssueBranch: "feat/one", DefaultBranch: "main",
		Nodes: []domain.WorkflowNode{{Kind: domain.WorkflowNodeWorker}}}
	if got, ok := f.dir(orchA); ok {
		t.Fatalf("shows %s", got)
	}

	f.push("main", "", map[string]string{"later.txt": "on main too\n"})
	f.push("feat/one", "main", map[string]string{"part.txt": "part\n"})
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	base := f.copies.DefaultRef(context.Background(), f.rec(orchA))
	if changed := run(t, path, "diff", "--name-only", run(t, path, "merge-base", base, "HEAD"), "HEAD"); changed != "part.txt" {
		t.Fatalf("changed = %q against %q", changed, base)
	}
}

// Retries of one step leave several unbound workers: the newest pull request of
// theirs is followed, and a try without one hides nothing.
func TestRetriedStepFollowsTheNewestPullRequest(t *testing.T) {
	f := newFixture(t)
	first := f.push("first", "main", map[string]string{"first.txt": "1\n"})
	run(t, f.uploader, "push", "origin", "first:refs/pull/1/head")
	for _, id := range []domain.SessionID{workerA, workerB} {
		worker := f.store.sessions[id]
		worker.IssueID, worker.OrchestratorSessionID = "5", orchA
		f.store.sessions[id] = worker
	}
	merged := pull(1, first)
	merged.Merged = true
	f.store.prs[workerA] = []domain.PullRequest{merged}
	f.store.plans[orchA] = domain.WorkflowPlan{IssueNumber: 5}

	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	wantFile(t, path, "first.txt", "1\n")

	second := f.push("second", "main", map[string]string{"second.txt": "2\n"})
	run(t, f.uploader, "push", "origin", "second:refs/pull/2/head")
	f.store.set(func() { f.store.prs[workerB] = []domain.PullRequest{pull(2, second)} })
	f.sync(orchA)
	wantFile(t, path, "second.txt", "2\n")
}

func TestDroppedPlanRetiresTheCopy(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	f.store.set(func() { delete(f.store.plans, orchA) })
	write(t, path, "a.txt", "mine\n")
	f.sync(orchA)
	if _, ok := f.dir(orchA); !ok || !f.copies.Held(orchA) {
		t.Fatal("changes hidden")
	}
	write(t, path, "a.txt", "one\n")
	f.sync(orchA)
	if got, ok := f.dir(orchA); ok {
		t.Fatalf("still shows %s", got)
	}
}

// A new issue whose branch this computer already has is shown offline, even when
// that goes back from what the copy held.
func TestOfflineNewIssueWithAKnownBranchIsShown(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchB, workerB, "feat/two", "two.txt")
	f.issuePlan(orchA, workerA, "feat/one", "one.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	run(t, f.repo, "fetch", "origin")
	f.unplug()
	next := f.store.plans[orchB]
	next.IssueNumber = 2
	next.Nodes[0].WorkerSessionID = workerA
	f.store.set(func() {
		f.store.plans[orchA] = next
		f.store.prs[workerA] = []domain.PullRequest{{Number: 2, Merged: true, TargetBranch: "feat/two"}}
	})
	f.sync(orchA)
	wantFile(t, path, "two.txt", "one\n")
	wantNoFile(t, path, "one.txt")
}

func TestUpdateDownloadsOncePerRemote(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	if _, ok := f.dir(orchA); !ok {
		t.Fatal("no copy")
	}
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)
	f.sync(orchA)
	out, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(out), "built-in: git fetch "); got != 1 {
		t.Fatalf("fetches = %d\n%s", got, out)
	}
}

// Once the issue reaches main, an existing copy stays; without a merged part to
// prove a delivery, none is created for it.
func TestIssueMergedIntoMain(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	f.issuePlan(orchB, workerB, "feat/2", "b.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes := f.copies.Changes(ctx, orchA)
	f.sync(orchA)
	select {
	case <-changes:
		t.Fatal("signal with nothing new")
	default:
	}
	// Only main moves: the list of changes empties while the checkout stays put.
	run(t, f.uploader, "push", "origin", "feat/1:main")
	f.sync(orchA)
	select {
	case <-changes:
	default:
		t.Fatal("no signal")
	}
	base := f.copies.DefaultRef(context.Background(), f.rec(orchA))
	if changed := run(t, path, "diff", "--name-only", base, "HEAD"); changed != "" {
		t.Fatalf("changed = %q", changed)
	}
	f.sync(orchA)
	select {
	case <-changes:
		t.Fatal("signal with nothing new")
	default:
	}
	if _, ok := f.dir(orchA); !ok {
		t.Fatal("copy retired")
	}
	wantFile(t, path, "a.txt", "one\n")

	run(t, f.uploader, "push", "-f", "origin", "feat/2:main")
	f.store.set(func() { f.store.prs[workerB] = nil })
	if got, ok := f.dir(orchB); ok {
		t.Fatalf("shows %s", got)
	}
}

// Stop is what a fixture and the daemon wait on, however the update started: it
// outlasts it, gives up with its context and lets it move nothing afterwards.
func TestStopWaitsForRunningUpdates(t *testing.T) {
	starts := map[string]func(f *fixture, rec domain.SessionRecord){
		"behind a request": func(f *fixture, rec domain.SessionRecord) {
			f.clock = f.clock.Add(time.Minute)
			f.copies.Dir(context.Background(), rec)
		},
		"direct sync": func(f *fixture, rec domain.SessionRecord) { go f.copies.Sync(context.Background(), rec.ID) },
		"update all":  func(f *fixture, _ domain.SessionRecord) { go f.copies.UpdateAll(context.Background()) },
	}
	for name, start := range starts {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.issuePlan(orchA, workerA, "feat/1", "a.txt")
			path, ok := f.dir(orchA)
			if !ok {
				t.Fatal("no copy")
			}
			f.push("feat/1", "", map[string]string{"second.txt": "two\n"})
			rec := f.rec(orchA)
			entered, release := make(chan struct{}), make(chan struct{})
			finish := sync.OnceFunc(func() { close(release) })
			defer finish()
			f.store.set(func() {
				f.store.hold = func() {
					entered <- struct{}{}
					<-release
				}
			})
			start(f, rec)
			<-entered
			f.store.set(func() { f.store.hold = nil })

			bounded, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			if err := f.copies.Stop(bounded); !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("stop with an update running = %v", err)
			}
			finish()
			if err := f.copies.Stop(context.Background()); err != nil {
				t.Fatal(err)
			}
			f.sync(orchA)
			wantNoFile(t, path, "second.txt")
		})
	}
}

// gate stops a git command where a test wants it: the command writes a line to
// entered and reads one from release. The test keeps both named pipes open, so
// neither side depends on which opens first.
type gate struct {
	entered, release string
	in, out          *os.File
}

func newGate(t *testing.T) gate {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell and named pipes")
	}
	dir := t.TempDir()
	g := gate{entered: filepath.Join(dir, "entered"), release: filepath.Join(dir, "release")}
	if out, err := exec.Command("mkfifo", g.entered, g.release).CombinedOutput(); err != nil {
		t.Fatalf("mkfifo: %v: %s", err, out)
	}
	for _, pipe := range []struct {
		path string
		file **os.File
	}{{g.entered, &g.in}, {g.release, &g.out}} {
		f, err := os.OpenFile(pipe.path, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		// Closing also lets go of a command a failed test left waiting.
		t.Cleanup(func() { _ = f.Close() })
		*pipe.file = f
	}
	return g
}

// wait returns once the command says it is there.
func (g gate) wait(t *testing.T) {
	t.Helper()
	got := make(chan error, 1)
	go func() {
		_, err := g.in.Read(make([]byte, 1))
		got <- err
	}()
	select {
	case err := <-got:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the held command never ran")
	}
}

// open lets the command go on.
func (g gate) open(t *testing.T) {
	t.Helper()
	if _, err := g.out.WriteString("go\n"); err != nil {
		t.Fatal(err)
	}
}

// holdCheckout makes the checkout of any *.slow file wait at the gate.
func (f *fixture) holdCheckout() gate {
	f.t.Helper()
	g := newGate(f.t)
	run(f.t, f.repo, "config", "filter.hold.smudge", "echo > '"+g.entered+"'; head -n 1 '"+g.release+"' >/dev/null; cat")
	write(f.t, filepath.Join(f.repo, ".git", "info"), "attributes", "*.slow filter=hold\n")
	return g
}

// A download is not worth waiting for, and nothing is written after cutting it.
func TestStopCutsADownload(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	f.push("feat/1", "", map[string]string{"second.txt": "two\n"})
	g := newGate(t)
	script := filepath.Join(t.TempDir(), "upload-pack")
	// Written by the helper's TERM trap, which a plain kill would never run.
	cleaned := filepath.Join(t.TempDir(), "cleaned")
	// cat is already running when ready is said, so the signal reaches it too,
	// and wait lets the trap run at once.
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntrap \"echo > '"+cleaned+"'; exit 1\" TERM\ncat '"+g.release+"' &\necho > '"+g.entered+"'\nwait\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	run(t, f.repo, "config", "remote.origin.uploadpack", script)
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.sync(orchA)
	}()
	g.wait(t)

	// Far less than the download would be given on its own.
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout/3)
	defer cancel()
	if err := f.copies.Stop(ctx); err != nil {
		t.Fatalf("stop = %v", err)
	}
	<-done
	wantNoFile(t, path, "second.txt")
	if _, err := os.Stat(cleaned); err != nil {
		t.Fatalf("the download was not given the chance to clean up: %v", err)
	}
}

// What is already writing the checkout is waited for, and ends up recorded.
func TestStopWaitsForACheckoutUnderWay(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	g := f.holdCheckout()
	next := f.push("feat/1", "", map[string]string{"z.slow": "slow\n"})
	go f.sync(orchA)
	g.wait(t)

	bounded, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := f.copies.Stop(bounded); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stop during a checkout = %v", err)
	}
	g.open(t)
	if err := f.copies.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	wantFile(t, path, "z.slow", "slow\n")
	if got := run(t, f.repo, "rev-parse", f.copies.ref(orchA, "head")); got != next {
		t.Fatalf("head = %s, want %s", got, next)
	}
}

// A move to target cut at each point, as a stop or a crash leaves it, then the
// branch moves again. Only a clean copy sitting at either end carries on; what
// holds anything else, the person's or half written, is left exactly as it is.
func TestCutMove(t *testing.T) {
	// beforeCheckout: next is written and nothing else happened.
	beforeCheckout := func(t *testing.T, f *fixture, path, old, target string) {
		run(t, f.repo, "fetch", "origin", "feat/1")
		run(t, f.repo, "update-ref", f.copies.ref(orchA, "next"), target)
	}
	// beforeRecording: the checkout is done and head still names the old commit.
	beforeRecording := func(t *testing.T, f *fixture, path, old, target string) {
		beforeCheckout(t, f, path, old, target)
		run(t, path, "checkout", "--detach", target)
	}
	// beforeHead: files and index are at target, HEAD is not.
	beforeHead := func(t *testing.T, f *fixture, path, old, target string) {
		beforeCheckout(t, f, path, old, target)
		run(t, path, "read-tree", "-u", "-m", "HEAD", target)
	}
	// midCheckout kills a real git while it writes: some files are new, HEAD and
	// the index are old and index.lock stays behind.
	midCheckout := func(t *testing.T, f *fixture, path, old, target string) {
		beforeCheckout(t, f, path, old, target)
		g := f.holdCheckout()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		cmd := process.CommandContext(ctx, "git", "-C", path, "checkout", "--detach", target)
		process.ConfigureTreeCancellation(cmd)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		g.wait(t)
		cancel()
		_ = cmd.Wait()
		run(t, f.repo, "config", "--unset", "filter.hold.smudge")
		wantFile(t, path, "a.txt", "two\n")
	}
	person := map[string]func(t *testing.T, path string){
		"untouched": nil,
		"edited":    func(t *testing.T, path string) { write(t, path, "base.txt", "mine\n") },
		"new file":  func(t *testing.T, path string) { write(t, path, "note.txt", "mine\n") },
		"committed": func(t *testing.T, path string) {
			write(t, path, "base.txt", "mine\n")
			run(t, path, "commit", "-m", "mine", "--", "base.txt")
		},
	}
	cuts := []struct {
		name string
		cut  func(t *testing.T, f *fixture, path, old, target string)
		// carries says an untouched copy goes on being updated.
		carries bool
		// lock is the abandoned index.lock a killed git leaves.
		lock bool
	}{
		{name: "before the checkout", cut: beforeCheckout, carries: true},
		{name: "before the checkout, lock left", cut: beforeCheckout, lock: true},
		{name: "during the checkout", cut: midCheckout},
		{name: "before HEAD moves", cut: beforeHead},
		{name: "before it is recorded", cut: beforeRecording, carries: true},
	}
	for _, cut := range cuts {
		for name, change := range person {
			t.Run(cut.name+"/"+name, func(t *testing.T) {
				if runtime.GOOS == "windows" && cut.name == "during the checkout" {
					t.Skip("shell and named pipes")
				}
				// A commit over a half written index is not something git offers.
				if name == "committed" && (cut.name == "during the checkout" || cut.name == "before HEAD moves" || cut.lock) {
					t.Skip("git refuses, or it would commit the move itself")
				}
				f := newFixture(t)
				f.issuePlan(orchA, workerA, "feat/1", "a.txt")
				path, ok := f.dir(orchA)
				if !ok {
					t.Fatal("no copy")
				}
				old := run(t, path, "rev-parse", "HEAD")
				target := f.push("feat/1", "", map[string]string{"a.txt": "two\n", "z.slow": "slow\n"})
				cut.cut(t, f, path, old, target)
				lock := run(t, path, "rev-parse", "--path-format=absolute", "--git-path", "index.lock")
				if cut.lock {
					write(t, filepath.Dir(lock), filepath.Base(lock), "")
				}
				if change != nil {
					change(t, path)
				}
				before := snapshot(t, path)

				f.push("feat/1", "", map[string]string{"third.txt": "three\n"})
				restarted := f.newCopies()
				restarted.Sync(context.Background(), orchA)

				if cut.carries && change == nil {
					wantFile(t, path, "third.txt", "three\n")
					if restarted.Held(orchA) {
						t.Fatal("held")
					}
					if got := run(t, f.repo, "for-each-ref", restarted.ref(orchA, "next")); got != "" {
						t.Fatalf("next left: %s", got)
					}
				} else {
					if got := snapshot(t, path); got != before {
						t.Fatalf("copy changed:\n%s\nwas:\n%s", got, before)
					}
					if !restarted.Held(orchA) {
						t.Fatal("not held")
					}
				}
				// Once the person clears the lock, nothing else stands in the way.
				if cut.lock && change == nil {
					if err := os.Remove(lock); err != nil {
						t.Fatal(err)
					}
					restarted.Sync(context.Background(), orchA)
					wantFile(t, path, "third.txt", "three\n")
				}
				if err := restarted.Remove(context.Background(), f.rec(orchA), true); err != nil {
					t.Fatal(err)
				}
				if got := run(t, f.repo, "for-each-ref", restarted.ref(orchA, "")); got != "" {
					t.Fatalf("refs left: %s", got)
				}
			})
		}
	}
}

// snapshot is the commit a checkout is on and every file it holds.
func snapshot(t *testing.T, path string) string {
	t.Helper()
	var out strings.Builder
	out.WriteString(run(t, path, "rev-parse", "HEAD") + "\n")
	err := filepath.WalkDir(path, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == ".git" {
			return err
		}
		content, err := os.ReadFile(name)
		out.WriteString(name + "=" + string(content) + "\n")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// Only a move that happened is ever taken as Delegient's: a checkout the person
// makes of the same commit afterwards stays theirs.
func TestPersonsCheckoutOfAnUnmadeMoveIsKept(t *testing.T) {
	tests := map[string]func(f *fixture, path, target string){
		// git refused, so the marker goes with the failure, even for a checkout
		// that looks like Delegient's own.
		"refused, then checked out detached": func(f *fixture, path, target string) {
			lock := run(f.t, path, "rev-parse", "--path-format=absolute", "--git-path", "index.lock")
			write(f.t, filepath.Dir(lock), filepath.Base(lock), "")
			f.sync(orchA)
			if err := os.Remove(lock); err != nil {
				f.t.Fatal(err)
			}
			run(f.t, path, "checkout", "--detach", target)
		},
		// git refused and the person then puts a branch of theirs on the target.
		"refused, then checked out on a branch": func(f *fixture, path, target string) {
			lock := run(f.t, path, "rev-parse", "--path-format=absolute", "--git-path", "index.lock")
			write(f.t, filepath.Dir(lock), filepath.Base(lock), "")
			f.sync(orchA)
			if err := os.Remove(lock); err != nil {
				f.t.Fatal(err)
			}
			run(f.t, path, "checkout", "-b", "mine", target)
		},
		// A stop leaves the marker behind; a branch is never Delegient's doing.
		"cut, then checked out on a branch": func(f *fixture, path, target string) {
			run(f.t, f.repo, "fetch", "origin", "feat/1")
			run(f.t, f.repo, "update-ref", f.copies.ref(orchA, "next"), target)
			run(f.t, path, "checkout", "-b", "mine", target)
		},
	}
	for name, person := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.issuePlan(orchA, workerA, "feat/1", "a.txt")
			path, ok := f.dir(orchA)
			if !ok {
				t.Fatal("no copy")
			}
			target := f.push("feat/1", "", map[string]string{"second.txt": "two\n"})
			person(f, path, target)
			before := run(t, path, "rev-parse", "--symbolic-full-name", "HEAD")

			f.push("feat/1", "", map[string]string{"third.txt": "three\n"})
			f.sync(orchA)

			wantNoFile(t, path, "third.txt")
			if got := run(t, path, "rev-parse", "--symbolic-full-name", "HEAD"); got != before || !f.copies.Held(orchA) {
				t.Fatalf("HEAD = %s, was %s, held = %v", got, before, f.copies.Held(orchA))
			}
		})
	}
}

// A marker left over is dropped once the copy is recorded where it already is.
func TestStaleMoveMarkerIsCleared(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	if _, ok := f.dir(orchA); !ok {
		t.Fatal("no copy")
	}
	run(t, f.repo, "update-ref", f.copies.ref(orchA, "next"), "refs/remotes/origin/main")
	f.sync(orchA)
	if got := run(t, f.repo, "for-each-ref", f.copies.ref(orchA, "next")); got != "" {
		t.Fatalf("next left: %s", got)
	}
}

// Every way a copy can be found against what was recorded of it. The copy was
// placed on a, the branch then reached b and, in some rows, c.
func TestMoveMarkerTable(t *testing.T) {
	heads := []string{"a", "b", "b on a branch", "other"}
	markers := []string{"none", "b", "old"}
	for _, head := range heads {
		for _, marker := range markers {
			for _, dirty := range []bool{false, true} {
				for _, source := range []string{"b", "c"} {
					name := fmt.Sprintf("HEAD %s, next %s, changed %v, source %s", head, marker, dirty, source)
					t.Run(name, func(t *testing.T) {
						f := newFixture(t)
						f.issuePlan(orchA, workerA, "feat/1", "a.txt")
						path, ok := f.dir(orchA)
						if !ok {
							t.Fatal("no copy")
						}
						commits := map[string]string{"a": run(t, path, "rev-parse", "HEAD"), "other": run(t, f.repo, "rev-parse", "origin/main")}
						commits["old"] = f.push("old", "main", map[string]string{"old.txt": "old\n"})
						commits["b"] = f.push("feat/1", "", map[string]string{"b.txt": "b\n"})
						run(t, f.repo, "fetch", "origin", "feat/1", "old")
						switch head {
						case "b", "other":
							run(t, path, "checkout", "--detach", commits[head])
						case "b on a branch":
							run(t, path, "checkout", "-b", "mine", commits["b"])
						}
						if marker != "none" {
							run(t, f.repo, "update-ref", f.copies.ref(orchA, "next"), commits[marker])
						}
						if dirty {
							write(t, path, "note.txt", "mine\n")
						}
						if source == "c" {
							commits["c"] = f.push("feat/1", "", map[string]string{"c.txt": "c\n"})
						}
						before := run(t, path, "rev-parse", "HEAD", "--symbolic-full-name", "HEAD")

						f.sync(orchA)

						// A changed copy is left alone, marker included. A clean one moves
						// from where it was placed, is recorded where a move of ours got
						// it, and is otherwise the person's.
						moves := !dirty && (head == "a" ||
							(head == "b" && (source == "b" || marker == "b")))
						wantHead, wantRecorded, wantNext := before, commits["a"], ""
						if moves {
							wantHead, wantRecorded = commits[source]+"\nHEAD", commits[source]
						}
						if dirty && marker != "none" {
							wantNext = commits[marker]
						}
						if got := run(t, path, "rev-parse", "HEAD", "--symbolic-full-name", "HEAD"); got != wantHead {
							t.Errorf("HEAD = %q, want %q", got, wantHead)
						}
						if got := run(t, f.repo, "rev-parse", f.copies.ref(orchA, "head")); got != wantRecorded {
							t.Errorf("head = %s, want %s", got, wantRecorded)
						}
						if got := run(t, f.repo, "for-each-ref", "--format=%(objectname)", f.copies.ref(orchA, "next")); got != wantNext {
							t.Errorf("next = %q, want %q", got, wantNext)
						}
						if got := f.copies.Held(orchA); got != !moves {
							t.Errorf("held = %v", got)
						}
					})
				}
			}
		}
	}
}

// Creating a copy anew and retiring one leave no marker behind either.
func TestRecreatedAndRetiredCopiesKeepNoMoveMarker(t *testing.T) {
	f := newFixture(t)
	f.issuePlan(orchA, workerA, "feat/1", "a.txt")
	path, ok := f.dir(orchA)
	if !ok {
		t.Fatal("no copy")
	}
	mark := func() { run(t, f.repo, "update-ref", f.copies.ref(orchA, "next"), "refs/remotes/origin/main") }
	unmarked := func() {
		t.Helper()
		if got := run(t, f.repo, "for-each-ref", f.copies.ref(orchA, "next")); got != "" {
			t.Fatalf("next left: %s", got)
		}
	}

	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	mark()
	f.sync(orchA)
	wantFile(t, path, "a.txt", "one\n")
	unmarked()

	f.store.set(func() { delete(f.store.plans, orchA) })
	mark()
	f.sync(orchA)
	if got, ok := f.dir(orchA); ok {
		t.Fatalf("still shows %s", got)
	}
	unmarked()
}
