package pr_test

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

const taskBranch = "feat/wip-file"

// renamedWorld is a worker whose temporary branch Delegient renamed, never
// pushed, with no pull request of its own.
func renamedWorld(t *testing.T) *discardWorld {
	t.Helper()
	w := newDiscardWorld(t)
	w.git(w.repo, "push", "-q", "origin", ":"+workerBranch)
	w.git(w.repo, "branch", "-m", workerBranch, taskBranch)
	w.sessions[1].Metadata.Branch = taskBranch
	w.prs["mer-2"] = nil
	return w
}

func (w *discardWorld) kept(t *testing.T, plan domain.BranchDiscardPlan, branch string, remote bool, reason string) {
	t.Helper()
	got := plan.Run(context.Background())
	if !slices.ContainsFunc(got, func(k domain.KeptBranch) bool {
		return k.Branch == branch && k.Remote == remote && k.Reason == reason
	}) {
		t.Fatalf("kept = %+v, want %s remote=%v %s", got, branch, remote, reason)
	}
}

func TestDiscardDeletesARenamedTaskBranchNeverPushed(t *testing.T) {
	w := renamedWorld(t)
	sha := w.tip(w.repo, taskBranch)
	plan := w.plan()
	if got := listed(plan)[taskBranch]; got != sha+" mer-2" {
		t.Fatalf("listed = %q, want its unintegrated commit", got)
	}
	if kept := plan.Run(context.Background()); len(keptFor(kept, taskBranch)) != 0 {
		t.Fatalf("kept = %+v", kept)
	}
	w.gone(taskBranch)
}

func TestDiscardDeletesARenamedTaskBranchWithNoCommits(t *testing.T) {
	w := renamedWorld(t)
	w.git(w.repo, "worktree", "remove", "--force", w.worktree)
	w.git(w.repo, "update-ref", "refs/heads/"+taskBranch, "main")
	plan := w.plan()
	if got := listed(plan)[taskBranch]; got != "" {
		t.Fatalf("listed = %q, want nothing", got)
	}
	plan.Run(context.Background())
	w.gone(taskBranch)
}

func TestDiscardDeletesARenamedTaskBranchPushedFromHere(t *testing.T) {
	w := renamedWorld(t)
	w.git(w.repo, "push", "-q", "origin", taskBranch)
	w.discard()
	w.gone(taskBranch)
}

func TestDiscardKeepsAndNamesACopyPushedUnderAnotherName(t *testing.T) {
	w := renamedWorld(t)
	w.git(w.repo, "push", "-q", "origin", taskBranch+":chore/other-name")
	w.kept(t, w.plan(), "chore/other-name", true, domain.KeptNotCreated)
	w.gone(taskBranch)
	if w.tip(w.bare, "chore/other-name") == "" {
		t.Fatal("the copy under another name was deleted")
	}
}

// A copy of the same name that this clone never pushed is someone's.
func TestDiscardKeepsARemoteNamesakeItNeverPushed(t *testing.T) {
	w := renamedWorld(t)
	w.git(w.bare, "update-ref", "refs/heads/"+taskBranch, "main")
	w.git(w.repo, "fetch", "-q", "origin")
	w.kept(t, w.plan(), taskBranch, true, domain.KeptNotCreated)
	if w.tip(w.repo, taskBranch) != "" || w.tip(w.bare, taskBranch) == "" {
		t.Fatal("want the local branch gone and the other one at the provider")
	}
}

func TestDiscardNeverTakesABranchForItsName(t *testing.T) {
	w := renamedWorld(t)
	w.git(w.repo, "branch", "feat/wip-file-2", "main")
	w.git(w.repo, "branch", "chore/wip-file", taskBranch)
	w.discard()
	for _, branch := range []string{"feat/wip-file-2", "chore/wip-file"} {
		if w.tip(w.repo, branch) == "" {
			t.Errorf("%s was deleted", branch)
		}
	}
}

// Deleted and made again by the person, under the name the task had.
func TestDiscardKeepsABranchMadeAgainUnderTheSameName(t *testing.T) {
	w := renamedWorld(t)
	w.renamedFrom["mer-2"] = workerBranch
	w.created["mer-2"] = taskBranch
	w.git(w.repo, "worktree", "remove", "--force", w.worktree)
	w.git(w.repo, "branch", "-D", taskBranch)
	w.git(w.repo, "branch", taskBranch, "main")
	w.kept(t, w.plan(), taskBranch, false, domain.KeptNotCreated)
}

// Renamed before the record followed: Git's own log of the rename proves it.
// Once that log expired only the record can, and without it the branch stays.
func TestDiscardOfARenameWhoseLogExpired(t *testing.T) {
	for name, recorded := range map[string]bool{"recorded": true, "not recorded": false} {
		t.Run(name, func(t *testing.T) {
			w := renamedWorld(t)
			w.created["mer-2"] = workerBranch
			if recorded {
				w.created["mer-2"], w.renamedFrom["mer-2"] = taskBranch, workerBranch
			}
			w.git(w.repo, "worktree", "remove", "--force", w.worktree)
			w.git(w.repo, "reflog", "expire", "--expire=all", "--all")
			plan := w.plan()
			if !recorded {
				w.kept(t, plan, taskBranch, false, domain.KeptNotCreated)
				return
			}
			plan.Run(context.Background())
			w.gone(taskBranch)
		})
	}
}

// A workspace records no created branch: the log of each repository proves the
// rename.
func TestDiscardDeletesARenamedTaskBranchInEveryRepository(t *testing.T) {
	w := renamedWorld(t)
	child := filepath.Join(w.repo, "api")
	bare := filepath.Join(t.TempDir(), "api.git")
	w.git(w.repo, "init", "--bare", "-b", "main", bare)
	w.git(w.repo, "init", "-b", "main", child)
	w.git(child, "commit", "--allow-empty", "-m", "seed")
	w.git(child, "remote", "add", "origin", bare)
	w.children = []domain.WorkspaceRepoRecord{{Name: "api", RelativePath: "api", RepoOriginURL: "api", DefaultBranch: "main"}}
	w.bares = map[string]string{"api": bare}
	w.created = nil
	w.git(child, "branch", workerBranch)
	w.commitOn(child, workerBranch)
	w.git(child, "branch", "-m", workerBranch, taskBranch)
	w.git(child, "push", "-q", "origin", taskBranch)

	w.discard()

	for _, repo := range []string{w.repo, child, bare} {
		if w.tip(repo, taskBranch) != "" {
			t.Errorf("%s stayed in %s", taskBranch, repo)
		}
	}
}
