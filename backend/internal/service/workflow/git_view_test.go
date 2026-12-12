package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

type fakeGit struct {
	push      time.Time
	pushOK    bool
	sync      IssueSync
	syncOK    bool
	pushCalls []string
	syncDirs  []string
}

func (f *fakeGit) LastPush(_ context.Context, dir, branch, remoteHead string) (time.Time, bool) {
	f.pushCalls = append(f.pushCalls, dir+"|"+branch+"|"+remoteHead)
	return f.push, f.pushOK
}

func (f *fakeGit) IssueSync(_ context.Context, dir, issueBranch, defaultBranch string) (IssueSync, bool) {
	f.syncDirs = append(f.syncDirs, dir+"|"+issueBranch+"|"+defaultBranch)
	return f.sync, f.syncOK
}

func gitService(st *planStore, ff FactsReader, g GitReader) *Service {
	return New(Deps{Store: st, Facts: ff, Git: g, Clock: func() time.Time { return t0.Add(1000 * time.Second) }})
}

func TestNodeGitViewFromBranchFacts(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(
		domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"},
		domain.WorkflowNode{ID: "b", WorkerSessionID: "w2"},
	)}
	pushed := t0.Add(-time.Hour)
	withBranch := sessionSnap(domain.StatusWorking, domain.ActivityActive, func(s *Snapshot) {
		s.Session.Metadata.WorkspacePath = "/ws/a"
		s.Session.BranchState = &domain.SessionBranchState{
			Branch: "feat/41", RemoteBranch: "origin/feat/41", RemoteHead: "abc", Unpushed: 2, Base: "feat/19", Behind: 3, Commits: 5,
		}
	})
	noFacts := sessionSnap(domain.StatusWorking, domain.ActivityActive, nil)
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": withBranch, "b": noFacts}}
	g := &fakeGit{push: pushed, pushOK: true}
	view, err := gitService(st, ff, g).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	got := view.Nodes[0].Git
	if got == nil || got.Branch != "feat/41" || got.RemoteBranch != "origin/feat/41" || got.UnpushedCommits != 2 || got.Commits != 5 ||
		got.Base != "feat/19" || got.BehindBase != 3 || got.LastPushedAt == nil || !got.LastPushedAt.Equal(pushed) {
		t.Fatalf("git = %+v", got)
	}
	if len(g.pushCalls) != 1 || g.pushCalls[0] != "/ws/a|feat/41|abc" {
		t.Fatalf("push lookups = %v", g.pushCalls)
	}
	if view.Nodes[1].Git != nil {
		t.Fatalf("a worker whose branch was never observed must report no git facts: %+v", view.Nodes[1].Git)
	}
}

func TestNodeGitViewNeverPushedHasNoPushTime(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a", WorkerSessionID: "w1"})}
	snap := sessionSnap(domain.StatusWorking, domain.ActivityActive, func(s *Snapshot) {
		s.Session.Metadata.WorkspacePath = "/ws/a"
		s.Session.BranchState = &domain.SessionBranchState{Branch: "feat/41", Unpushed: 4, Commits: 4}
	})
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": snap}}
	g := &fakeGit{}
	view, _ := gitService(st, ff, g).PlanByID(context.Background(), "plan1")
	got := view.Nodes[0].Git
	if got == nil || got.RemoteBranch != "" || got.UnpushedCommits != 4 || got.LastPushedAt != nil {
		t.Fatalf("git = %+v", got)
	}
	if len(g.pushCalls) != 0 {
		t.Fatalf("git must not be asked about a branch with no remote: %v", g.pushCalls)
	}
}

func TestIssueSyncViewFromOrchestratorWorkspace(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a"})}
	synced := t0.Add(-2 * time.Hour)
	orch := domain.Session{}
	orch.ID, orch.Kind = "orch", domain.KindOrchestrator
	orch.Metadata.WorkspacePath = "/ws/orch"
	ff := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": {}}, sessions: map[domain.SessionID]domain.Session{"orch": orch}}
	g := &fakeGit{sync: IssueSync{BehindDefault: 4, LastSyncedAt: &synced}, syncOK: true}
	view, err := gitService(st, ff, g).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	s := view.Issue.Sync
	if s == nil || s.BehindDefault != 4 || s.LastSyncedAt == nil || !s.LastSyncedAt.Equal(synced) {
		t.Fatalf("sync = %+v", s)
	}
	if len(g.syncDirs) != 1 || g.syncDirs[0] != "/ws/orch|feat/19|main" {
		t.Fatalf("sync lookups = %v", g.syncDirs)
	}

	g2 := &fakeGit{}
	view, _ = gitService(st, ff, g2).PlanByID(context.Background(), "plan1")
	if view.Issue.Sync != nil {
		t.Fatalf("git could not answer, so the plan must report no sync facts: %+v", view.Issue.Sync)
	}
	view, _ = gitService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if view.Issue.Sync != nil {
		t.Fatal("no git reader wired must report no sync facts")
	}
}

// detailFacts adds the optional final PR detail read to fakeFacts.
type detailFacts struct {
	*fakeFacts
	details PRDetails
	ok      bool
}

func (d detailFacts) FinalPRDetails(context.Context, domain.PRFacts) (PRDetails, bool, error) {
	return d.details, d.ok, nil
}

func TestFinalPRViewCarriesOpenedAtChecksAndChanges(t *testing.T) {
	st := &planStore{fakeStore: newFakeStore(domain.WorkflowNode{ID: "a"})}
	opened := t0.Add(-3 * time.Hour)
	base := &fakeFacts{snaps: map[domain.WorkflowNodeID]Snapshot{"a": {}}, hasFinal: true,
		finalPR: domain.PRFacts{URL: "https://github.com/o/r/pull/50", Number: 50, Draft: true, CI: domain.CIPassing}}
	ff := detailFacts{fakeFacts: base, ok: true, details: PRDetails{
		OpenedAt: opened, HasChanges: true, Files: 12, Additions: 300, Deletions: 40,
		Checks: []domain.PullRequestCheck{{Name: "build", Status: domain.PRCheckPassed, Conclusion: "success", URL: "u1", CommitHash: "abc"}, {Name: "lint", Status: domain.PRCheckInProgress}},
	}}
	view, err := gitService(st, ff, nil).PlanByID(context.Background(), "plan1")
	if err != nil {
		t.Fatal(err)
	}
	pr := view.FinalPR
	if pr == nil || pr.OpenedAt == nil || !pr.OpenedAt.Equal(opened) || pr.Changes == nil || pr.Changes.Files != 12 || pr.Changes.Additions != 300 ||
		pr.Changes.Deletions != 40 || len(pr.Checks) != 2 || pr.Checks[0].Name != "build" || pr.Checks[0].Status != "passed" ||
		pr.Checks[0].Conclusion != "success" || pr.Checks[0].URL != "u1" || pr.Checks[1].Status != "in_progress" {
		t.Fatalf("final PR = %+v", pr)
	}

	// Without the optional read the PR is returned as before, with no extras.
	view, _ = newService(st, base, nil).PlanByID(context.Background(), "plan1")
	if p := view.FinalPR; p == nil || p.OpenedAt != nil || p.Changes != nil || len(p.Checks) != 0 {
		t.Fatalf("plain final PR = %+v", p)
	}
}
