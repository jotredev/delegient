package planning_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
	workflowsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/workflow"
)

// launchWorld is the outside of the launcher: orchestrators, the tracker, the
// SCM provider and workflow plans.
type launchWorld struct {
	f        *fixture
	l        *planning.Launcher
	spawns   []sessionsvc.SpawnOrchestratorInput
	requests map[string]domain.SessionID
	// loseSpawn drops the answer after the orchestrator was created.
	loseSpawn bool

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
		plans: map[domain.SessionID]workflowsvc.PlanView{}, byID: map[string]workflowsvc.PlanView{},
	}
	w.build()
	return w
}

func (w *launchWorld) build() {
	w.f.svc.SetPlans(w)
	w.l = planning.NewLauncher(w.f.svc, planning.LaunchDeps{
		Store: w.f.store, Sessions: w, Tracker: w, PullRequests: w,
		Run: func(fn func()) { fn() },
	})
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
	return w.l.Launch(context.Background(), "p", planning.LaunchInput{IdeaIDs: ids, RequestID: requestID})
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

func TestLaunchSendsEveryDocumentAndNamesAfterTheFirst(t *testing.T) {
	w := newLaunchWorld(t)
	a := w.newIdea("Alpha", "## Qué es\n\nalpha body\n")
	b := w.newIdea("Beta", "beta body")
	if _, err := w.f.svc.AddQuestion(context.Background(), b, "Which color?", nil, planning.Actor{}); err != nil {
		t.Fatal(err)
	}

	session, err := w.launch("r1", a, b)
	if err != nil {
		t.Fatal(err)
	}
	got := w.spawns[0]
	if !got.New || got.Name != "Alpha +1" {
		t.Fatalf("spawn = %+v", got)
	}
	for _, want := range []string{"Alpha", "alpha body", "Beta", "beta body", "Which color?", "un solo issue"} {
		if !strings.Contains(got.Prompt, want) {
			t.Fatalf("prompt lacks %q:\n%s", want, got.Prompt)
		}
	}
	for _, id := range []string{a, b} {
		v := w.view(id)
		if v.Status != "running" || len(v.Launches) != 1 || v.Launches[0].OrchestratorSessionID != string(session) {
			t.Fatalf("idea = %+v", v.IdeaView)
		}
	}
}

func TestLaunchUsesTheIdeasIssueAndTiesItToAll(t *testing.T) {
	w := newLaunchWorld(t)
	a, b := w.newIdea("Alpha", "a"), w.newIdea("Beta", "b")
	w.tie(a, 7)

	if _, err := w.launch("r1", a, b); err != nil {
		t.Fatal(err)
	}
	prompt := w.spawns[0].Prompt
	if !strings.Contains(prompt, "https://github.com/o/r/issues/7") || !strings.Contains(prompt, "no crees otro") {
		t.Fatalf("prompt = %s", prompt)
	}
	if v := w.view(b); v.Issue == nil || v.Issue.Number != 7 {
		t.Fatalf("issue = %+v", v.Issue)
	}
}

func TestLaunchRefusesDifferentIssues(t *testing.T) {
	w := newLaunchWorld(t)
	a, b := w.newIdea("Alpha", "a"), w.newIdea("Beta", "b")
	w.tie(a, 7)
	w.tie(b, 8)
	_, err := w.launch("r1", a, b)
	if errCode(t, err) != "PLANNING_DIFFERENT_ISSUES" || len(w.spawns) != 0 {
		t.Fatalf("err = %v, spawns = %d", err, len(w.spawns))
	}
}

func TestTheSameIssueIsOnTheSameServer(t *testing.T) {
	first := "https://gitlab.com/org/app/-/issues/7"
	for second, same := range map[string]bool{
		"https://GitLab.com:443/org/app/-/issues/7":  true,
		"https://git.example.com/org/app/-/issues/7": false,
		"https://gitlab.com:8443/org/app/-/issues/7": false,
	} {
		t.Run(second, func(t *testing.T) {
			w := newLaunchWorld(t)
			a, b := w.newIdea("Alpha", "a"), w.newIdea("Beta", "b")
			for id, address := range map[string]string{a: first, b: second} {
				issue := domain.PlanningIssue{Provider: "gitlab", Repo: "org/app", Number: 7, URL: address}
				if err := w.f.store.SetPlanningIdeaIssue(context.Background(), id, issue, w.f.now); err != nil {
					t.Fatal(err)
				}
			}
			_, err := w.launch("r1", a, b)
			if same && err != nil {
				t.Fatal(err)
			}
			if !same && (errCode(t, err) != "PLANNING_DIFFERENT_ISSUES" || len(w.spawns) != 0) {
				t.Fatalf("err = %v, spawns = %d", err, len(w.spawns))
			}
		})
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

func TestLaunchRefusesToMixARunningIdeaAndRelaunchesAnOrphan(t *testing.T) {
	w := newLaunchWorld(t)
	a, b := w.newIdea("Alpha", "a"), w.newIdea("Beta", "b")
	session, err := w.launch("r1", a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.launch("r2", a, b); errCode(t, err) != "PLANNING_IDEA_RUNNING" {
		t.Fatal(err)
	}
	rec, _, _ := w.f.store.GetSession(context.Background(), session)
	rec.IsTerminated = true
	if err := w.f.store.UpdateSession(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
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

func TestRelaunchingAFinishedIdeaFollowsTheNewLaunch(t *testing.T) {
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
			w.f.now = w.f.now.Add(time.Minute)

			first, err := w.launch("r1", a)
			if err != nil {
				t.Fatal(err)
			}
			if got := w.view(a); got.Status != "running" || got.DoneAt != nil {
				t.Fatalf("after launching: status = %s, doneAt = %v; want running", got.Status, got.DoneAt)
			}
			again, err := w.launch("r2", a)
			if err != nil || again != first || len(w.spawns) != 1 {
				t.Fatalf("second launch = %s, %v, %d spawns; want the running one", again, err, len(w.spawns))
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

			if _, err := w.launch("r1", a, b); errCode(t, err) != "PLANNING_REQUEST_REUSED" {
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

func TestARepeatedRequestFinishesAPartialRecord(t *testing.T) {
	w := newLaunchWorld(t)
	ctx := context.Background()
	a, b := w.newIdea("Alpha", "a"), w.newIdea("Beta", "b")
	w.loseSpawn = true
	if _, err := w.launch("r1", a, b); err == nil {
		t.Fatal("want the lost answer")
	}
	session := w.requests["planning:p:r1"]
	// Only the first idea got recorded.
	if err := w.f.store.AddPlanningLaunch(ctx, domain.PlanningLaunch{
		ID: "half", IdeaID: a, OrchestratorSessionID: session, RequestID: "r1", CreatedAt: w.f.now,
	}); err != nil {
		t.Fatal(err)
	}

	again, err := w.launch("r1", b, a)
	if err != nil || again != session {
		t.Fatalf("retry = %s, %v; want %s", again, err, session)
	}
	if got := w.view(b); len(got.Launches) != 1 || len(w.spawns) != 1 {
		t.Fatalf("Beta launches = %+v, spawns = %d", got.Launches, len(w.spawns))
	}
}
