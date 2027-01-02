package planning_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/workerqueue"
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

func TestRetryingAFailedStartKeepsThePlanWithThatSession(t *testing.T) {
	ctx := context.Background()
	w := newLaunchWorld(t)
	a := w.readyForWorker()
	first := w.started(a)
	// It fails, and the person retries it from the session itself.
	for _, state := range []domain.SessionProvisionState{domain.SessionProvisionFailed, domain.SessionProvisionReady} {
		if _, err := w.f.store.SetSessionProvisionState(ctx, first, state, "", w.f.now); err != nil {
			t.Fatal(err)
		}
	}
	if v := w.view(a); v.Status != "running" || v.Launches[0].SessionID != string(first) {
		t.Fatalf("idea = %+v", v.IdeaView)
	}
	if out, err := w.launchWorker("r2", a); err != nil || out.SessionID != first || len(w.workers) != 1 {
		t.Fatalf("launch = %+v, %v, workers = %d", out, err, len(w.workers))
	}
}

func TestAQueuedWorkerCannotBeRemovedWhileItStarts(t *testing.T) {
	ctx := context.Background()
	w := newLaunchWorld(t)
	a := w.readyForWorker()
	busy := w.fill()
	if _, err := w.launchWorker("r1", a); err != nil {
		t.Fatal(err)
	}
	view, err := w.queue.List(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	var removed error
	w.whileSpawning = func() {
		removed = w.queue.Remove(ctx, "p", view.Entries[0].ID, true)
		if v := w.view(a); v.Status != "queued" {
			t.Errorf("status while starting = %q", v.Status)
		}
	}
	w.end(busy)
	w.dispatch()
	if !errors.Is(removed, workerqueue.ErrEntryStarting) {
		t.Fatalf("remove = %v", removed)
	}
	if v := w.view(a); v.Status != "running" {
		t.Fatalf("status = %q", v.Status)
	}
}

// A start answers with its session before the request is confirmed, and a
// failure at that point removes the session.
func TestAnUnconfirmedStartKeepsThePlanReserved(t *testing.T) {
	ctx := context.Background()
	for _, target := range []domain.PlanningLaunchTarget{domain.PlanningTargetWorker, domain.PlanningTargetOrchestrator} {
		// pending leaves a launch whose session is there and unconfirmed.
		pending := func(t *testing.T) (*launchWorld, string, func(string) (planning.LaunchResult, error), domain.SessionID) {
			w := newLaunchWorld(t)
			a := w.readyForWorker()
			launch := func(requestID string) (planning.LaunchResult, error) {
				return w.l.Launch(ctx, "p", planning.LaunchInput{IdeaIDs: []string{a}, RequestID: requestID, Target: target})
			}
			w.unconfirmed, w.loseSpawn = true, true
			if _, err := launch("r1"); err == nil {
				t.Fatal("want the lost answer")
			}
			rec, ok, err := w.f.store.GetSessionByClientRequestID(ctx, "planning:p:r1")
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
			return w, a, launch, rec.ID
		}
		reserved := func(t *testing.T, w *launchWorld, a string, launch func(string) (planning.LaunchResult, error)) {
			t.Helper()
			w.l.Sweep(ctx)
			if v := w.view(a); v.Status != "running" {
				t.Fatalf("status = %q", v.Status)
			}
			for _, id := range []string{"r1", "r2"} {
				if _, err := launch(id); errCode(t, err) != "CLIENT_REQUEST_INCOMPLETE" {
					t.Fatalf("%s: %v", id, err)
				}
			}
		}
		t.Run(string(target)+" rolled back", func(t *testing.T) {
			w, a, launch, session := pending(t)
			reserved(t, w, a, launch)
			// As a failed start rolls its session back.
			if ok, err := w.f.store.DeleteSession(ctx, session); err != nil || !ok {
				t.Fatal(ok, err)
			}
			delete(w.requests, "planning:p:r1")
			if v := w.view(a); v.Status != "idea" || len(v.Launches) != 0 {
				t.Fatalf("idea = %+v", v.IdeaView)
			}
			w.unconfirmed = false
			out, err := launch("r1")
			// A new start: the removed session's id is free to be used again.
			if err != nil || out.SessionID == "" || len(w.workers)+len(w.spawns) != 2 {
				t.Fatalf("retry = %+v, %v", out, err)
			}
		})
		t.Run(string(target)+" confirmed", func(t *testing.T) {
			w, a, launch, session := pending(t)
			reserved(t, w, a, launch)
			if err := w.f.store.CommitClientRequestSession(ctx, session); err != nil {
				t.Fatal(err)
			}
			if out, err := launch("r1"); err != nil || out.SessionID != session {
				t.Fatalf("retry = %+v, %v", out, err)
			}
		})
		// The daemon stopped before it could confirm a start that had happened.
		for name, agent := range map[string]domain.SessionMetadata{
			"chat":     {ProviderConversationID: "thread-1"},
			"terminal": {RuntimeHandleID: "pane-1"},
		} {
			t.Run(string(target)+" started as a "+name+" before a restart", func(t *testing.T) {
				w, a, _, session := pending(t)
				rec, _, err := w.f.store.GetSession(ctx, session)
				if err != nil {
					t.Fatal(err)
				}
				rec.Metadata = agent
				if err := w.f.store.UpdateSession(ctx, rec); err != nil {
					t.Fatal(err)
				}
				w.f.now = w.f.now.Add(time.Minute)
				w.f.restart()
				w.build()
				w.unconfirmed = false
				if v := w.view(a); v.Status != "running" || v.Launches[0].SessionID != string(session) {
					t.Fatalf("idea = %+v", v.IdeaView)
				}
				for _, id := range []string{"r1", "r2"} {
					out, err := w.l.Launch(ctx, "p", planning.LaunchInput{IdeaIDs: []string{a}, RequestID: id, Target: target})
					if err != nil || out.SessionID != session || len(w.workers)+len(w.spawns) != 1 {
						t.Fatalf("%s = %+v, %v", id, out, err)
					}
				}
				launches, err := w.f.store.ListPlanningIdeaLaunches(ctx, a)
				if err != nil || len(launches) != 1 || launches[0].SessionID != session {
					t.Fatalf("recorded = %+v, %v", launches, err)
				}
			})
		}
		t.Run(string(target)+" still finishing after a restart", func(t *testing.T) {
			w, a, launch, session := pending(t)
			if _, err := w.f.store.SetSessionProvisionState(ctx, session, domain.SessionProvisionProvisioning, "", w.f.now); err != nil {
				t.Fatal(err)
			}
			w.f.now = w.f.now.Add(time.Minute)
			w.f.restart()
			w.build()
			reserved(t, w, a, launch)
		})
		t.Run(string(target)+" left by a restart", func(t *testing.T) {
			w, a, launch, session := pending(t)
			w.f.now = w.f.now.Add(time.Minute)
			w.f.restart()
			w.build()
			w.unconfirmed = false
			if v := w.view(a); v.Status != "idea" {
				t.Fatalf("status = %q", v.Status)
			}
			if _, err := launch("r1"); errCode(t, err) != "PLANNING_START_FAILED" {
				t.Fatalf("same request = %v", err)
			}
			if out, err := launch("r2"); err != nil || out.SessionID == "" || out.SessionID == session {
				t.Fatalf("new request = %+v, %v", out, err)
			}
		})
	}
}

func TestAQueuedWorkerOfAPlanImplementedMeanwhileDoesNotStart(t *testing.T) {
	ctx := context.Background()
	for name, implement := range map[string]func(w *launchWorld, id, firstPR string){
		"the earlier attempt was merged": func(w *launchWorld, _, firstPR string) {
			w.merged(firstPR)
			w.sweep()
		},
		"marked done by hand": func(w *launchWorld, id, _ string) {
			if _, err := w.f.svc.SetDone(ctx, id, true); err != nil {
				w.f.t.Fatal(err)
			}
		},
		"its issue was closed": func(w *launchWorld, id, _ string) {
			now := w.f.now
			if err := w.f.store.SetPlanningIdeaIssueClosed(ctx, id, &now); err != nil {
				w.f.t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newLaunchWorld(t)
			a := w.readyForWorker()
			first := w.started(a)
			firstPR := w.pr(first, 1, false, false)
			w.end(first)
			busy := w.fill()
			if out, err := w.launchWorker("r2", a); err != nil || !out.Queued {
				t.Fatalf("retry = %+v, %v; want queued", out, err)
			}

			implement(w, a, firstPR)
			if got := w.view(a).Status; got != "done" {
				t.Fatalf("status = %s, want done", got)
			}
			w.end(busy)
			w.dispatch()

			if len(w.workers) != 1 {
				t.Fatalf("workers started = %d, want only the first", len(w.workers))
			}
			view, err := w.queue.List(ctx, "p")
			if err != nil || len(view.Entries) != 0 {
				t.Fatalf("queue = %+v, %v; want empty", view.Entries, err)
			}
		})
	}
}

func TestASessionWithAnAgentIsNotClosedWhateverItsStateSays(t *testing.T) {
	ctx := context.Background()
	failedWorker := func(t *testing.T) (*launchWorld, string, domain.SessionID) {
		w := newLaunchWorld(t)
		a := w.readyForWorker()
		session := w.started(a)
		if _, err := w.f.store.SetSessionProvisionState(ctx, session, domain.SessionProvisionFailed, "start failed", w.f.now); err != nil {
			t.Fatal(err)
		}
		return w, a, session
	}
	open := func(w *launchWorld, id domain.SessionID) bool {
		rec, _, err := w.f.store.GetSession(ctx, id)
		if err != nil {
			w.f.t.Fatal(err)
		}
		return !rec.IsTerminated
	}
	t.Run("an agent runs", func(t *testing.T) {
		w, a, session := failedWorker(t)
		w.f.agents.running = map[domain.SessionID]bool{session: true}
		if got := w.view(a).Status; got != "running" {
			t.Fatalf("status = %s, want running", got)
		}
		out, err := w.launchWorker("r2", a)
		if err != nil || out.SessionID != session || len(w.workers) != 1 || !open(w, session) {
			t.Fatalf("launch = %+v, %v; workers = %d", out, err, len(w.workers))
		}
	})
	t.Run("it cannot be told", func(t *testing.T) {
		w, a, session := failedWorker(t)
		w.f.agents.probeErr = errors.New("tmux did not answer")
		if got := w.view(a).Status; got != "running" {
			t.Fatalf("status = %s, want running", got)
		}
		_, err := w.launchWorker("r2", a)
		var apiErr *apierr.Error
		if !errors.As(err, &apiErr) || apiErr.Code != "PLANNING_SESSION_STATE_UNKNOWN" {
			t.Fatalf("launch = %v, want the state to be unknown", err)
		}
		if len(w.workers) != 1 || !open(w, session) {
			t.Fatalf("workers = %d, open = %v; want nothing closed or started", len(w.workers), open(w, session))
		}
	})
}

// The agent can come up at any point of a launch, between two looks included.
// From the moment one look sees it, no second worker starts.
func TestAnAgentComingUpDuringALaunchIsNotDoubled(t *testing.T) {
	ctx := context.Background()
	seen := 0
	for upFrom := 1; upFrom <= 6; upFrom++ {
		w := newLaunchWorld(t)
		a := w.readyForWorker()
		session := w.started(a)
		if _, err := w.f.store.SetSessionProvisionState(ctx, session, domain.SessionProvisionFailed, "start failed", w.f.now); err != nil {
			t.Fatal(err)
		}
		w.f.agents.probes, w.f.agents.upFrom = 0, upFrom

		out, err := w.launchWorker("r2", a)
		if err != nil {
			t.Fatalf("up from probe %d: %v", upFrom, err)
		}
		if w.f.agents.probes < upFrom {
			continue // nothing saw it: the session was dead for this launch
		}
		seen++
		if launches, err := w.f.store.ListPlanningIdeaLaunches(ctx, a); err != nil || len(launches) != 1 {
			t.Fatalf("up from probe %d: recorded launches = %d, %v; want only the first", upFrom, len(launches), err)
		}
		rec, _, err := w.f.store.GetSession(ctx, session)
		if err != nil || rec.IsTerminated || out.SessionID != session || len(w.workers) != 1 {
			t.Fatalf("up from probe %d: launch = %+v, workers = %d, closed = %v, %v", upFrom, out, len(w.workers), rec.IsTerminated, err)
		}
	}
	if seen < 3 {
		t.Fatalf("only %d probes saw the agent; the second look is not covered", seen)
	}
}
