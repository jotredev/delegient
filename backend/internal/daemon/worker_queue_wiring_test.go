package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/sqlitetest"
)

func TestQueueProjectsTreatsAnArchivedProjectAsGone(t *testing.T) {
	store, err := sqlitetest.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	limit := 3
	if err := store.UpsertProject(ctx, domain.ProjectRecord{ID: "wq", Path: "/tmp/wq", RegisteredAt: time.Now().UTC().Truncate(time.Second), Config: domain.ProjectConfig{MaxParallelWorkers: &limit}}); err != nil {
		t.Fatal(err)
	}
	projects := queueProjects{store: store}
	cfg, ok, err := projects.ProjectConfig(ctx, "wq")
	if err != nil || !ok || cfg.MaxParallelWorkers == nil || *cfg.MaxParallelWorkers != 3 {
		t.Fatalf("active project = %+v %t %v", cfg, ok, err)
	}
	if _, err := store.ArchiveProject(ctx, "wq", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := projects.ProjectConfig(ctx, "wq"); err != nil || ok {
		t.Fatalf("archived project found = %t err=%v; want gone", ok, err)
	}
	if _, ok, _ := projects.ProjectConfig(ctx, "missing"); ok {
		t.Fatal("an unknown project was found")
	}
}
