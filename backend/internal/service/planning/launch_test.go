package planning_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/workerqueue"
	workflowsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/workflow"
)

// launchWorld is the outside of the launcher: orchestrators and workers, the
// tracker, the SCM provider and workflow plans. The worker queue is the real one.
type launchWorld struct {
	// whileSpawning runs while the queue is still starting a worker, and
	// unconfirmed leaves a started session's request open.
	whileSpawning func()
	killErr       error
	unconfirmed   bool
	f             *fixture
	l             *planning.Launcher
	spawns        []sessionsvc.SpawnOrchestratorInput
	requests      map[string]domain.SessionID
	// loseSpawn drops the answer after the session was created; spawnErr fails
	// before it is.
	loseSpawn bool
	spawnErr  error
	workers   []ports.SpawnConfig
	queue     *workerqueue.Service
	// limit is the project's worker limit.
	limit int
	mu    sync.Mutex

	created []domain.Issue
	// createErr is returned by CreateIssue; with loseCreate the issue still exists.
	createErr  map[string]error
	loseCreate bool
	listErr    error
	states     map[string]domain.NormalizedIssueState
	gets       int

	remote map[string]ports.SCMPRObservation
	plans  map[domain.SessionID]workflowsvc.PlanView
	byID   map[string]workflowsvc.PlanView
	// repo is the tracker the project is configured with.
	repo domain.TrackerRepo
}

func newLaunchWorld(t *testing.T) *launchWorld {
	t.Helper()
	w := &launchWorld{
		f: newFixture(t), requests: map[string]domain.SessionID{}, createErr: map[string]error{},
		states: map[string]domain.NormalizedIssueState{},
		repo:   domain.TrackerRepo{Provider: domain.TrackerProviderGitHub, Native: "o/r"}, remote: map[string]ports.SCMPRObservation{},
		plans: map[domain.SessionID]workflowsvc.PlanView{}, byID: map[string]workflowsvc.PlanView{}, limit: 5,
	}
	w.build()
	return w
}

func (w *launchWorld) build() {
	w.f.svc.SetPlans(w)
	w.queue = workerqueue.New(workerqueue.Deps{
		Store: w.f.store, Sessions: queueSessions{w}, Projects: w, ClientRequests: w.f.store,
		Clock: func() time.Time { return w.f.now },
	})
	w.l = planning.NewLauncher(w.f.svc, planning.LaunchDeps{
		Store: w.f.store, Sessions: w, Queue: w.queue, Tracker: w, PullRequests: w,
		Run: func(fn func()) { fn() },
	})
	w.queue.SetPlanCheck(w.f.svc.QueuedPlanImplemented)
}

func (w *launchWorld) KillIfIdle(_ context.Context, id domain.SessionID) (bool, error) {
	if w.killErr != nil {
		return false, w.killErr
	}
	w.end(id)
	return false, nil
}

func (w *launchWorld) SpawnOrchestrator(ctx context.Context, in sessionsvc.SpawnOrchestratorInput) (domain.Session, error) {
	id, ok := w.requests[in.ClientRequestID]
	if !ok {
		w.spawns = append(w.spawns, in)
		rec, err := w.f.store.CreateSession(ctx, domain.SessionRecord{
			ProjectID: "p", Kind: domain.KindOrchestrator, Mode: domain.SessionModeChat,
			ClientRequestID: in.ClientRequestID, ClientRequestHash: in.ClientRequestHash,
			Activity: domain.Activity{State: domain.ActivityIdle, LastActivityAt: w.f.now}, CreatedAt: w.f.now, UpdatedAt: w.f.now,
		})
		if err != nil {
			return domain.Session{}, err
		}
		id = rec.ID
		if !w.unconfirmed {
			if err := w.f.store.CommitClientRequestSession(ctx, id); err != nil {
				return domain.Session{}, err
			}
		}
		w.requests[in.ClientRequestID] = id
	}
	if w.loseSpawn {
		w.loseSpawn = false
		return domain.Session{}, errors.New("connection lost")
	}
	return domain.Session{SessionRecord: domain.SessionRecord{ID: id}}, nil
}

