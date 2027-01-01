package planning_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
)

func (f *fakeAgents) Kill(ctx context.Context, id domain.SessionID) (bool, error) {
	f.killed = append(f.killed, id)
	rec, _, err := f.store.GetSession(ctx, id)
	if err != nil {
		return false, err
	}
	rec.IsTerminated = true
	return true, f.store.UpdateSession(ctx, rec)
}

// namedChat is a chat as its first message leaves it.
func (f *fixture) namedChat(message, title string) domain.SessionID {
	f.t.Helper()
	rec, err := f.store.CreateSession(context.Background(), domain.SessionRecord{
		ProjectID: "p", Kind: domain.KindPlanner, Mode: domain.SessionModeChat, DisplayName: title,
		Metadata:  domain.SessionMetadata{Prompt: message},
		Activity:  domain.Activity{State: domain.ActivityIdle, LastActivityAt: f.now},
		CreatedAt: f.now, UpdatedAt: f.now,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return rec.ID
}

func (f *fixture) record(id domain.SessionID) domain.SessionRecord {
	f.t.Helper()
	rec, ok, err := f.store.GetSession(context.Background(), id)
	if err != nil || !ok {
		f.t.Fatal(ok, err)
	}
	return rec
}

func (f *fixture) activity(id domain.SessionID, state domain.ActivityState) {
	f.t.Helper()
	rec := f.record(id)
	rec.Activity.State = state
	if err := f.store.UpdateSession(context.Background(), rec); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) save(chat domain.SessionID, title, chatName string) planning.IdeaDetailView {
	f.t.Helper()
	idea, err := f.svc.CreateIdea(context.Background(), "p", planning.IdeaInput{Title: title, ChatName: chatName}, planning.Actor{Session: chat})
	if err != nil {
		f.t.Fatal(err)
	}
	return idea
}

func (f *fixture) done(id string, done bool) {
	f.t.Helper()
	if _, err := f.svc.SetDone(context.Background(), id, done); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) takesMessages(chat domain.SessionID) bool {
	f.t.Helper()
	err := f.svc.RequireOpenChat(context.Background(), chat)
	if err == nil {
		return true
	}
	if code := errCode(f.t, err); code != "PLANNING_CHAT_IMPLEMENTED" {
		f.t.Fatal(err)
	}
	return false
}

func TestChatsAreNamedByTopic(t *testing.T) {
	f := newFixture(t)
	for i := range 10 {
		message := fmt.Sprintf("Quiero una cosa %d", i)
		byAgent := f.namedChat(message, message)
		f.save(byAgent, "Título largo del plan", fmt.Sprintf("  Tema corto %d\n", i))
		if got := f.record(byAgent).DisplayName; got != fmt.Sprintf("Tema corto %d", i) {
			t.Fatalf("name = %q, want the agent's", got)
		}
		byTitle := f.namedChat(message, message)
		f.save(byTitle, fmt.Sprintf("Plan %d", i), "")
		if got := f.record(byTitle).DisplayName; got != fmt.Sprintf("Plan %d", i) {
			t.Fatalf("name = %q, want the first plan's title", got)
		}
		// Only the first plan names the chat.
		f.save(byTitle, "Otro plan", "Otro nombre")
		if got := f.record(byTitle).DisplayName; got != fmt.Sprintf("Plan %d", i) {
			t.Fatalf("name = %q after a second plan", got)
		}
	}
}

func TestAPersonsChatNameNeverChangesByItself(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	renamed := f.namedChat("Quiero avisos", "Mi nombre")
	f.save(renamed, "Avisos", "Avisos en el teléfono")
	if got := f.record(renamed).DisplayName; got != "Mi nombre" {
		t.Fatalf("name = %q, want the one written before", got)
	}

	// The person wrote exactly the automatic name.
	same := f.namedChat("Quiero avisos", "Quiero avisos")
	if err := f.svc.ChatRenamed(ctx, same); err != nil {
		t.Fatal(err)
	}
	f.restart()
	f.save(same, "Avisos", "Avisos en el teléfono")
	if got := f.record(same).DisplayName; got != "Quiero avisos" {
		t.Fatalf("name = %q, want the person's", got)
	}
}

func TestAnImplementedChatIsClosed(t *testing.T) {
	f := newFixture(t)
	if !f.takesMessages(f.chat) {
		t.Fatal("a chat with no plans is implemented")
	}
	first, second := f.idea(), f.idea()
	f.done(first.ID, true)
	if !f.takesMessages(f.chat) || len(f.agents.killed) != 0 {
		t.Fatal("the chat closed with a plan left to implement")
	}
	f.done(second.ID, true)
	if f.takesMessages(f.chat) {
		t.Fatal("the chat still takes messages")
	}
	if !f.record(f.chat).IsTerminated {
		t.Fatal("the agent is still running")
	}

	f.done(second.ID, false)
	if !f.takesMessages(f.chat) || f.record(f.chat).IsTerminated {
		t.Fatalf("unmarking did not reopen the chat: restored %v", f.agents.restored)
	}
}

func TestAChatThePersonClosedStaysClosedWhenUnmarked(t *testing.T) {
	f := newFixture(t)
	idea := f.idea()
	if _, err := f.agents.Kill(context.Background(), f.chat); err != nil {
		t.Fatal(err)
	}
	f.done(idea.ID, true)
	f.done(idea.ID, false)
	if len(f.agents.restored) != 0 {
		t.Fatalf("restored %v", f.agents.restored)
	}
}

func TestAnImplementedChatFinishesItsAnswerBeforeClosing(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	idea := f.idea()
	f.activity(f.chat, domain.ActivityActive)
	f.done(idea.ID, true)
	if err := f.svc.SettleChat(ctx, f.chat); err != nil {
		t.Fatal(err)
	}
	if len(f.agents.killed) != 0 || f.takesMessages(f.chat) {
		t.Fatalf("killed = %v while answering; or it still takes messages", f.agents.killed)
	}
	// The daemon restarts before the answer ends.
	f.restart()
	f.activity(f.chat, domain.ActivityIdle)
	f.svc.SettleChats(ctx, "p")
	if !f.record(f.chat).IsTerminated {
		t.Fatal("the chat did not close once the answer ended")
	}
	f.done(idea.ID, false)
	if f.record(f.chat).IsTerminated {
		t.Fatal("unmarking after a restart did not reopen the chat")
	}
}

func TestAMergedPullRequestOrAClosedIssueClosesTheChat(t *testing.T) {
	t.Run("merged", func(t *testing.T) {
		w := newLaunchWorld(t)
		idea := w.f.idea()
		orch, err := w.launch("r1", idea.ID)
		if err != nil {
			t.Fatal(err)
		}
		w.pr(orch, 1, true, false)
		w.sweep()
		if w.f.takesMessages(w.f.chat) || !w.f.record(w.f.chat).IsTerminated {
			t.Fatal("the merge did not close the chat")
		}
	})
	t.Run("issue", func(t *testing.T) {
		w := newLaunchWorld(t)
		idea := w.f.idea()
		w.tie(idea.ID, 7)
		w.states["o/r#7"] = domain.IssueDone
		w.f.now = w.f.now.Add(time.Hour)
		if _, err := w.l.Ideas(context.Background(), "p"); err != nil {
			t.Fatal(err)
		}
		if w.f.takesMessages(w.f.chat) || !w.f.record(w.f.chat).IsTerminated {
			t.Fatal("the closed issue did not close the chat")
		}
	})
}

func TestAnImplementedPlanOnlyTakesANewTitle(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	idea := f.idea()
	asked, err := f.svc.AddQuestion(ctx, idea.ID, "¿Sí?", nil, planning.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	f.done(idea.ID, true)

	text, complete := "otro", true
	for name, patch := range map[string]planning.IdeaPatch{
		"body": {Body: &text}, "summary": {Summary: &text}, "complete": {Complete: &complete},
	} {
		patch.Version = idea.Version
		_, err := f.svc.UpdateIdea(ctx, idea.ID, patch, planning.Actor{})
		if err == nil || errCode(t, err) != "PLANNING_IDEA_IMPLEMENTED" {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	_, err = f.svc.AddQuestion(ctx, idea.ID, "¿Otra?", nil, planning.Actor{})
	if err == nil || errCode(t, err) != "PLANNING_IDEA_IMPLEMENTED" {
		t.Fatalf("question: err = %v", err)
	}
	_, err = f.svc.DeleteQuestion(ctx, idea.ID, asked.Questions[0].ID, planning.Actor{})
	if err == nil || errCode(t, err) != "PLANNING_IDEA_IMPLEMENTED" {
		t.Fatalf("delete question: err = %v", err)
	}
	title, body := "Nuevo título", idea.Body
	got, err := f.svc.UpdateIdea(ctx, idea.ID, planning.IdeaPatch{Version: idea.Version, Title: &title, Body: &body}, planning.Actor{})
	if err != nil || got.Title != title {
		t.Fatalf("rename = %q, %v", got.Title, err)
	}
	if err := f.svc.DeleteIdea(ctx, idea.ID); err != nil {
		t.Fatal(err)
	}
}

func TestAnsweringAnImplementedPlanDoesNotWakeItsChat(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	idea := f.idea()
	// A second plan keeps the chat open.
	f.idea()
	asked, err := f.svc.AddQuestion(ctx, idea.ID, "¿Sí?", nil, planning.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	f.done(idea.ID, true)
	if _, err := f.svc.AnswerQuestion(ctx, idea.ID, asked.Questions[0].ID, "Sí", planning.Actor{}); err != nil {
		t.Fatal(err)
	}
	f.svc.DeliverPendingAnswers(ctx)
	if f.agents.sends != 0 || len(f.agents.restored) != 0 || len(f.agents.resumed) != 0 {
		t.Fatalf("sends %d, restored %v, resumed %v", f.agents.sends, f.agents.restored, f.agents.resumed)
	}
}

func TestChatsSayWhenTheyAreImplemented(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	idea := f.idea()
	if _, err := f.svc.AddQuestion(ctx, idea.ID, "¿Sí?", nil, planning.Actor{}); err != nil {
		t.Fatal(err)
	}
	f.done(idea.ID, true)
	chats, err := f.svc.Chats(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	if len(chats) != 1 || !chats[0].Implemented || chats[0].AwaitingAnswer || chats[0].Status != "closed" {
		t.Fatalf("chats = %+v", chats)
	}
}

// fakeChats is what the chat service knows about a conversation.
type fakeChats struct {
	live, queued bool
	drained      int
}

func (c *fakeChats) HasLiveWork(context.Context, domain.SessionID) (bool, error) { return c.live, nil }

func (c *fakeChats) HasQueued(context.Context, domain.SessionID) (bool, error) { return c.queued, nil }

func (c *fakeChats) CancelScheduledRetries(context.Context, domain.SessionID) error { return nil }

func (c *fakeChats) DrainQueued(context.Context, domain.SessionID) error {
	c.drained++
	c.queued = false
	return nil
}

func (f *fixture) conversations() *fakeChats {
	chats := &fakeChats{}
	f.svc.SetChats(chats)
	return chats
}

// Stopping the agent would fail the queued message, so it stays running.
func TestAQueuedMessageWaitsAndLeavesWhenThePlanIsUnmarked(t *testing.T) {
	f := newFixture(t)
	chats := f.conversations()
	idea := f.idea()
	chats.queued = true
	f.done(idea.ID, true)
	// The turn that was running ends and the chat asks to send the queue.
	if ok, err := f.svc.AdmitQueue(context.Background(), f.chat); err != nil || ok {
		t.Fatal("an implemented chat may not send its queue")
	}
	if f.takesMessages(f.chat) || len(f.agents.killed) != 0 {
		t.Fatalf("killed = %v with a message queued; or it still takes messages", f.agents.killed)
	}
	if chats.drained != 0 {
		t.Fatal("the queued message left while implemented")
	}
	f.done(idea.ID, false)
	if chats.drained != 1 {
		t.Fatalf("drained = %d after unmarking", chats.drained)
	}
}

// A turn that ended asking to sign in leaves the chat waiting, not answering.
func TestAnImplementedChatWaitsOnlyForALiveTurn(t *testing.T) {
	for name, live := range map[string]bool{"sign-in": false, "card": true} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			chats := f.conversations()
			chats.live = live
			idea := f.idea()
			f.activity(f.chat, domain.ActivityWaitingInput)
			f.done(idea.ID, true)
			if got := f.record(f.chat).IsTerminated; got == live {
				t.Fatalf("terminated = %v with live = %v", got, live)
			}
		})
	}
	t.Run("screen", func(t *testing.T) {
		f := newFixture(t)
		chats := f.conversations()
		chats.queued = true
		idea := f.idea()
		f.activity(f.chat, domain.ActivityWaitingInput)
		f.done(idea.ID, true)
		list, err := f.svc.Chats(context.Background(), "p")
		if err != nil || len(list) != 1 || list[0].Status != "idle" || list[0].AwaitingAnswer {
			t.Fatalf("chats = %+v, %v; want idle so the composer goes", list, err)
		}
	})
}

// A message already on its way to the agent leaves the session reading idle.
func TestAnIdleChatWithATurnInFlightIsNotStopped(t *testing.T) {
	f := newFixture(t)
	chats := f.conversations()
	chats.live = true
	idea := f.idea()
	f.activity(f.chat, domain.ActivityIdle)
	f.done(idea.ID, true)
	if f.record(f.chat).IsTerminated {
		t.Fatal("stopped the agent in the middle of a dispatch")
	}
	chats.live = false
	f.svc.SettleChats(context.Background(), "p")
	if !f.record(f.chat).IsTerminated {
		t.Fatal("the sweep did not close it once the turn ended")
	}
}

func TestAChatThatFailsToReopenIsRetried(t *testing.T) {
	f := newFixture(t)
	idea := f.idea()
	f.done(idea.ID, true)
	f.agents.restoreErr = errors.New("folder unavailable")
	f.done(idea.ID, false)
	if !f.record(f.chat).IsTerminated {
		t.Fatal("restored through an error")
	}
	f.agents.restoreErr = nil
	f.svc.SettleChats(context.Background(), "p")
	if f.record(f.chat).IsTerminated {
		t.Fatal("the next sweep did not reopen the chat")
	}
}

// countingStore counts the project-wide reads a sweep makes.
type countingStore struct {
	planning.Store
	reads int
}

func (s *countingStore) ListPlanningIdeas(ctx context.Context, project domain.ProjectID) ([]domain.PlanningIdea, error) {
	s.reads++
	return s.Store.ListPlanningIdeas(ctx, project)
}

func TestASweepReadsTheProjectOnce(t *testing.T) {
	f := newFixture(t)
	for i := range 5 {
		f.save(f.namedChat("Quiero algo", "Quiero algo"), fmt.Sprintf("Plan %d", i), "")
	}
	store := &countingStore{Store: f.store}
	svc := planning.New(planning.Deps{Store: store, Sessions: f.agents, Messenger: f.agents, DataDir: f.dir})
	svc.SettleChats(context.Background(), "p")
	if store.reads != 1 {
		t.Fatalf("idea lists = %d, want 1", store.reads)
	}
}

// A plan implemented between the check and the send refuses it: the answer stays
// owed, and nothing is logged as a failure.
func TestARefusedAnswerDeliveryIsNotAFailure(t *testing.T) {
	f := newFixture(t)
	var logged strings.Builder
	f.svc = planning.New(planning.Deps{
		Store: f.store, Sessions: f.agents, Messenger: f.agents, DataDir: f.dir,
		Now: func() time.Time { return f.now }, Logger: slog.New(slog.NewTextHandler(&logged, nil)),
	})
	f.agents.sendErr = apierr.Conflict(domain.PlanningChatImplementedCode, "implemented", nil)
	idea := f.idea()
	ctx := context.Background()
	asked, err := f.svc.AddQuestion(ctx, idea.ID, "Where?", nil, planning.Actor{Session: f.chat})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.AnswerQuestion(ctx, idea.ID, asked.Questions[0].ID, "Phones", planning.Actor{}); err != nil {
		t.Fatal(err)
	}
	f.svc.DeliverPendingAnswers(ctx)
	if pending, err := f.store.ListUndeliveredPlanningAnswers(ctx); err != nil || len(pending) != 1 || logged.Len() != 0 {
		t.Fatalf("pending = %d, %v; logged %q", len(pending), err, logged.String())
	}
}
