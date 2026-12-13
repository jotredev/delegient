package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// roundNoticeStore also lists a worker's review runs, as the real store does,
// so a notice can name its round.
type roundNoticeStore struct{ *noticeStore }

func (s roundNoticeStore) ListReviewRunsBySession(_ context.Context, id domain.SessionID) ([]domain.ReviewRun, error) {
	var out []domain.ReviewRun
	for _, run := range s.runs {
		if run.SessionID == id {
			out = append(out, run)
		}
	}
	return out, nil
}

// taggingMessenger records the origin and review round each send carried.
type taggingMessenger struct {
	origins []string
	rounds  []int
}

func (f *taggingMessenger) Send(ctx context.Context, _ domain.SessionID, _ string) error {
	f.origins = append(f.origins, ports.MessageOriginFromContext(ctx))
	f.rounds = append(f.rounds, ports.MessageReviewRoundFromContext(ctx))
	return nil
}

// reviewRounds gives the worker two runs of one review, the first already
// told, plus a run of an earlier review: the pending notice is round 2.
func reviewRounds(base time.Time) []domain.ReviewRun {
	earlier := doneRun("run-old", domain.ReviewRunCompleted, domain.VerdictChangesRequested, "", "")
	earlier.ReviewID, earlier.CreatedAt, earlier.WorkerNotice = "rev-old", base.Add(-time.Hour), domain.ReviewWorkerNoticeSent
	first := doneRun("run-1", domain.ReviewRunCompleted, domain.VerdictChangesRequested, "", "")
	first.ReviewID, first.CreatedAt, first.WorkerNotice = "rev", base, domain.ReviewWorkerNoticeSent
	second := doneRun("run-2", domain.ReviewRunFailed, domain.VerdictNone, "", "reviewer exited before submitting a result")
	second.ReviewID, second.CreatedAt = "rev", base.Add(time.Hour)
	return []domain.ReviewRun{second, earlier, first}
}

func TestReviewDoneNoticeNamesItsReviewRound(t *testing.T) {
	st := &noticeStore{fakeStore: newFakeStore()}
	st.sessions["w-1"] = working("w-1")
	st.runs = reviewRounds(time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC))
	msg := &taggingMessenger{}
	m := New(roundNoticeStore{st}, msg)
	if err := m.DeliverReviewDoneNotices(ctx, "w-1"); err != nil {
		t.Fatal(err)
	}
	if len(msg.origins) != 1 || msg.origins[0] != string(domain.PromptOriginReviewer) || msg.rounds[0] != 2 {
		t.Fatalf("origins=%v rounds=%v, want one reviewer send for round 2", msg.origins, msg.rounds)
	}
}

func TestReviewDoneNoticeWithoutTheRunListNamesNoRound(t *testing.T) {
	st := &noticeStore{fakeStore: newFakeStore()}
	st.sessions["w-1"] = working("w-1")
	st.runs = reviewRounds(time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC))
	msg := &taggingMessenger{}
	m := New(st, msg)
	if err := m.DeliverReviewDoneNotices(ctx, "w-1"); err != nil {
		t.Fatal(err)
	}
	if len(msg.origins) != 1 || msg.origins[0] != string(domain.PromptOriginReviewer) || msg.rounds[0] != 0 {
		t.Fatalf("origins=%v rounds=%v, want one reviewer send with no round", msg.origins, msg.rounds)
	}
}

// roundChatNoticeStore is the Chat notice store with the run list.
type roundChatNoticeStore struct{ *chatNoticeStore }

func (s roundChatNoticeStore) ListReviewRunsBySession(ctx context.Context, id domain.SessionID) ([]domain.ReviewRun, error) {
	return roundNoticeStore{s.noticeStore}.ListReviewRunsBySession(ctx, id)
}

// taggingChatRelay relays like chatRelay and records the origin and round.
type taggingChatRelay struct {
	chatRelay
	origins []string
	rounds  []int
}

func (r *taggingChatRelay) Send(ctx context.Context, id domain.SessionID, msg string) error {
	r.origins = append(r.origins, ports.MessageOriginFromContext(ctx))
	r.rounds = append(r.rounds, ports.MessageReviewRoundFromContext(ctx))
	return r.chatRelay.Send(ctx, id, msg)
}

func TestReviewDoneNoticeInChatKeepsTheReviewerOriginAndRound(t *testing.T) {
	_, st, _, _ := newChatNoticeManager(t, domain.TurnStateRunning)
	st.runs = reviewRounds(time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC))
	relay := &taggingChatRelay{chatRelay: chatRelay{store: st, state: domain.TurnStateRunning}}
	m := New(roundChatNoticeStore{st}, relay)
	m.SweepReviewDoneNotices(ctx)
	if len(relay.ids) != 1 || relay.ids[0] == "" {
		t.Fatalf("relays=%v, want one relay under a client message id", relay.ids)
	}
	if relay.origins[0] != string(domain.PromptOriginReviewer) || relay.rounds[0] != 2 {
		t.Fatalf("origin=%q round=%d, want the reviewer and round 2", relay.origins[0], relay.rounds[0])
	}
}
