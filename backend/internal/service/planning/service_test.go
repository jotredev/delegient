package planning_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	chatsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/chat"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/sqlitetest"
)

// fakeAgents reopens chats and keeps what was written into them.
type fakeAgents struct {
	store    *sqlite.Store
	restored []domain.SessionID
	// sent keeps one message per ID, as a conversation does.
	sent    map[string]string
	sends   int
	sendErr error
	// stopped is a chat left open with nobody running it, as after a restart.
	stopped    bool
	resumed    []domain.SessionID
	killed     []domain.SessionID
	resumeErr  error
	restoreErr error
	// startsOnResume leaves the agent running even though resume reported resumeErr.
	startsOnResume bool
	order          []string
	// running are the sessions with an agent on them; probeErr makes that
	// impossible to tell.
	running  map[domain.SessionID]bool
	probeErr error
	// upFrom, when set, brings the agents up at that probe and keeps them up.
	upFrom, probes int
}

func (f *fakeAgents) AgentRunning(_ context.Context, id domain.SessionID) (bool, error) {
	f.probes++
	return f.running[id] || (f.upFrom > 0 && f.probes >= f.upFrom), f.probeErr
}

func (f *fakeAgents) Spawn(context.Context, ports.SpawnConfig) (domain.Session, int, int, error) {
	return domain.Session{}, 0, 0, errors.New("not used")
}

func (f *fakeAgents) Restore(ctx context.Context, id domain.SessionID) (sessionsvc.RestoreOutcome, error) {
	f.restored = append(f.restored, id)
	if f.restoreErr != nil {
		return sessionsvc.RestoreOutcome{}, f.restoreErr
	}
	rec, _, err := f.store.GetSession(ctx, id)
	if err != nil {
		return sessionsvc.RestoreOutcome{}, err
	}
	rec.IsTerminated = false
	f.stopped = false
	return sessionsvc.RestoreOutcome{}, f.store.UpdateSession(ctx, rec)
}

func (f *fakeAgents) ResumeAgent(_ context.Context, id domain.SessionID) (sessionsvc.ResumeAgentOutcome, error) {
	f.resumed = append(f.resumed, id)
	if f.resumeErr == nil || f.startsOnResume {
		f.stopped = false
	}
	return sessionsvc.ResumeAgentOutcome{}, f.resumeErr
}

func (f *fakeAgents) ProjectIssue(context.Context, domain.ProjectID, int) (domain.Issue, error) {
	return domain.Issue{}, errors.New("not used")
}

func (f *fakeAgents) SendAsPerson(_ context.Context, _ domain.SessionID, message, id string) error {
	if f.sendErr != nil {
		return f.sendErr
	}
	if f.stopped {
		return fmt.Errorf("send: %w", chatsvc.ErrNoController)
	}
	f.sends++
	f.order = append(f.order, id)
	f.sent[id] = message
	return nil
}

type fixture struct {
	t      *testing.T
	dir    string
	store  *sqlite.Store
	agents *fakeAgents
	svc    *planning.Service
	chat   domain.SessionID
	now    time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, dir: t.TempDir(), now: time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)}
	f.open()
	ctx := context.Background()
	if err := f.store.UpsertProject(ctx, domain.ProjectRecord{ID: "p", Path: f.dir, RegisteredAt: f.now}); err != nil {
		t.Fatal(err)
	}
	chat, err := f.store.CreateSession(ctx, domain.SessionRecord{
		ProjectID: "p", Kind: domain.KindPlanner, Mode: domain.SessionModeChat, DisplayName: "Ideas",
		Activity:  domain.Activity{State: domain.ActivityIdle, LastActivityAt: f.now},
		CreatedAt: f.now, UpdatedAt: f.now,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.chat = chat.ID
	return f
}

// open opens the store and builds a service over it, as a daemon start does.
func (f *fixture) open() {
	f.t.Helper()
	open := sqlitetest.Open
	if f.store != nil {
		open = sqlite.Open
	}
	store, err := open(f.dir)
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = store.Close() })
	sent := map[string]string{}
	if f.agents != nil {
		sent = f.agents.sent
	}
	f.store = store
	f.agents = &fakeAgents{store: store, sent: sent}
	f.svc = planning.New(planning.Deps{
		Store: store, Sessions: f.agents, Messenger: f.agents, DataDir: f.dir,
		Now: func() time.Time { return f.now },
	})
}

func (f *fixture) restart() {
	f.t.Helper()
	if err := f.store.Close(); err != nil {
		f.t.Fatal(err)
	}
	f.open()
}

