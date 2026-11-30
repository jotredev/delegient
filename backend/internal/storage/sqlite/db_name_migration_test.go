package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestOpenMigratesLegacyDatabaseName(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertProject(context.Background(), domain.ProjectRecord{ID: "preserved", Path: "/repo"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "delegient.db"), filepath.Join(dir, "ao.db")); err != nil {
		t.Fatal(err)
	}

	store, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if _, err := os.Stat(filepath.Join(dir, "ao.db")); !os.IsNotExist(err) {
		t.Fatalf("legacy database still exists, stat error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "delegient.db")); err != nil {
		t.Fatalf("renamed database does not exist: %v", err)
	}
	if project, ok, err := store.GetProject(context.Background(), "preserved"); err != nil || !ok || project.Path != "/repo" {
		t.Fatalf("project after migration = %+v, ok=%v, err=%v", project, ok, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = Open(dir)
	if err != nil {
		t.Fatalf("second open was not idempotent: %v", err)
	}
	_ = store.Close()
}

func TestMigrateLegacyDatabaseNameRenamesSidecars(t *testing.T) {
	dir := t.TempDir()
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.WriteFile(filepath.Join(dir, "ao.db"+suffix), []byte("data"+suffix), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrateLegacyDatabaseName(dir); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		got, err := os.ReadFile(filepath.Join(dir, "delegient.db"+suffix))
		if err != nil || string(got) != "data"+suffix {
			t.Fatalf("migrated %q = %q, err=%v", suffix, got, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "ao.db"+suffix)); !os.IsNotExist(err) {
			t.Fatalf("legacy %q still exists, stat error=%v", suffix, err)
		}
	}
	if err := migrateLegacyDatabaseName(dir); err != nil {
		t.Fatalf("second migration was not idempotent: %v", err)
	}
}