func (w *launchWorld) ProjectTrackerRepo(context.Context, domain.ProjectID) (domain.TrackerRepo, error) {
	return w.repo, nil
}

func (w *launchWorld) CreateIssue(_ context.Context, _ domain.TrackerRepo, title, body string) (domain.Issue, error) {
	err := w.createErr[title]
	if err != nil && !w.loseCreate {
		return domain.Issue{}, err
	}
	n := len(w.created) + 1
	issue := domain.Issue{
		ID:    domain.TrackerID{Provider: domain.TrackerProviderGitHub, Native: fmt.Sprintf("o/r#%d", n)},
		Title: title, Body: body, URL: fmt.Sprintf("https://github.com/o/r/issues/%d", n), CreatedAt: w.f.now,
	}
	w.created = append(w.created, issue)
	return issue, err
}

func (w *launchWorld) List(_ context.Context, _ domain.TrackerRepo, filter domain.ListFilter) ([]domain.Issue, error) {
	out := slices.Clone(w.created)
	slices.Reverse(out)
	if filter.Limit > 0 && len(out) > filter.Limit {
		out = out[:filter.Limit]
	}
	return out, w.listErr
}

func (w *launchWorld) Get(_ context.Context, id domain.TrackerID) (domain.Issue, error) {
	w.gets++
	return domain.Issue{ID: id, State: w.states[id.Native]}, nil
}

func (w *launchWorld) ParseRepository(remote string) (ports.SCMRepo, bool) {
	return ports.SCMRepo{Provider: "github", Host: "github.com", Owner: "o", Name: "r", Repo: "o/r"}, remote != ""
}

func (w *launchWorld) FetchPullRequests(_ context.Context, refs []ports.SCMPRRef) ([]ports.SCMObservation, error) {
	out := make([]ports.SCMObservation, len(refs))
	for i, ref := range refs {
		if pr, ok := w.remote[ref.URL]; ok {
			out[i] = ports.SCMObservation{Fetched: true, PR: pr}
		}
	}
	return out, nil
}

func (w *launchWorld) PlanForSession(_ context.Context, id domain.SessionID) (workflowsvc.PlanView, error) {
	if plan, ok := w.plans[id]; ok {
		return plan, nil
	}
	return workflowsvc.PlanView{}, apierr.NotFound("WORKFLOW_PLAN_NOT_FOUND", "none")
}

func (w *launchWorld) PlanByID(_ context.Context, id domain.WorkflowPlanID) (workflowsvc.PlanView, error) {
	if plan, ok := w.byID[string(id)]; ok {
		return plan, nil
	}
	return workflowsvc.PlanView{}, apierr.NotFound("WORKFLOW_PLAN_NOT_FOUND", "none")
}

func (w *launchWorld) ProjectConfig(context.Context, domain.ProjectID) (domain.ProjectConfig, bool, error) {
	return domain.ProjectConfig{MaxParallelWorkers: &w.limit}, true, nil
}

