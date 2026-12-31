package planning_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	workflowsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/workflow"
)

func (w *launchWorld) pr(session domain.SessionID, n int, merged, closed bool) string {
	w.f.t.Helper()
	url := fmt.Sprintf("https://github.com/o/r/pull/%d", n)
	err := w.f.store.WritePR(context.Background(), domain.PullRequest{
		URL: url, SessionID: session, Number: n, Host: "github.com", Repo: "o/r",
		Merged: merged, Closed: closed, UpdatedAt: w.f.now,
	}, nil, nil)
	if err != nil {
		w.f.t.Fatal(err)
	}
	return url
}

func (w *launchWorld) end(id domain.SessionID) {
	w.f.t.Helper()
	rec, _, err := w.f.store.GetSession(context.Background(), id)
	if err != nil {
		w.f.t.Fatal(err)
	}
	rec.IsTerminated = true
	if err := w.f.store.UpdateSession(context.Background(), rec); err != nil {
		w.f.t.Fatal(err)
	}
}

// remove deletes a session as deleting an orchestrator does: its PR rows go.
func (w *launchWorld) remove(ids ...domain.SessionID) {
	w.f.t.Helper()
	for _, id := range ids {
		w.end(id)
		if ok, err := w.f.store.DeleteTerminatedSession(context.Background(), id); err != nil || !ok {
			w.f.t.Fatal(ok, err)
		}
	}
}

func (w *launchWorld) merged(url string) {
	w.remote[url] = ports.SCMPRObservation{URL: url, Merged: true}
}

func (w *launchWorld) sweep() {
	w.f.now = w.f.now.Add(10 * time.Minute)
	w.l.Sweep(context.Background())
}

func TestCompletion(t *testing.T) {
	plan := func(w *launchWorld, orch domain.SessionID, status, finalURL string) {
		view := workflowsvc.PlanView{ID: "plan-1", Status: status, Issue: workflowsvc.IssueView{Number: 7, URL: "https://github.com/o/r/issues/7"}}
		if finalURL != "" {
			view.FinalPR = &workflowsvc.FinalPRView{URL: finalURL, Number: 9}
		}
		w.plans[orch] = view
		w.byID["plan-1"] = view
	}
	for name, tc := range map[string]struct {
		act  func(w *launchWorld, orch domain.SessionID)
		done bool
	}{
		"no plan, every PR merged": {func(w *launchWorld, orch domain.SessionID) {
			worker := w.f.session(domain.KindWorker, orch)
			w.pr(orch, 1, true, false)
			w.pr(worker, 2, true, false)
		}, true},
		"no plan, one PR open": {func(w *launchWorld, orch domain.SessionID) {
			worker := w.f.session(domain.KindWorker, orch)
			w.pr(worker, 1, true, false)
			w.pr(orch, 2, false, false)
		}, false},
		"no plan, a PR closed without merging": {func(w *launchWorld, orch domain.SessionID) {
			w.pr(orch, 1, false, true)
		}, false},
		"no plan, no PR at all": {func(*launchWorld, domain.SessionID) {}, false},
		"no plan, a live worker has no PR yet": {func(w *launchWorld, orch domain.SessionID) {
			w.pr(orch, 1, true, false)
			w.f.session(domain.KindWorker, orch)
		}, false},
		"plan, only the sub PR merged": {func(w *launchWorld, orch domain.SessionID) {
			worker := w.f.session(domain.KindWorker, orch)
			w.pr(worker, 1, true, false)
			plan(w, orch, "ready", "")
		}, false},
		"plan integrated": {func(w *launchWorld, orch domain.SessionID) {
			plan(w, orch, "integrated", "https://github.com/o/r/pull/9")
		}, true},
		"no plan, orchestrator terminated, PR merged later": {func(w *launchWorld, orch domain.SessionID) {
			url := w.pr(orch, 1, false, false)
			w.sweep()
			w.end(orch)
			w.merged(url)
		}, true},
		"no plan, orchestrator deleted, PR merged later": {func(w *launchWorld, orch domain.SessionID) {
			worker := w.f.session(domain.KindWorker, orch)
			url := w.pr(worker, 1, false, false)
			w.sweep()
			w.remove(worker, orch)
			w.merged(url)
		}, true},
		"plan, orchestrator deleted, final PR merged later": {func(w *launchWorld, orch domain.SessionID) {
			plan(w, orch, "ready", "https://github.com/o/r/pull/9")
			w.sweep()
			delete(w.plans, orch)
			w.byID["plan-1"] = workflowsvc.PlanView{ID: "plan-1", Status: "ready"}
			w.remove(orch)
			w.merged("https://github.com/o/r/pull/9")
		}, true},
		"no plan, orchestrator deleted while a worker had no PR": {func(w *launchWorld, orch domain.SessionID) {
			w.pr(orch, 1, true, false)
			worker := w.f.session(domain.KindWorker, orch)
			w.sweep()
			// Deleting stops the orchestrator first, then removes its workers.
			w.end(orch)
			w.remove(worker)
			w.sweep()
			w.remove(orch)
		}, false},
		"no plan, orchestrator deleted before any PR existed": {func(w *launchWorld, orch domain.SessionID) {
			first := w.f.session(domain.KindWorker, orch)
			second := w.f.session(domain.KindWorker, orch)
			w.sweep()
			w.pr(first, 1, true, false)
			w.sweep()
			w.end(orch)
			w.remove(first, second, orch)
		}, false},
		"no plan, a worker ends without a PR": {func(w *launchWorld, orch domain.SessionID) {
			w.pr(orch, 1, true, false)
			worker := w.f.session(domain.KindWorker, orch)
			w.sweep()
			w.end(worker)
		}, true},
		"deleted with nothing merged": {func(w *launchWorld, orch domain.SessionID) {
			w.pr(orch, 1, false, false)
			w.sweep()
			w.remove(orch)
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			w := newLaunchWorld(t)
			a := w.newIdea("Alpha", "a")
			orch, err := w.launch("r1", a)
			if err != nil {
				t.Fatal(err)
			}
			tc.act(w, orch)
			w.sweep()
			if got := w.view(a).Status; (got == "done") != tc.done {
				t.Fatalf("status = %s, want done=%v", got, tc.done)
			}
		})
	}
}

