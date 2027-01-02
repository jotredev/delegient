package planning_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/lifecycle"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/workerqueue"
)

// attempt is one plan with its first launch, on a project with a single place.
type attempt struct {
	*launchWorld
	idea   string
	target domain.PlanningLaunchTarget
	// first is empty while its worker waits in the queue.
	first domain.SessionID
	// leftover is a session nobody will finish starting: it has no agent.
	leftover domain.SessionID
}

func newAttempt(t *testing.T, target domain.PlanningLaunchTarget) *attempt {
	t.Helper()
	w := newLaunchWorld(t)
	w.limit = 1
	return &attempt{launchWorld: w, idea: w.readyForWorker(), target: target}
}

func (a *attempt) launch(requestID string) (planning.LaunchResult, error) {
	return a.l.Launch(context.Background(), "p", planning.LaunchInput{IdeaIDs: []string{a.idea}, RequestID: requestID, Target: a.target})
}

func (a *attempt) start() {
	a.f.t.Helper()
	out, err := a.launch("r1")
	if err != nil {
		a.f.t.Fatal(err)
	}
	a.first = out.SessionID
}

// startUnconfirmed leaves a first session whose request was never recorded.
func (a *attempt) startUnconfirmed() {
	a.f.t.Helper()
	a.unconfirmed, a.loseSpawn = true, true
	if _, err := a.launch("r1"); err == nil {
		a.f.t.Fatal("want the lost answer")
	}
	a.unconfirmed = false
	rec, ok, err := a.f.store.GetSessionByClientRequestID(context.Background(), "planning:p:r1")
	if err != nil || !ok {
		a.f.t.Fatal(ok, err)
	}
	a.first = rec.ID
}

func (a *attempt) restartDaemon() {
	a.f.now = a.f.now.Add(time.Minute)
	a.f.restart()
	a.build()
}

func (a *attempt) provision(id domain.SessionID, state domain.SessionProvisionState) {
	a.f.t.Helper()
	if _, err := a.f.store.SetSessionProvisionState(context.Background(), id, state, "", a.f.now); err != nil {
		a.f.t.Fatal(err)
	}
}

// resume brings a session back as resuming or restoring it does, with the same
// two writes: the lifecycle marks it spawned and a failed start becomes ready.
func (a *attempt) resume(id domain.SessionID) error {
	a.f.t.Helper()
	ctx := context.Background()
	release, err := a.f.svc.HoldLaunch(ctx, id)
	if err != nil {
		return err
	}
	defer release()
	rec, _, err := a.f.store.GetSession(ctx, id)
	if err != nil {
		a.f.t.Fatal(err)
	}
	if err := lifecycle.New(a.f.store, nil).MarkSpawned(ctx, id, rec.Metadata); err != nil {
		a.f.t.Fatal(err)
	}
	if rec.ProvisionState == domain.SessionProvisionFailed {
		a.provision(id, domain.SessionProvisionReady)
	}
	return nil
}

// agents counts the plan's sessions that have an agent at work.
func (a *attempt) agents() int {
	a.f.t.Helper()
	sessions, err := a.f.store.ListSessions(context.Background(), "p")
	if err != nil {
		a.f.t.Fatal(err)
	}
	n := 0
	for _, rec := range sessions {
		if domain.IsPlanningRequestID(rec.ClientRequestID) && rec.ID != a.leftover &&
			!rec.IsTerminated && rec.ProvisionState != domain.SessionProvisionFailed {
			n++
		}
	}
	return n
}

