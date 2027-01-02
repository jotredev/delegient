package planning_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
)

func (w *launchWorld) launchWorker(requestID, id string) (planning.LaunchResult, error) {
	return w.l.Launch(context.Background(), "p", planning.LaunchInput{
		IdeaIDs: []string{id}, RequestID: requestID, Target: domain.PlanningTargetWorker,
	})
}

// readyForWorker is an idea with its issue.
func (w *launchWorld) readyForWorker() string {
	id := w.newIdea("Alpha", "## Qué es\n\nalpha body\n")
	w.tie(id, 7)
	return id
}

// started is the session of a launch that did not have to wait.
func (w *launchWorld) started(id string) domain.SessionID {
	w.f.t.Helper()
	out, err := w.launchWorker("r1", id)
	if err != nil || out.Queued || out.SessionID == "" {
		w.f.t.Fatalf("launch = %+v, %v", out, err)
	}
	return out.SessionID
}

func (w *launchWorld) dispatch() {
	w.f.t.Helper()
	if err := w.queue.Dispatch(context.Background(), "p"); err != nil {
		w.f.t.Fatal(err)
	}
}

// fill leaves the project with no place for another worker.
func (w *launchWorld) fill() domain.SessionID {
	w.limit = 1
	return w.f.session(domain.KindWorker, "")
}

func TestAWorkerGetsTheDocumentTiedToItsIssue(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.readyForWorker()
	session := w.started(a)

	if len(w.workers) != 1 || len(w.spawns) != 0 {
		t.Fatalf("workers = %d, orchestrators = %d", len(w.workers), len(w.spawns))
	}
	cfg := w.workers[0]
	// No agent is named, so the project's worker agent takes it.
	if cfg.Kind != domain.KindWorker || cfg.Harness != "" || cfg.ParentSessionID != "" ||
		cfg.IssueID != "https://github.com/o/r/issues/7" || cfg.TrackerProvider != domain.TrackerProviderGitHub || cfg.DisplayName != "Alpha" {
		t.Fatalf("spawn = %+v", cfg)
	}
	for _, want := range []string{"Alpha", "alpha body", "https://github.com/o/r/issues/7", "Closes o/r#7"} {
		if !strings.Contains(cfg.Prompt, want) {
			t.Fatalf("prompt lacks %q:\n%s", want, cfg.Prompt)
		}
	}
	v := w.view(a)
	if v.Status != "running" || v.Launches[0].Target != "worker" || v.Launches[0].SessionID != string(session) || v.Progress != nil {
		t.Fatalf("idea = %+v", v.IdeaView)
	}
}

func TestAWorkerNeedsTheIssue(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.newIdea("Alpha", "a")
	if _, err := w.launchWorker("r1", a); errCode(t, err) != "PLANNING_ISSUE_REQUIRED" || len(w.workers) != 0 || len(w.view(a).Launches) != 0 {
		t.Fatalf("err = %v", err)
	}
}

func TestAnImplementedIdeaIsNotLaunchedOrGivenAnIssue(t *testing.T) {
	ctx := context.Background()
	w := newLaunchWorld(t)
	a := w.newIdea("Alpha", "a")
	if _, err := w.f.svc.SetDone(ctx, a, true); err != nil {
		t.Fatal(err)
	}
	for _, target := range []domain.PlanningLaunchTarget{domain.PlanningTargetOrchestrator, domain.PlanningTargetWorker} {
		_, err := w.l.Launch(ctx, "p", planning.LaunchInput{IdeaIDs: []string{a}, RequestID: "r-" + string(target), Target: target})
		if errCode(t, err) != "PLANNING_IDEA_IMPLEMENTED" {
			t.Fatalf("%s: %v", target, err)
		}
	}
	for _, preview := range []bool{true, false} {
		_, err := w.l.CreateIssues(ctx, "p", planning.IssuesInput{IdeaIDs: []string{a}, Preview: preview})
		if errCode(t, err) != "PLANNING_IDEA_IMPLEMENTED" {
			t.Fatalf("preview %v: %v", preview, err)
		}
	}
	if len(w.spawns)+len(w.workers)+len(w.created) != 0 {
		t.Fatalf("something started: %d %d %d", len(w.spawns), len(w.workers), len(w.created))
	}
}