func TestPlanRegistrationTiesItsIssueToEveryLaunchedIdea(t *testing.T) {
	w := newLaunchWorld(t)
	a, b := w.newIdea("Alpha", "a"), w.newIdea("Beta", "b")
	orch, err := w.launch("r1", a, b)
	if err != nil {
		t.Fatal(err)
	}
	w.plans[orch] = workflowsvc.PlanView{ID: "plan-1", Status: "running", Issue: workflowsvc.IssueView{Number: 7, URL: "https://github.com/o/r/issues/7"}}
	w.sweep()
	for _, id := range []string{a, b} {
		if v := w.view(id); v.Issue == nil || v.Issue.Number != 7 || v.Issue.Repo != "o/r" {
			t.Fatalf("issue = %+v", v.Issue)
		}
	}
}

func TestThePlanIssueKeepsTheRepositoryItLivesIn(t *testing.T) {
	for address, want := range map[string]domain.PlanningIssue{
		"https://github.com/org/app/issues/7":                 {Provider: "github", Repo: "org/app"},
		"https://gitlab.com/org/sub/app/-/issues/7":           {Provider: "gitlab", Repo: "org/sub/app"},
		"https://git.example.com/org/sub/deep/app/-/issues/7": {Provider: "gitlab", Repo: "org/sub/deep/app"},
		"https://gitlab.com/org/sub/app/-/work_items/7":       {Provider: "gitlab", Repo: "org/sub/app"},
		// Without an address the project's tracker is all there is.
		"": {Provider: "github", Repo: "org/backlog"},
	} {
		t.Run(address, func(t *testing.T) {
			w := newLaunchWorld(t)
			w.repo.Native = "org/backlog"
			a := w.newIdea("Alpha", "a")
			orch, err := w.launch("r1", a)
			if err != nil {
				t.Fatal(err)
			}
			w.plans[orch] = workflowsvc.PlanView{ID: "plan-1", Status: "running", Issue: workflowsvc.IssueView{Number: 7, URL: address}}
			w.sweep()
			got := w.view(a).Issue
			if got == nil || got.Provider != want.Provider || got.Repo != want.Repo || got.Number != 7 || got.URL != address {
				t.Fatalf("issue = %+v, want %s in %s", got, want.Provider, want.Repo)
			}
		})
	}
}