// Every way the latest launch can stand: what is shown, what launching again
// does, and what the first session may do afterwards.
func TestEveryStateOfTheLatestLaunch(t *testing.T) {
	const (
		same    = "the same"
		another = "another"
		none    = ""
		refused = "PLANNING_LAUNCH_REPLACED"
	)
	orchestrator, worker := domain.PlanningTargetOrchestrator, domain.PlanningTargetWorker
	both := []domain.PlanningLaunchTarget{orchestrator, worker}
	for name, cell := range map[string]struct {
		targets []domain.PlanningLaunchTarget
		arrange func(*attempt)
		status  string
		// again is what a new request gets, or else code refuses it.
		again, code string
		// resume is what bringing the first session back answers; "-" skips it.
		resume string
	}{
		"queued": {
			targets: []domain.PlanningLaunchTarget{worker},
			arrange: func(a *attempt) { a.fill(); a.start() },
			status:  "queued", again: same, resume: "-",
		},
		"provisioning": {
			targets: both,
			arrange: func(a *attempt) { a.start(); a.provision(a.first, domain.SessionProvisionProvisioning) },
			status:  "running", again: same, resume: "-",
		},
		"unconfirmed": {
			targets: both,
			arrange: func(a *attempt) { a.startUnconfirmed() },
			status:  "running", code: "CLIENT_REQUEST_INCOMPLETE", resume: "-",
		},
		"unconfirmed, restarted, its agent had started": {
			targets: both,
			arrange: func(a *attempt) {
				a.startUnconfirmed()
				rec, _, err := a.f.store.GetSession(context.Background(), a.first)
				if err != nil {
					a.f.t.Fatal(err)
				}
				rec.Metadata.ProviderConversationID = "thread-1"
				if err := a.f.store.UpdateSession(context.Background(), rec); err != nil {
					a.f.t.Fatal(err)
				}
				a.restartDaemon()
			},
			status: "running", again: same, resume: "-",
		},
		// The leftover is closed, so it does not keep the only worker place.
		"unconfirmed, restarted, nothing had started": {
			targets: both,
			arrange: func(a *attempt) { a.startUnconfirmed(); a.leftover = a.first; a.restartDaemon() },
			status:  "idea", again: another, resume: refused,
		},
		"failed to start": {
			targets: both,
			arrange: func(a *attempt) { a.start(); a.provision(a.first, domain.SessionProvisionFailed) },
			status:  "idea", again: another, resume: refused,
		},
		"running": {
			targets: both,
			arrange: func(a *attempt) { a.start() },
			status:  "running", again: same, resume: "-",
		},
		"ended": {
			targets: both,
			arrange: func(a *attempt) { a.start(); a.end(a.first) },
			status:  "idea", again: another, resume: refused,
		},
		"deleted": {
			targets: both,
			arrange: func(a *attempt) { a.start(); a.remove(a.first) },
			status:  "idea", again: another, resume: "-",
		},
		"integrated": {
			targets: both,
			arrange: func(a *attempt) {
				a.start()
				a.pr(a.first, 1, true, false)
				if a.target == domain.PlanningTargetOrchestrator {
					a.end(a.first)
				}
				a.sweep()
			},
			status: "done", code: "PLANNING_IDEA_IMPLEMENTED", resume: "-",
		},
	} {
		for _, target := range cell.targets {
			t.Run(name+" "+string(target), func(t *testing.T) {
				a := newAttempt(t, target)
				cell.arrange(a)
				check := func(step string) {
					t.Helper()
					if n := a.agents(); n > 1 {
						t.Fatalf("%s: %d agents on one plan", step, n)
					}
				}
				if got := a.view(a.idea).Status; got != cell.status {
					t.Fatalf("status = %s, want %s", got, cell.status)
				}
				check("before")
				out, err := a.launch("r2")
				if cell.code != none {
					if errCode(t, err) != cell.code {
						t.Fatalf("launch again = %+v, %v", out, err)
					}
					return
				}
				// A removed session's id is free to be used again.
				spawned := len(a.workers) + len(a.spawns)
				ok := err == nil
				switch cell.again {
				case same:
					ok = ok && out.SessionID == a.first && spawned <= 1
				case another:
					ok = ok && out.SessionID != "" && spawned == 2
				}
				if !ok {
					t.Fatalf("launch again = %+v, %v, spawned %d, want %s", out, err, spawned, cell.again)
				}
				check("launched again")
				if cell.resume == "-" {
					return
				}
				if err := a.resume(a.first); errCode(t, err) != cell.resume {
					t.Fatalf("resume = %v", err)
				}
				check("resumed")
			})
		}
	}
}