func TestAQueuedWorkerIsNotLaunchedAgainEvenAfterARestart(t *testing.T) {
	ctx := context.Background()
	w := newLaunchWorld(t)
	a := w.readyForWorker()
	w.fill()

	out, err := w.launchWorker("r1", a)
	if err != nil || !out.Queued || out.SessionID != "" {
		t.Fatalf("launch = %+v, %v", out, err)
	}
	check := func() {
		t.Helper()
		v := w.view(a)
		if v.Status != "queued" || len(v.Launches) != 1 || !v.Launches[0].Queued {
			t.Fatalf("idea = %+v", v.IdeaView)
		}
		for _, again := range []struct {
			id     string
			target domain.PlanningLaunchTarget
		}{{"r1", domain.PlanningTargetWorker}, {"r2", domain.PlanningTargetWorker}, {"r3", domain.PlanningTargetOrchestrator}} {
			got, err := w.l.Launch(ctx, "p", planning.LaunchInput{IdeaIDs: []string{a}, RequestID: again.id, Target: again.target})
			if err != nil || !got.Queued {
				t.Fatalf("%s: %+v, %v", again.id, got, err)
			}
		}
		view, err := w.queue.List(ctx, "p")
		if err != nil || len(view.Entries) != 1 || len(w.spawns)+len(w.workers) != 0 {
			t.Fatalf("queue = %+v, %v", view.Entries, err)
		}
	}
	check()
	w.l.Sweep(ctx)
	w.f.restart()
	w.build()
	check()
}

func TestAWorkerLeavingTheQueueIsRunning(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.readyForWorker()
	busy := w.fill()
	if _, err := w.launchWorker("r1", a); err != nil {
		t.Fatal(err)
	}
	w.end(busy)
	w.dispatch()
	v := w.view(a)
	if v.Status != "running" || v.Launches[0].SessionID == "" || v.Launches[0].Queued || len(w.workers) != 1 {
		t.Fatalf("idea = %+v, workers = %d", v.IdeaView, len(w.workers))
	}
	if !strings.Contains(w.workers[0].Prompt, "alpha body") {
		t.Fatalf("prompt = %s", w.workers[0].Prompt)
	}
}

func TestAWorkerThatNeverStartsCanBeLaunchedAgain(t *testing.T) {
	for name, drop := range map[string]func(*launchWorld){
		"removed from the queue": func(w *launchWorld) {
			view, err := w.queue.List(context.Background(), "p")
			if err != nil {
				w.f.t.Fatal(err)
			}
			if err := w.queue.Remove(context.Background(), "p", view.Entries[0].ID, true); err != nil {
				w.f.t.Fatal(err)
			}
		},
		"it failed to start": func(w *launchWorld) {
			w.spawnErr = errors.New("no agent")
			w.limit = 2
			w.dispatch()
			w.spawnErr = nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newLaunchWorld(t)
			a := w.readyForWorker()
			w.fill()
			if _, err := w.launchWorker("r1", a); err != nil {
				t.Fatal(err)
			}
			drop(w)
			if v := w.view(a); v.Status == "queued" || v.Status == "running" || len(v.Launches) != 0 {
				t.Fatalf("idea = %+v", v.IdeaView)
			}
			w.limit = 5
			if out, err := w.launchWorker("r2", a); err != nil || out.SessionID == "" {
				t.Fatalf("launch again = %+v, %v", out, err)
			}
		})
	}
}

func TestACutWhileLaunchingStartsNothingTwice(t *testing.T) {
	t.Run("before the worker exists", func(t *testing.T) {
		w := newLaunchWorld(t)
		a := w.readyForWorker()
		w.spawnErr = errors.New("daemon stopped")
		if _, err := w.launchWorker("r1", a); err == nil {
			t.Fatal("want the failure")
		}
		w.spawnErr = nil
		if out, err := w.launchWorker("r1", a); err != nil || out.SessionID == "" || len(w.workers) != 1 {
			t.Fatalf("retry = %+v, %v", out, err)
		}
	})
	// The app may have lost the request id with the answer.
	for _, retry := range []string{"r1", "r2"} {
		t.Run("after the worker exists, retried as "+retry, func(t *testing.T) {
			w := newLaunchWorld(t)
			a := w.readyForWorker()
			w.loseSpawn = true
			if _, err := w.launchWorker("r1", a); err == nil {
				t.Fatal("want the lost answer")
			}
			w.f.restart()
			w.build()
			out, err := w.launchWorker(retry, a)
			if err != nil || out.SessionID == "" || len(w.workers) != 1 || len(w.view(a).Launches) != 1 {
				t.Fatalf("retry = %+v, %v, workers = %d", out, err, len(w.workers))
			}
		})
	}
	t.Run("after the issue, before the worker", func(t *testing.T) {
		ctx := context.Background()
		w := newLaunchWorld(t)
		a := w.newIdea("Alpha", "a")
		create := func() {
			preview, err := w.l.CreateIssues(ctx, "p", planning.IssuesInput{IdeaIDs: []string{a}, Preview: true})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.l.CreateIssues(ctx, "p", planning.IssuesInput{IdeaIDs: []string{a}, Fingerprints: map[string]string{a: preview.Results[0].Fingerprint}}); err != nil {
				t.Fatal(err)
			}
		}
		create()
		w.f.restart()
		w.build()
		create()
		w.started(a)
		if len(w.created) != 1 || len(w.workers) != 1 {
			t.Fatalf("issues = %d, workers = %d", len(w.created), len(w.workers))
		}
	})
}