func TestOpeningPlanningChecksIssuesEveryFewMinutes(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.newIdea("Alpha", "a")
	w.tie(a, 7)
	open := func() {
		if _, err := w.l.Ideas(context.Background(), "p"); err != nil {
			t.Fatal(err)
		}
	}
	w.states["o/r#7"] = domain.IssueCancelled
	open()
	open()
	if w.gets != 1 || w.view(a).Status == "done" {
		t.Fatalf("gets = %d, status = %s", w.gets, w.view(a).Status)
	}
	w.states["o/r#7"] = domain.IssueDone
	w.f.now = w.f.now.Add(5 * time.Minute)
	open()
	if w.view(a).Status != "done" {
		t.Fatalf("status = %s", w.view(a).Status)
	}
}

func TestLaunchPullRequestsSurviveDeletionAndRestart(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.newIdea("Alpha", "a")
	orch, err := w.launch("r1", a)
	if err != nil {
		t.Fatal(err)
	}
	url := w.pr(orch, 1, false, false)
	w.sweep()
	w.remove(orch)
	w.f.open()
	w.build()
	w.sweep()
	if got := w.view(a).Status; got == "done" {
		t.Fatal("done before the pull request merged")
	}
	w.merged(url)
	w.sweep()
	if got := w.view(a).Status; got != "done" {
		t.Fatalf("status = %s, want done", got)
	}
}

func TestDeletingAnIdeaDropsItsLaunchPullRequests(t *testing.T) {
	w := newLaunchWorld(t)
	ctx := context.Background()
	a := w.newIdea("Alpha", "a")
	orch, err := w.launch("r1", a)
	if err != nil {
		t.Fatal(err)
	}
	w.pr(orch, 1, false, false)
	w.sweep()
	launches, err := w.f.store.ListPlanningIdeaLaunches(ctx, a)
	if err != nil || len(launches) != 1 {
		t.Fatal(launches, err)
	}
	work, err := w.f.store.GetPlanningLaunchWork(ctx, launches[0].ID)
	if err != nil || len(work.PRs) != 1 {
		t.Fatal(work, err)
	}
	if err := w.f.store.DeletePlanningIdea(ctx, a); err != nil {
		t.Fatal(err)
	}
	work, err = w.f.store.GetPlanningLaunchWork(ctx, launches[0].ID)
	if err != nil || len(work.PRs) != 0 {
		t.Fatalf("work = %+v, %v; want none", work, err)
	}
}

func TestReplacingAnOrchestratorHandsOverItsLaunches(t *testing.T) {
	w := newLaunchWorld(t)
	ctx := context.Background()
	a := w.newIdea("Alpha", "a")
	old, err := w.launch("r1", a)
	if err != nil {
		t.Fatal(err)
	}
	// Opened after the last sweep, so only the hand over can keep it.
	url := w.pr(old, 1, false, false)
	if holds, err := w.f.store.OrchestratorHoldsWork(ctx, old); err != nil || !holds {
		t.Fatalf("holds = %v, %v; an unfinished idea is work", holds, err)
	}
	w.end(old)
	next := w.f.session(domain.KindOrchestrator, "")
	if err := w.f.store.ReassignOrchestrator(ctx, old, next, w.f.now); err != nil {
		t.Fatal(err)
	}

	view := w.view(a)
	if view.Status != "running" || view.Launches[len(view.Launches)-1].OrchestratorSessionID != string(next) {
		t.Fatalf("view = %+v, want running in %s", view, next)
	}
	again, err := w.launch("r2", a)
	if err != nil || again != next || len(w.spawns) != 1 {
		t.Fatalf("relaunch = %s, %v, %d spawns; want the successor", again, err, len(w.spawns))
	}
	w.remove(old)
	w.sweep()
	w.merged(url)
	w.sweep()
	if got := w.view(a).Status; got != "done" {
		t.Fatalf("status = %s, want done", got)
	}
}