// A fails, B takes over, and someone brings A back.
func TestAReplacedSessionComesBackOnlyOnceTheNewOneStops(t *testing.T) {
	a := newAttempt(t, domain.PlanningTargetWorker)
	a.start()
	a.provision(a.first, domain.SessionProvisionFailed)
	a.f.now = a.f.now.Add(time.Minute)
	second, err := a.launch("r2")
	if err != nil || second.Queued {
		t.Fatalf("relaunch = %+v, %v", second, err)
	}
	if err := a.resume(a.first); errCode(t, err) != "PLANNING_LAUNCH_REPLACED" {
		t.Fatalf("resume while the new one works = %v", err)
	}
	a.end(second.SessionID)
	if err := a.resume(a.first); err != nil {
		t.Fatal(err)
	}
	if v := a.view(a.idea); v.Status != "running" || v.Launches[len(v.Launches)-1].SessionID != string(a.first) {
		t.Fatalf("idea = %+v", v.IdeaView)
	}
	if err := a.resume(second.SessionID); errCode(t, err) != "PLANNING_LAUNCH_REPLACED" {
		t.Fatalf("resume the new one beside it = %v", err)
	}
	// Its work counts even after its session is gone.
	a.pr(a.first, 1, true, false)
	a.sweep()
	a.remove(a.first)
	if got := a.view(a.idea).Status; got != "done" {
		t.Fatalf("status = %s", got)
	}
	if _, err := a.launch("r3"); errCode(t, err) != "PLANNING_IDEA_IMPLEMENTED" {
		t.Fatalf("launch = %v", err)
	}
}

func TestAReplacedSessionStaysClosedWhileTheNewOneWaits(t *testing.T) {
	a := newAttempt(t, domain.PlanningTargetWorker)
	a.start()
	a.end(a.first)
	a.fill()
	if out, err := a.launch("r2"); err != nil || !out.Queued {
		t.Fatalf("launch = %+v, %v", out, err)
	}
	if err := a.resume(a.first); errCode(t, err) != "PLANNING_LAUNCH_REPLACED" {
		t.Fatalf("resume = %v", err)
	}
}

func TestResumingAndLaunchingAtOnceLeaveOneAgent(t *testing.T) {
	t.Run("the resume goes first", func(t *testing.T) {
		a := newAttempt(t, domain.PlanningTargetWorker)
		a.start()
		a.provision(a.first, domain.SessionProvisionFailed)
		release, err := a.f.svc.HoldLaunch(context.Background(), a.first)
		if err != nil {
			t.Fatal(err)
		}
		launched := make(chan planning.LaunchResult, 1)
		go func() {
			out, err := a.launch("r2")
			if err != nil {
				t.Error(err)
			}
			launched <- out
		}()
		select {
		case out := <-launched:
			t.Fatalf("launched during the resume: %+v", out)
		case <-time.After(50 * time.Millisecond):
		}
		a.provision(a.first, domain.SessionProvisionProvisioning)
		release()
		if out := <-launched; out.SessionID != a.first || a.agents() != 1 {
			t.Fatalf("launch = %+v, agents = %d", out, a.agents())
		}
	})
	t.Run("the launch goes first", func(t *testing.T) {
		a := newAttempt(t, domain.PlanningTargetWorker)
		a.start()
		a.provision(a.first, domain.SessionProvisionFailed)
		if out, err := a.launch("r2"); err != nil || out.Queued {
			t.Fatalf("launch = %+v, %v", out, err)
		}
		if err := a.resume(a.first); errCode(t, err) != "PLANNING_LAUNCH_REPLACED" || a.agents() != 1 {
			t.Fatalf("resume = %v, agents = %d", err, a.agents())
		}
	})
}

