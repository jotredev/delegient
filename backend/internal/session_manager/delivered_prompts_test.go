package sessionmanager

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// promptLogStore is a Store that keeps only the delivered prompt log and a few
// sessions to look up.
type promptLogStore struct {
	Store
	sessions map[domain.SessionID]domain.SessionRecord
	prompts  []domain.DeliveredPrompt
}

func (s *promptLogStore) GetSession(_ context.Context, id domain.SessionID) (domain.SessionRecord, bool, error) {
	rec, ok := s.sessions[id]
	return rec, ok, nil
}

func (s *promptLogStore) RecordDeliveredPrompt(_ context.Context, p domain.DeliveredPrompt) error {
	s.prompts = append(s.prompts, p)
	return nil
}

func promptLogManager(store *promptLogStore) *Manager {
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	return &Manager{store: store, clock: func() time.Time { return at }}
}

func TestRecordSpawnPromptsLogsSystemAndTaskWithOrigin(t *testing.T) {
	store := &promptLogStore{sessions: map[domain.SessionID]domain.SessionRecord{
		"orch": {ID: "orch", Kind: domain.KindOrchestrator},
		"work": {ID: "work", Kind: domain.KindWorker},
	}}
	m := promptLogManager(store)
	ctx := context.Background()

	m.recordSpawnPrompts(ctx, "w1", ports.SpawnConfig{ParentSessionID: "orch"}, "do #41", "rules")
	m.recordSpawnPrompts(ctx, "w2", ports.SpawnConfig{}, "from the person", "rules")
	m.recordSpawnPrompts(ctx, "w3", ports.SpawnConfig{ParentSessionID: "work"}, "from a worker", "rules")
	m.recordSpawnPrompts(ctx, "w4", ports.SpawnConfig{}, "  ", "rules")

	want := []struct {
		session string
		role    domain.DeliveredPromptRole
		origin  domain.DeliveredPromptOrigin
		text    string
	}{
		{"w1", domain.PromptRoleSystem, domain.PromptOriginDelegient, "rules"},
		{"w1", domain.PromptRoleTask, domain.PromptOriginOrchestrator, "do #41"},
		{"w2", domain.PromptRoleSystem, domain.PromptOriginDelegient, "rules"},
		{"w2", domain.PromptRoleTask, domain.PromptOriginPerson, "from the person"},
		{"w3", domain.PromptRoleSystem, domain.PromptOriginDelegient, "rules"},
		{"w3", domain.PromptRoleTask, domain.PromptOriginAutomation, "from a worker"},
		{"w4", domain.PromptRoleSystem, domain.PromptOriginDelegient, "rules"},
	}
	if len(store.prompts) != len(want) {
		t.Fatalf("recorded %d prompts, want %d: %+v", len(store.prompts), len(want), store.prompts)
	}
	for i, w := range want {
		got := store.prompts[i]
		if string(got.SessionID) != w.session || got.Role != w.role || got.Origin != w.origin || got.Text != w.text {
			t.Fatalf("prompt %d = %+v, want %+v", i, got, w)
		}
	}
}

func TestCorrectionOriginOnlyFromKnownFacts(t *testing.T) {
	store := &promptLogStore{sessions: map[domain.SessionID]domain.SessionRecord{
		"orch": {ID: "orch", Kind: domain.KindOrchestrator},
		"work": {ID: "work", Kind: domain.KindWorker},
	}}
	m := promptLogManager(store)
	ctx := context.Background()
	cases := []struct {
		name string
		ctx  context.Context
		opts ports.MessageDeliveryOptions
		want domain.DeliveredPromptOrigin
	}{
		{"person", ctx, ports.MessageDeliveryOptions{AuthoredByUser: true}, domain.PromptOriginPerson},
		{"orchestrator sender", ctx, ports.MessageDeliveryOptions{SenderSessionID: "orch"}, domain.PromptOriginOrchestrator},
		{"worker sender is not guessed", ctx, ports.MessageDeliveryOptions{SenderSessionID: "work"}, domain.PromptOriginUnknown},
		{"nothing known", ctx, ports.MessageDeliveryOptions{}, domain.PromptOriginUnknown},
		{"context origin wins", ports.WithMessageOrigin(ctx, "reviewer"), ports.MessageDeliveryOptions{}, domain.PromptOriginReviewer},
		{"bad context origin ignored", ports.WithMessageOrigin(ctx, "alien"), ports.MessageDeliveryOptions{}, domain.PromptOriginUnknown},
	}
	for _, c := range cases {
		if got := m.correctionOrigin(c.ctx, c.opts); got != c.want {
			t.Errorf("%s: origin = %q, want %q", c.name, got, c.want)
		}
	}
}