func (w *launchWorld) Spawn(ctx context.Context, cfg ports.SpawnConfig) (domain.Session, int, int, error) {
	if w.whileSpawning != nil {
		w.whileSpawning()
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	rec, found, err := w.f.store.GetSessionByClientRequestID(ctx, cfg.ClientRequestID)
	if err != nil {
		return domain.Session{}, 0, 0, err
	}
	if !found {
		if err := w.spawnErr; err != nil {
			return domain.Session{}, 0, 0, err
		}
		w.workers = append(w.workers, cfg)
		rec, err = w.f.store.CreateSession(ctx, domain.SessionRecord{
			ProjectID: "p", Kind: domain.KindWorker, Mode: domain.SessionModeChat,
			ClientRequestID: cfg.ClientRequestID, ClientRequestHash: cfg.ClientRequestHash,
			Activity: domain.Activity{State: domain.ActivityIdle, LastActivityAt: w.f.now}, CreatedAt: w.f.now, UpdatedAt: w.f.now,
		})
		if err != nil {
			return domain.Session{}, 0, 0, err
		}
	}
	if !found && !w.unconfirmed {
		if err := w.f.store.CommitClientRequestSession(ctx, rec.ID); err != nil {
			return domain.Session{}, 0, 0, err
		}
	}
	if w.loseSpawn {
		w.loseSpawn = false
		return domain.Session{}, 0, 0, errors.New("connection lost")
	}
	return domain.Session{SessionRecord: rec}, 0, 0, nil
}

// queueSessions is the session service as the worker queue uses it.
type queueSessions struct{ *launchWorld }

func (queueSessions) Send(context.Context, domain.SessionID, string, *ports.SpawnAttachment) error {
	return errors.New("a plan's worker tells nobody")
}

// List is the session read model the queue counts places with.
func (w queueSessions) List(ctx context.Context, filter sessionsvc.ListFilter) ([]domain.Session, error) {
	recs, err := w.f.store.ListSessions(ctx, "p")
	if err != nil {
		return nil, err
	}
	var out []domain.Session
	for _, rec := range recs {
		if (filter.Kind != "" && rec.Kind != filter.Kind) || (filter.OrchestratorOnly && rec.Kind != domain.KindOrchestrator) {
			continue
		}
		out = append(out, domain.Session{SessionRecord: rec})
	}
	return out, nil
}

// session stores one session of project p.
func (f *fixture) session(kind domain.SessionKind, parent domain.SessionID) domain.SessionID {
	f.t.Helper()
	rec, err := f.store.CreateSession(context.Background(), domain.SessionRecord{
		ProjectID: "p", Kind: kind, Mode: domain.SessionModeChat, OrchestratorSessionID: parent,
		Activity:  domain.Activity{State: domain.ActivityIdle, LastActivityAt: f.now},
		CreatedAt: f.now, UpdatedAt: f.now,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return rec.ID
}

func (w *launchWorld) newIdea(title, body string) string {
	w.f.t.Helper()
	idea, err := w.f.svc.CreateIdea(context.Background(), "p", planning.IdeaInput{Title: title, Body: body, Locale: "es"}, planning.Actor{})
	if err != nil {
		w.f.t.Fatal(err)
	}
	return idea.ID
}

func (w *launchWorld) tie(ideaID string, number int) {
	w.f.t.Helper()
	err := w.f.store.SetPlanningIdeaIssue(context.Background(), ideaID, domain.PlanningIssue{
		Provider: "github", Repo: "o/r", Number: number, URL: fmt.Sprintf("https://github.com/o/r/issues/%d", number),
	}, w.f.now)
	if err != nil {
		w.f.t.Fatal(err)
	}
}

func (w *launchWorld) launch(requestID string, ids ...string) (domain.SessionID, error) {
	out, err := w.l.Launch(context.Background(), "p", planning.LaunchInput{IdeaIDs: ids, RequestID: requestID})
	return out.SessionID, err
}

// launchTogether records one orchestrator holding several ideas, as launching
// them together did before ideas were launched one at a time.
func (w *launchWorld) launchTogether(ids ...string) domain.SessionID {
	w.f.t.Helper()
	orchestrator := w.f.session(domain.KindOrchestrator, "")
	for i, id := range ids {
		if err := w.f.store.AddPlanningLaunch(context.Background(), domain.PlanningLaunch{
			ID: fmt.Sprintf("legacy-%d", i), IdeaID: id, Target: domain.PlanningTargetOrchestrator,
			SessionID: orchestrator, RequestID: "legacy", CreatedAt: w.f.now,
		}); err != nil {
			w.f.t.Fatal(err)
		}
	}
	return orchestrator
}

func (w *launchWorld) view(id string) planning.IdeaDetailView {
	w.f.t.Helper()
	v, err := w.f.svc.Idea(context.Background(), id)
	if err != nil {
		w.f.t.Fatal(err)
	}
	return v
}

func errCode(t *testing.T, err error) string {
	t.Helper()
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v", err)
	}
	return apiErr.Code
}

func TestLaunchSendsTheDocumentAndNamesAfterTheIdea(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.newIdea("Alpha", "## Qué es\n\nalpha body\n")
	w.tie(a, 7)
	if _, err := w.f.svc.AddQuestion(context.Background(), a, "Which color?", nil, planning.Actor{}); err != nil {
		t.Fatal(err)
	}

	session, err := w.launch("r1", a)
	if err != nil {
		t.Fatal(err)
	}
	got := w.spawns[0]
	if !got.New || got.Name != "Alpha" {
		t.Fatalf("spawn = %+v", got)
	}
	for _, want := range []string{"Alpha", "alpha body", "Which color?", "https://github.com/o/r/issues/7", "no crees otro"} {
		if !strings.Contains(got.Prompt, want) {
			t.Fatalf("prompt lacks %q:\n%s", want, got.Prompt)
		}
	}
	v := w.view(a)
	if v.Status != "running" || len(v.Launches) != 1 || v.Launches[0].SessionID != string(session) || v.Launches[0].Target != "orchestrator" {
		t.Fatalf("idea = %+v", v.IdeaView)
	}
}

func TestSeveralIdeasAreNotLaunchedTogether(t *testing.T) {
	w := newLaunchWorld(t)
	a, b := w.newIdea("Alpha", "a"), w.newIdea("Beta", "b")
	_, err := w.launch("r1", a, b)
	if errCode(t, err) != "PLANNING_ONE_IDEA" || len(w.spawns) != 0 || len(w.view(a).Launches) != 0 {
		t.Fatalf("err = %v, spawns = %d", err, len(w.spawns))
	}
}

func TestIdeasLaunchedTogetherKeepTheirOrchestrator(t *testing.T) {
	w := newLaunchWorld(t)
	a, b := w.newIdea("Alpha", "a"), w.newIdea("Beta", "b")
	orchestrator := w.launchTogether(a, b)
	for _, id := range []string{a, b} {
		v := w.view(id)
		if v.Status != "running" || v.Launches[0].SessionID != string(orchestrator) {
			t.Fatalf("idea = %+v", v.IdeaView)
		}
		if again, err := w.launch("r-"+id, id); err != nil || again != orchestrator {
			t.Fatalf("launch = %s, %v; want %s", again, err, orchestrator)
		}
	}
	w.pr(orchestrator, 1, true, false)
	w.sweep()
	for _, id := range []string{a, b} {
		if got := w.view(id).Status; got != "done" || len(w.spawns) != 0 {
			t.Fatalf("status = %s, spawns = %d", got, len(w.spawns))
		}
	}
}

func TestLaunchTwiceOrAfterALostAnswerKeepsOneOrchestrator(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.newIdea("Alpha", "a")

	w.loseSpawn = true
	if _, err := w.launch("r1", a); err == nil {
		t.Fatal("want the lost answer to fail")
	}
	first, err := w.launch("r1", a)
	if err != nil {
		t.Fatal(err)
	}
	again, err := w.launch("r1", a)
	if err != nil || again != first {
		t.Fatalf("same request: %s %v", again, err)
	}
	// A second click carries its own id; the idea is already running.
	other, err := w.launch("r2", a)
	if err != nil || other != first {
		t.Fatalf("second click: %s %v", other, err)
	}
	if len(w.spawns) != 1 || len(w.view(a).Launches) != 1 {
		t.Fatalf("spawns = %d, launches = %d", len(w.spawns), len(w.view(a).Launches))
	}
}

func TestAnIdeaWhoseOrchestratorEndedLaunchesAgain(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.newIdea("Alpha", "a")
	session, err := w.launch("r1", a)
	if err != nil {
		t.Fatal(err)
	}
	w.end(session)
	w.f.now = w.f.now.Add(time.Minute)
	next, err := w.launch("r3", a)
	if err != nil || next == session || len(w.view(a).Launches) != 2 {
		t.Fatalf("relaunch: %s %v", next, err)
	}
}

func TestLaunchRejectsAMessageThatDoesNotFit(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.newIdea("Alpha", strings.Repeat("x", 101<<10))
	if _, err := w.launch("r1", a); errCode(t, err) != "PLANNING_PROMPT_TOO_LONG" || len(w.spawns) != 0 {
		t.Fatalf("err = %v", err)
	}
}

func TestIdeaOfADeletedOrchestratorLaunchesAgain(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.newIdea("Alpha", "a")
	first, err := w.launch("r1", a)
	if err != nil {
		t.Fatal(err)
	}
	w.pr(first, 1, false, false)
	w.sweep()
	w.remove(first)

	second, err := w.launch("r2", a)
	if err != nil {
		t.Fatal(err)
	}
	if second == first {
		t.Fatalf("launch reused the deleted orchestrator %s", first)
	}
	if got := w.view(a).Status; got != "running" {
		t.Fatalf("status = %s, want running", got)
	}
}

// Finished ideas are no longer launched again. One that was, before, keeps
// following its newer launch.
func TestAFinishedIdeaIsNotLaunchedAgain(t *testing.T) {
	ctx := context.Background()
	for name, finish := range map[string]func(*launchWorld, string){
		"marked done by the person": func(w *launchWorld, id string) {
			if _, err := w.f.svc.SetDone(ctx, id, true); err != nil {
				w.f.t.Fatal(err)
			}
		},
		"its issue was closed": func(w *launchWorld, id string) {
			issue := domain.PlanningIssue{Provider: "github", Repo: "o/r", Number: 3, URL: "https://github.com/o/r/issues/3"}
			if err := w.f.store.SetPlanningIdeaIssue(ctx, id, issue, w.f.now); err != nil {
				w.f.t.Fatal(err)
			}
			now := w.f.now
			if err := w.f.store.SetPlanningIdeaIssueClosed(ctx, id, &now); err != nil {
				w.f.t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newLaunchWorld(t)
			a := w.newIdea("Alpha", "a")
			finish(w, a)
			if got := w.view(a).Status; got != "done" {
				t.Fatalf("before launching: status = %s, want done", got)
			}
			if _, err := w.launch("r0", a); errCode(t, err) != "PLANNING_IDEA_IMPLEMENTED" || len(w.spawns) != 0 {
				t.Fatalf("launch = %v, %d spawns", err, len(w.spawns))
			}
			w.f.now = w.f.now.Add(time.Minute)

			w.launchTogether(a)
			if got := w.view(a); got.Status != "running" || got.DoneAt != nil {
				t.Fatalf("launched before: status = %s, doneAt = %v; want running", got.Status, got.DoneAt)
			}
			// The person can still mark the new launch done.
			w.f.now = w.f.now.Add(time.Minute)
			if _, err := w.f.svc.SetDone(ctx, a, true); err != nil {
				t.Fatal(err)
			}
			if got := w.view(a).Status; got != "done" {
				t.Fatalf("marked again: status = %s, want done", got)
			}
		})
	}
}

func TestARepeatedRequestWithOtherIdeasIsRefused(t *testing.T) {
	for name, between := range map[string]func(*launchWorld, domain.SessionID){
		"the orchestrator is running":  func(*launchWorld, domain.SessionID) {},
		"the orchestrator was deleted": func(w *launchWorld, id domain.SessionID) { w.remove(id) },
	} {
		t.Run(name, func(t *testing.T) {
			w := newLaunchWorld(t)
			a, b := w.newIdea("Alpha", "a"), w.newIdea("Beta", "b")
			first, err := w.launch("r1", a)
			if err != nil {
				t.Fatal(err)
			}
			between(w, first)

			if _, err := w.launch("r1", b); errCode(t, err) != "PLANNING_REQUEST_REUSED" {
				t.Fatalf("launch with another idea = %v, want PLANNING_REQUEST_REUSED", err)
			}
			if got := w.view(b); len(got.Launches) != 0 {
				t.Fatalf("Beta was tied to an orchestrator that never read it: %+v", got.Launches)
			}
			if again, err := w.launch("r1", a); err != nil || again != first {
				t.Fatalf("same ideas again = %s, %v; want %s", again, err, first)
			}
		})
	}
}