func TestNothingIsLaunchedWhileAFailedStartCannotBeClosed(t *testing.T) {
	a := newAttempt(t, domain.PlanningTargetWorker)
	a.start()
	a.provision(a.first, domain.SessionProvisionFailed)
	a.killErr = errors.New("operation in progress")
	if _, err := a.launch("r2"); errCode(t, err) != "PLANNING_FAILED_SESSION_OPEN" {
		t.Fatalf("launch = %v", err)
	}
	queue, err := a.queue.List(context.Background(), "p")
	if err != nil || len(queue.Entries) != 0 || len(a.workers) != 1 || len(a.view(a.idea).Launches) != 1 {
		t.Fatalf("queue = %+v, workers = %d, %v", queue.Entries, len(a.workers), err)
	}
}

func TestAnUnknownTargetLaunchesNothing(t *testing.T) {
	a := newAttempt(t, "reviewer")
	if _, err := a.launch("r1"); errCode(t, err) != "PLANNING_TARGET_INVALID" {
		t.Fatalf("launch = %v", err)
	}
	if len(a.view(a.idea).Launches) != 0 || len(a.workers)+len(a.spawns) != 0 {
		t.Fatal("something was launched")
	}
}

func TestAnotherTaskWaitingForTheIssueIsNotAdopted(t *testing.T) {
	ctx := context.Background()
	a := newAttempt(t, domain.PlanningTargetWorker)
	a.fill()
	issue := a.view(a.idea).Issue
	if _, err := a.queue.Admit(ctx, workerqueue.AdmitInput{
		ProjectID: "p", IssueNumber: issue.Number, Kind: domain.KindWorker, WantsQueue: true,
		Request: domain.QueuedSpawnRequest{IssueID: domain.IssueID(issue.URL), ClientRequestID: "draft-1"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.launch("r1"); errCode(t, err) != "PLANNING_ISSUE_QUEUED" {
		t.Fatalf("launch = %v", err)
	}
	queue, err := a.queue.List(ctx, "p")
	if err != nil || len(queue.Entries) != 1 || queue.Entries[0].Request.ClientRequestID != "draft-1" {
		t.Fatalf("queue = %+v, %v", queue.Entries, err)
	}
	if v := a.view(a.idea); v.Status == "queued" || len(v.Launches) != 0 {
		t.Fatalf("idea = %+v", v.IdeaView)
	}
}

// Plans launched together before one plan at a time kept one orchestrator.
func TestAnOrchestratorOfSeveralPlansIsResumedAsBefore(t *testing.T) {
	ctx := context.Background()
	for name, order := range map[string][2]int{"the relaunched plan first": {0, 1}, "the other plan first": {1, 0}} {
		t.Run(name, func(t *testing.T) {
			a := newAttempt(t, domain.PlanningTargetOrchestrator)
			ideas := []string{a.idea, a.newIdea("Beta", "b")}
			// The request id is only written when the session is created.
			created, err := a.f.store.CreateSession(ctx, domain.SessionRecord{
				ProjectID: "p", Kind: domain.KindOrchestrator, Mode: domain.SessionModeChat,
				ClientRequestID: "planning:p:both", ClientRequestHash: "both", IsTerminated: true,
				Activity: domain.Activity{State: domain.ActivityExited, LastActivityAt: a.f.now}, CreatedAt: a.f.now, UpdatedAt: a.f.now,
			})
			if err != nil {
				t.Fatal(err)
			}
			shared := created.ID
			if err := a.f.store.CommitClientRequestSession(ctx, shared); err != nil {
				t.Fatal(err)
			}
			rec, _, err := a.f.store.GetSession(ctx, shared)
			if err != nil || rec.ClientRequestID != "planning:p:both" || !rec.IsTerminated {
				t.Fatalf("shared = %+v, %v", rec, err)
			}
			for _, i := range order {
				if err := a.f.store.AddPlanningLaunch(ctx, domain.PlanningLaunch{
					ID: name + ideas[i], IdeaID: ideas[i], Target: a.target, SessionID: shared, RequestID: "both", CreatedAt: a.f.now,
				}); err != nil {
					t.Fatal(err)
				}
			}
			a.f.now = a.f.now.Add(time.Minute)
			if _, err := a.launch("r2"); err != nil {
				t.Fatal(err)
			}
			if err := a.resume(shared); err != nil {
				t.Fatalf("resume = %v", err)
			}
		})
	}
}