func (f *fixture) idea() planning.IdeaDetailView {
	f.t.Helper()
	idea, err := f.svc.CreateIdea(context.Background(), "p", planning.IdeaInput{
		Title: "Offline mode", Body: "## What\n\nA\n\n## How we will know\n\nB\n",
	}, planning.Actor{Session: f.chat})
	if err != nil {
		f.t.Fatal(err)
	}
	return idea
}

func (f *fixture) file(idea planning.IdeaDetailView) string {
	f.t.Helper()
	data, err := os.ReadFile(planning.FilePath(f.dir, "p", idea.ID))
	if err != nil {
		f.t.Fatal(err)
	}
	return string(data)
}

func TestDeletingAChatKeepsItsIdeas(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	idea := f.idea()
	if idea.Author != "agent" || idea.ChatSessionID == nil {
		t.Fatalf("idea = %+v, want the chat's agent as author", idea)
	}
	chat, _, err := f.store.GetSession(ctx, f.chat)
	if err != nil {
		t.Fatal(err)
	}
	chat.IsTerminated = true
	if err := f.store.UpdateSession(ctx, chat); err != nil {
		t.Fatal(err)
	}
	if deleted, err := f.store.DeleteTerminatedSession(ctx, f.chat); err != nil || !deleted {
		t.Fatalf("delete chat = %v, %v", deleted, err)
	}
	got, err := f.svc.Idea(ctx, idea.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ChatSessionID != nil || got.Body != idea.Body {
		t.Fatalf("idea after deleting its chat = %+v", got)
	}
	if f.file(got) != got.Document {
		t.Fatal("the idea's file is gone or differs from its document")
	}
}

func TestDeletingAProjectDeletesItsIdeasAndFiles(t *testing.T) {
	f := newFixture(t)
	idea := f.idea()
	if err := f.svc.DeleteProject(context.Background(), "p"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Idea(context.Background(), idea.ID); err == nil {
		t.Fatal("the idea survived its project")
	}
	if _, err := os.Stat(planning.FilePath(f.dir, "p", idea.ID)); !os.IsNotExist(err) {
		t.Fatalf("idea file stat = %v, want not exist", err)
	}
}

func TestConcurrentEditsLoseNoVersion(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	idea := f.idea()
	person, agent := "The person's text", "The agent's text"
	saved, err := f.svc.UpdateIdea(ctx, idea.ID, planning.IdeaPatch{Version: idea.Version, Body: &person}, planning.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.UpdateIdea(ctx, idea.ID, planning.IdeaPatch{Version: idea.Version, Body: &agent}, planning.Actor{Session: f.chat})
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "PLANNING_IDEA_CONFLICT" {
		t.Fatalf("stale save = %v, want a conflict", err)
	}
	current, ok := apiErr.Details["current"].(planning.IdeaDetailView)
	if !ok || current.Body != person || apiErr.Details["currentVersion"] != saved.Version {
		t.Fatalf("conflict details = %+v", apiErr.Details)
	}
	versions, err := f.svc.Versions(ctx, idea.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 2 || versions[0].Body != person || versions[0].Author != "user" || versions[1].Body != idea.Body {
		t.Fatalf("versions = %+v", versions)
	}
}

func TestPendingQuestionsAreComposedIntoTheDocument(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	idea := f.idea()
	got, err := f.svc.AddQuestion(ctx, idea.ID, "Which devices?", []string{"Phone", "Desktop"}, planning.Actor{Session: f.chat})
	if err != nil {
		t.Fatal(err)
	}
	want := "## What\n\nA\n\n## Still to decide\n\n- Which devices?\n  - Phone\n  - Desktop\n\n## How we will know\n\nB\n"
	if got.Document != want || got.Body != idea.Body || got.Status != "needs_you" {
		t.Fatalf("document = %q, status %s", got.Document, got.Status)
	}
	if f.file(got) != want {
		t.Fatalf("file = %q", f.file(got))
	}
	got, err = f.svc.DeleteQuestion(ctx, idea.ID, got.Questions[0].ID, planning.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Document != idea.Body || got.PendingQuestions != 0 {
		t.Fatalf("document without questions = %q", got.Document)
	}
}

func TestAnswerReachesAClosedChatOnceAcrossARestart(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	idea := f.idea()
	asked, err := f.svc.AddQuestion(ctx, idea.ID, "Which devices?", nil, planning.Actor{Session: f.chat})
	if err != nil {
		t.Fatal(err)
	}
	question := asked.Questions[0].ID

	// The question survives a restart.
	f.restart()
	if got, err := f.svc.Idea(ctx, idea.ID); err != nil || got.PendingQuestions != 1 {
		t.Fatalf("after restart = %+v, %v", got, err)
	}
	chat, _, err := f.store.GetSession(ctx, f.chat)
	if err != nil {
		t.Fatal(err)
	}
	chat.IsTerminated = true
	if err := f.store.UpdateSession(ctx, chat); err != nil {
		t.Fatal(err)
	}

	// The daemon stops between saving the answer and sending it.
	f.agents.sendErr = errors.New("stopped")
	if _, err := f.svc.AnswerQuestion(ctx, idea.ID, question, "Phones", planning.Actor{}); err != nil {
		t.Fatal(err)
	}
	if len(f.agents.restored) != 1 || f.agents.sends != 0 {
		t.Fatalf("restored %v, sends %d", f.agents.restored, f.agents.sends)
	}
	f.restart()
	f.svc.DeliverPendingAnswers(ctx)
	f.svc.DeliverPendingAnswers(ctx)
	got, err := f.svc.AnswerQuestion(ctx, idea.ID, question, "Desktops", planning.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	if f.agents.sends != 1 || len(f.agents.sent) != 1 {
		t.Fatalf("sends = %d, messages %v", f.agents.sends, f.agents.sent)
	}
	message := f.agents.sent["planning-answer-"+question]
	if !strings.Contains(message, "> Which devices?") || !strings.Contains(message, "Phones") {
		t.Fatalf("message = %q", message)
	}
	if got.Questions[0].Answer != "Phones" {
		t.Fatalf("a second answer replaced the first: %q", got.Questions[0].Answer)
	}
}

// stoppedChat is an idea with a pending question whose chat stayed open across a
// restart without its agent.
func stoppedChat(t *testing.T) (*fixture, string, string) {
	t.Helper()
	f := newFixture(t)
	idea := f.idea()
	asked, err := f.svc.AddQuestion(context.Background(), idea.ID, "Which devices?", nil, planning.Actor{Session: f.chat})
	if err != nil {
		t.Fatal(err)
	}
	f.restart()
	f.agents.stopped = true
	return f, idea.ID, asked.Questions[0].ID
}

func TestAnAnswerResumesAnOpenChatWhoseAgentStopped(t *testing.T) {
	f, idea, question := stoppedChat(t)
	ctx := context.Background()
	if _, err := f.svc.AnswerQuestion(ctx, idea, question, "Phones", planning.Actor{}); err != nil {
		t.Fatal(err)
	}
	f.svc.DeliverPendingAnswers(ctx)
	if len(f.agents.resumed) != 1 || len(f.agents.restored) != 0 || f.agents.sends != 1 {
		t.Fatalf("resumed %v, restored %v, sends %d", f.agents.resumed, f.agents.restored, f.agents.sends)
	}
	if message := f.agents.sent["planning-answer-"+question]; !strings.Contains(message, "Phones") {
		t.Fatalf("message = %q", message)
	}
}

func TestAnAnswerStaysPendingWhileItsAgentCannotStart(t *testing.T) {
	f, idea, question := stoppedChat(t)
	ctx := context.Background()
	f.agents.resumeErr = apierr.Conflict("SESSION_OPEN_ELSEWHERE", "open elsewhere", nil)
	got, err := f.svc.AnswerQuestion(ctx, idea, question, "Phones", planning.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Questions[0].Answer != "Phones" || f.agents.sends != 0 {
		t.Fatalf("answer %q, sends %d", got.Questions[0].Answer, f.agents.sends)
	}
	// The next daemon start delivers it, so it was never marked as delivered.
	f.restart()
	f.svc.DeliverPendingAnswers(ctx)
	if f.agents.sends != 1 {
		t.Fatalf("sends = %d, want the pending answer delivered", f.agents.sends)
	}
}

// Another path can start the agent between the failed send and the resume.
func TestAnAnswerIsSentWhenItsAgentIsAlreadyRunning(t *testing.T) {
	f, idea, question := stoppedChat(t)
	f.agents.resumeErr = apierr.Conflict("AGENT_NOT_EXITED", "still running", nil)
	f.agents.startsOnResume = true
	if _, err := f.svc.AnswerQuestion(context.Background(), idea, question, "Phones", planning.Actor{}); err != nil {
		t.Fatal(err)
	}
	if f.agents.sends != 1 {
		t.Fatalf("sends = %d", f.agents.sends)
	}
}

func TestTwoDeliveriesAtOnceSendTheAnswerOnce(t *testing.T) {
	f, idea, question := stoppedChat(t)
	ctx := context.Background()
	f.agents.resumeErr = apierr.Conflict("SESSION_OPEN_ELSEWHERE", "open elsewhere", nil)
	if _, err := f.svc.AnswerQuestion(ctx, idea, question, "Phones", planning.Actor{}); err != nil {
		t.Fatal(err)
	}
	f.agents.resumeErr, f.agents.resumed = nil, nil
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { f.svc.DeliverPendingAnswers(ctx) })
	}
	wg.Wait()
	if len(f.agents.resumed) != 1 || f.agents.sends != 1 {
		t.Fatalf("resumed %v, sends %d", f.agents.resumed, f.agents.sends)
	}
}

func TestHeldAnswersArriveInOrderOnceTheChatHasAnAgentAgain(t *testing.T) {
	f, idea, first := stoppedChat(t)
	ctx := context.Background()
	f.now = f.now.Add(time.Minute)
	asked, err := f.svc.AddQuestion(ctx, idea, "Which format?", nil, planning.Actor{Session: f.chat})
	if err != nil {
		t.Fatal(err)
	}
	second := asked.Questions[1].ID
	f.agents.resumeErr = apierr.Conflict("SESSION_OPEN_ELSEWHERE", "open elsewhere", nil)
	for _, answer := range []struct{ question, text string }{{second, "PDF"}, {first, "Phones"}} {
		f.now = f.now.Add(time.Minute)
		if _, err := f.svc.AnswerQuestion(ctx, idea, answer.question, answer.text, planning.Actor{}); err != nil {
			t.Fatal(err)
		}
	}

	// A signal for another chat, or one that finds no agent, delivers nothing
	// and never starts one.
	resumed := len(f.agents.resumed)
	f.svc.ChatAgentStarted(ctx, "p-other")
	f.svc.ChatAgentStarted(ctx, f.chat)
	if f.agents.sends != 0 || len(f.agents.resumed) != resumed {
		t.Fatalf("sends %d, resumed %v", f.agents.sends, f.agents.resumed)
	}

	// The person resumes the agent from the chat.
	f.agents.stopped = false
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { f.svc.ChatAgentStarted(ctx, f.chat) })
	}
	wg.Wait()
	want := []string{"planning-answer-" + second, "planning-answer-" + first}
	if !slices.Equal(f.agents.order, want) {
		t.Fatalf("delivered %v, want %v", f.agents.order, want)
	}
}

func TestStatusAndChatListFollowTheFacts(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	idea := f.idea()
	if idea.Status != "idea" {
		t.Fatalf("status = %s", idea.Status)
	}
	f.now = f.now.Add(domain.PlanningIdeaPausedAfter)
	if got, err := f.svc.Idea(ctx, idea.ID); err != nil || got.Status != "paused" {
		t.Fatalf("after three days = %s, %v", got.Status, err)
	}
	done, err := f.svc.SetDone(ctx, idea.ID, true)
	if err != nil || done.Status != "done" {
		t.Fatalf("done = %s, %v", done.Status, err)
	}
	chats, err := f.svc.Chats(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	if len(chats) != 1 || chats[0].IdeaCount != 1 || chats[0].Status != "closed" || chats[0].AwaitingAnswer || !chats[0].Implemented {
		t.Fatalf("chats = %+v", chats)
	}
}

// A planning chat's project and origin chat come from its session, whatever
// its agent sends, and it cannot write another project's ideas.
func TestPlanningChatOnlyWritesItsOwnProject(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if err := f.store.UpsertProject(ctx, domain.ProjectRecord{ID: "q", Path: t.TempDir(), RegisteredAt: f.now}); err != nil {
		t.Fatal(err)
	}
	agent := planning.Actor{Session: f.chat}
	own, err := f.svc.CreateIdea(ctx, "p", planning.IdeaInput{Title: "Mine", ChatSessionID: "made-up"}, agent)
	if err != nil || own.ChatSessionID == nil || *own.ChatSessionID != string(f.chat) {
		t.Fatalf("own idea = %+v, %v", own, err)
	}
	other, err := f.svc.CreateIdea(ctx, "q", planning.IdeaInput{Title: "Theirs"}, planning.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	title := "Changed"
	_, create := f.svc.CreateIdea(ctx, "q", planning.IdeaInput{Title: "x"}, agent)
	_, update := f.svc.UpdateIdea(ctx, other.ID, planning.IdeaPatch{Version: 1, Title: &title}, agent)
	_, ask := f.svc.AddQuestion(ctx, other.ID, "x?", nil, agent)
	for name, err := range map[string]error{"create": create, "update": update, "ask": ask} {
		var apiErr *apierr.Error
		if !errors.As(err, &apiErr) || apiErr.Code != "PLANNING_OTHER_PROJECT" {
			t.Errorf("%s in another project = %v", name, err)
		}
	}
}