func TestSimultaneousLaunchesStartOneWorker(t *testing.T) {
	for name, full := range map[string]bool{"with a place": false, "queued": true} {
		t.Run(name, func(t *testing.T) {
			w := newLaunchWorld(t)
			a := w.readyForWorker()
			if full {
				w.fill()
			}
			var wg sync.WaitGroup
			for i := range 8 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					id := "same"
					if i%2 == 0 {
						id = "r" + strings.Repeat("x", i+1)
					}
					if _, err := w.launchWorker(id, a); err != nil {
						t.Error(err)
					}
				}()
			}
			wg.Wait()
			view, err := w.queue.List(context.Background(), "p")
			if err != nil {
				t.Fatal(err)
			}
			if got := len(w.workers) + len(view.Entries); got != 1 || len(w.view(a).Launches) != 1 {
				t.Fatalf("started or queued = %d", got)
			}
		})
	}
}

func TestAWorkersMergedPullRequestImplementsTheIdea(t *testing.T) {
	for name, tc := range map[string]struct {
		merged, closedBefore bool
		after                func(*launchWorld, domain.SessionID, string)
		want                 bool
	}{
		"running":                        {merged: true, want: true},
		"ended":                          {merged: true, after: func(w *launchWorld, id domain.SessionID, _ string) { w.end(id) }, want: true},
		"deleted before any sweep":       {merged: true, after: func(w *launchWorld, id domain.SessionID, _ string) { w.remove(id) }, want: true},
		"deleted and merged later":       {after: func(w *launchWorld, id domain.SessionID, url string) { w.remove(id); w.merged(url) }, want: true},
		"merged after a closed one":      {merged: true, closedBefore: true, want: true},
		"its pull request is still open": {},
		"deleted with it still open":     {after: func(w *launchWorld, id domain.SessionID, _ string) { w.remove(id) }},
		"seen open, then merged, deleted": {after: func(w *launchWorld, id domain.SessionID, url string) {
			w.sweep()
			w.merged(url)
			w.sweep()
			w.remove(id)
		}, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newLaunchWorld(t)
			a := w.readyForWorker()
			session := w.started(a)
			if tc.closedBefore {
				w.pr(session, 1, false, true)
			}
			url := w.pr(session, 2, tc.merged, false)
			if tc.after != nil {
				tc.after(w, session, url)
			}
			w.sweep()
			if got := w.view(a).Status; (got == "done") != tc.want {
				t.Fatalf("status = %s, want done=%v", got, tc.want)
			}
		})
	}
}

// A worker that started from the queue may be deleted before anything noted
// which session its launch got.
func TestAQueuedWorkerDeletedUnseenKeepsItsPullRequest(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.readyForWorker()
	busy := w.fill()
	if _, err := w.launchWorker("r1", a); err != nil {
		t.Fatal(err)
	}
	w.end(busy)
	w.dispatch()
	rec, ok, err := w.f.store.GetSessionByClientRequestID(context.Background(), "planning:p:r1")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	w.pr(rec.ID, 3, true, false)
	w.remove(rec.ID)
	w.sweep()
	if got := w.view(a).Status; got != "done" {
		t.Fatalf("status = %s", got)
	}
}

// An asynchronous start answers with its session and may fail afterwards,
// leaving a session that is open and will never work.
func TestAPlanWhoseStartFailedAfterwardsCanBeLaunchedAgain(t *testing.T) {
	ctx := context.Background()
	for _, target := range []domain.PlanningLaunchTarget{domain.PlanningTargetWorker, domain.PlanningTargetOrchestrator} {
		t.Run(string(target), func(t *testing.T) {
			w := newLaunchWorld(t)
			a := w.readyForWorker()
			launch := func(requestID string) planning.LaunchResult {
				t.Helper()
				out, err := w.l.Launch(ctx, "p", planning.LaunchInput{IdeaIDs: []string{a}, RequestID: requestID, Target: target})
				if err != nil || out.SessionID == "" {
					t.Fatalf("launch %s = %+v, %v", requestID, out, err)
				}
				return out
			}
			failed := launch("r1").SessionID
			if _, err := w.f.store.SetSessionProvisionState(ctx, failed, domain.SessionProvisionFailed, "setup failed", w.f.now); err != nil {
				t.Fatal(err)
			}
			// Back to what it was before any launch.
			if v := w.view(a); v.Status != "idea" {
				t.Fatalf("status after the start failed = %q", v.Status)
			}
			again := launch("r2").SessionID
			if v := w.view(a); again == failed || v.Status != "running" {
				t.Fatalf("relaunch = %s after %s, status %q", again, failed, v.Status)
			}
		})
	}
}
