package planning_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
)

// fakeCards is the chat's question cards.
type fakeCards struct {
	mu     sync.Mutex
	raised chan string
	closed map[string]string
	live   bool
}

func (f *fakeCards) RaiseQuestion(_ context.Context, _ domain.SessionID, requestID, _ string, _ []string) error {
	f.raised <- requestID
	return nil
}

func (f *fakeCards) CloseQuestion(_ context.Context, _ domain.SessionID, requestID, answer string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, done := f.closed[requestID]; done {
		return false, nil
	}
	f.closed[requestID] = answer
	return f.live, nil
}

func (f *fakeCards) QuestionLive(domain.SessionID, string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.live
}

func (f *fakeCards) endTurn() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.live = false
}

func (f *fakeCards) closedWith(requestID string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	answer, ok := f.closed[requestID]
	return answer, ok
}

type asked struct {
	idea planning.IdeaDetailView
	err  error
}

// ask has the chat's agent ask, and returns once the card is up.
func (f *fixture) ask(ctx context.Context, ideaID string) (*fakeCards, string, <-chan asked) {
	f.t.Helper()
	cards := &fakeCards{raised: make(chan string, 1), closed: map[string]string{}, live: true}
	f.svc.SetCards(cards)
	out := make(chan asked, 1)
	go func() {
		idea, err := f.svc.AskQuestion(ctx, ideaID, "Which store?", []string{"SQLite", "Files"}, planning.Actor{Session: f.chat})
		out <- asked{idea, err}
	}()
	select {
	case requestID := <-cards.raised:
		return cards, requestID, out
	case got := <-out:
		f.t.Fatalf("returned before raising a card: %v", got.err)
	case <-time.After(5 * time.Second):
		f.t.Fatal("no card was raised")
	}
	return nil, "", nil
}

func wait(t *testing.T, out <-chan asked) asked {
	t.Helper()
	select {
	case got := <-out:
		if got.err != nil {
			t.Fatal(got.err)
		}
		return got
	case <-time.After(5 * time.Second):
		t.Fatal("the agent is still waiting")
		return asked{}
	}
}

func TestAnAskedQuestionIsAnsweredOnceFromTheIdea(t *testing.T) {
	f := newFixture(t)
	idea := f.idea()
	cards, requestID, out := f.ask(context.Background(), idea.ID)
	question := requestID[len(ports.PlanningQuestionRequestPrefix)+len(idea.ID)+1:]

	if _, err := f.svc.AnswerQuestion(context.Background(), idea.ID, question, "SQLite", planning.Actor{}); err != nil {
		t.Fatal(err)
	}
	got := wait(t, out)
	if got.idea.Questions[0].Answer != "SQLite" {
		t.Fatalf("the agent got %+v", got.idea.Questions)
	}
	if answer, ok := cards.closedWith(requestID); !ok || answer != "SQLite" {
		t.Fatalf("chat card = %q, %v, want closed with the answer", answer, ok)
	}
	// Answering the card afterwards changes nothing, and nothing was messaged.
	if err := f.svc.AnswerCard(context.Background(), f.chat, requestID, ports.ChatInputResponse{Action: ports.ChatInputActionAccept, Content: map[string]any{"question_0": "Files"}}); err != nil {
		t.Fatal(err)
	}
	after, err := f.svc.Idea(context.Background(), idea.ID)
	if err != nil || after.Questions[0].Answer != "SQLite" || f.agents.sends != 0 {
		t.Fatalf("answer = %+v, sends = %d, %v", after.Questions, f.agents.sends, err)
	}
}

func TestAnAskedQuestionIsAnsweredOnceFromTheChat(t *testing.T) {
	f := newFixture(t)
	idea := f.idea()
	_, requestID, out := f.ask(context.Background(), idea.ID)

	// A typed answer wins over the option picked before it.
	if err := f.svc.AnswerCard(context.Background(), f.chat, requestID, ports.ChatInputResponse{
		Action: ports.ChatInputActionAccept, Content: map[string]any{"question_0": "Files", "question_0_custom": "Postgres"},
	}); err != nil {
		t.Fatal(err)
	}
	got := wait(t, out)
	if got.idea.Questions[0].Answer != "Postgres" || got.idea.PendingQuestions != 0 || f.agents.sends != 0 {
		t.Fatalf("idea = %+v, sends = %d", got.idea.Questions, f.agents.sends)
	}
}

func TestADismissedCardLeavesTheQuestionPending(t *testing.T) {
	f := newFixture(t)
	idea := f.idea()
	_, requestID, out := f.ask(context.Background(), idea.ID)

	if err := f.svc.AnswerCard(context.Background(), f.chat, requestID, ports.ChatInputResponse{Action: ports.ChatInputActionCancel}); err != nil {
		t.Fatal(err)
	}
	if got := wait(t, out); got.idea.PendingQuestions != 1 {
		t.Fatalf("pending = %d", got.idea.PendingQuestions)
	}
}

func TestAnAnswerAfterTheAgentStoppedWaitingArrivesAsAMessage(t *testing.T) {
	f := newFixture(t)
	idea := f.idea()
	ctx, stop := context.WithCancel(context.Background())
	cards, requestID, out := f.ask(ctx, idea.ID)
	stop()
	<-out
	if _, ok := cards.closedWith(requestID); !ok {
		t.Fatal("the card stayed open")
	}
	question := requestID[len(ports.PlanningQuestionRequestPrefix)+len(idea.ID)+1:]
	if _, err := f.svc.AnswerQuestion(context.Background(), idea.ID, question, "SQLite", planning.Actor{}); err != nil {
		t.Fatal(err)
	}
	if f.agents.sends != 1 {
		t.Fatalf("sends = %d, want the answer messaged to the chat", f.agents.sends)
	}
}

// A stopped or finished turn must free the tool: it serves one call at a time.
func TestStoppingTheTurnEndsTheWait(t *testing.T) {
	f := newFixture(t)
	idea := f.idea()
	cards, requestID, out := f.ask(context.Background(), idea.ID)
	cards.endTurn()
	if got := wait(t, out); got.idea.PendingQuestions != 1 {
		t.Fatalf("pending = %d", got.idea.PendingQuestions)
	}
	if _, ok := cards.closedWith(requestID); !ok {
		t.Fatal("the card stayed open")
	}
}

func TestDeletingAnIdeaReleasesTheAgentWaitingOnIt(t *testing.T) {
	for name, remove := range map[string]func(*fixture, string) error{
		"the idea":    func(f *fixture, id string) error { return f.svc.DeleteIdea(context.Background(), id) },
		"its project": func(f *fixture, _ string) error { return f.svc.DeleteProject(context.Background(), "p") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			idea := f.idea()
			cards, requestID, out := f.ask(context.Background(), idea.ID)

			if err := remove(f, idea.ID); err != nil {
				t.Fatal(err)
			}
			select {
			case <-out:
			case <-time.After(5 * time.Second):
				t.Fatal("the agent is still waiting")
			}
			if answer, closed := cards.closedWith(requestID); !closed || answer != "" {
				t.Fatalf("card closed = %v with %q, want closed with no answer", closed, answer)
			}
		})
	}
}
