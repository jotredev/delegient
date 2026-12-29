package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestSessionOrchestratorLinkAndOrchestratorRenamePersist(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	seedProject(t, s, "p1")

	rec := sampleRecord("p1")
	rec.Kind = domain.KindOrchestrator
	orchestrator, err := s.CreateSession(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	rec = sampleRecord("p1")
	rec.OrchestratorSessionID = orchestrator.ID
	worker, err := s.CreateSession(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	// A claimed task preparation gets the link when it becomes visible.
	rec = sampleRecord("p1")
	rec.IsTaskPreparation = true
	prepared, err := s.CreateSession(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	prepared.OrchestratorSessionID = orchestrator.ID
	if ok, err := s.PromoteTaskPreparation(ctx, prepared.ID, prepared); err != nil || !ok {
		t.Fatalf("promote = %t err=%v", ok, err)
	}
	// A later general update cannot drop the link.
	stale := worker
	stale.OrchestratorSessionID = ""
	if err := s.UpdateSession(ctx, stale); err != nil {
		t.Fatal(err)
	}

	if ok, err := s.RenameSession(ctx, orchestrator.ID, "Billing", time.Now().UTC()); err != nil || !ok {
		t.Fatalf("rename = %t err=%v", ok, err)
	}

	all, err := s.ListSessions(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	links := map[domain.SessionID]domain.SessionID{}
	for _, r := range all {
		links[r.ID] = r.OrchestratorSessionID
	}
	if links[orchestrator.ID] != "" || links[worker.ID] != orchestrator.ID || links[prepared.ID] != orchestrator.ID {
		t.Fatalf("links = %v", links)
	}
	got, _, err := s.GetSession(ctx, orchestrator.ID)
	if err != nil || got.DisplayName != "Billing" {
		t.Fatalf("orchestrator name = %q err=%v", got.DisplayName, err)
	}
}
