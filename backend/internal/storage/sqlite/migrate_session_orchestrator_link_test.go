package sqlite

import (
	"database/sql"
	"testing"

	"github.com/pressly/goose/v3"
)

// Upgrading links the workers a workflow plan already records to that plan's
// orchestrator, leaves every other session unlinked, and rolls back cleanly.
func TestMigrateSessionOrchestratorLinkBackfillsFromPlanNodes(t *testing.T) {
	const before, after = 20261227220006042, 20261229024642690
	db := openMigratedDatabaseCopyAt(t, t.TempDir(), before, pragmas)
	for _, query := range []string{
		`INSERT INTO projects (id, path, registered_at) VALUES ('p', '/tmp/p', CURRENT_TIMESTAMP)`,
		`INSERT INTO sessions (id, project_id, num, kind, activity_last_at, created_at, updated_at) VALUES
		 ('p-1', 'p', 1, 'orchestrator', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
		 ('p-2', 'p', 2, 'worker', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
		 ('p-3', 'p', 3, 'worker', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
		 ('p-4', 'p', 4, 'worker', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		`INSERT INTO workflow_plans (id, project_id, orchestrator_session_id, issue_number, created_at, updated_at) VALUES
		 ('plan', 'p', 'p-1', 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
		 ('orphan', 'p', NULL, 2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		`INSERT INTO workflow_nodes (id, plan_id, sub_issue_number, worker_session_id, created_at, updated_at) VALUES
		 ('n1', 'plan', 10, 'p-2', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
		 ('n2', 'orphan', 11, 'p-3', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	gooseMu.Lock()
	defer gooseMu.Unlock()
	goose.SetBaseFS(migrationsFS)
	defer goose.SetBaseFS(nil)
	if err := goose.UpTo(db, "migrations", after); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	for id, want := range map[string]string{"p-1": "", "p-2": "p-1", "p-3": "", "p-4": ""} {
		var got sql.NullString
		if err := db.QueryRow(`SELECT orchestrator_session_id FROM sessions WHERE id = ?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got.String != want || got.Valid != (want != "") {
			t.Errorf("%s orchestrator = %v, want %q", id, got, want)
		}
	}
	if err := goose.DownTo(db, "migrations", before); err != nil {
		t.Fatalf("migrate down: %v", err)
	}
	if _, err := db.Exec(`SELECT orchestrator_session_id FROM sessions`); err == nil {
		t.Fatal("orchestrator_session_id survived the rollback")
	}
	if err := goose.UpTo(db, "migrations", after); err != nil {
		t.Fatalf("migrate up again: %v", err)
	}
}

// Re-pointing a worker at another orchestrator emits a session update, so the app
// regroups it under its new orchestrator without waiting for an unrelated change.
func TestSessionOrchestratorLinkChangeEmitsAnUpdate(t *testing.T) {
	db := openMigratedDatabaseCopyAt(t, t.TempDir(), 20261229033157021, pragmas)
	for _, query := range []string{
		`INSERT INTO projects (id, path, registered_at) VALUES ('p', '/tmp/p', CURRENT_TIMESTAMP)`,
		`INSERT INTO sessions (id, project_id, num, kind, activity_last_at, created_at, updated_at) VALUES
		 ('p-1', 'p', 1, 'orchestrator', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
		 ('p-2', 'p', 2, 'orchestrator', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
		 ('p-3', 'p', 3, 'worker', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		`UPDATE sessions SET orchestrator_session_id = 'p-1' WHERE id = 'p-3'`,
		`DELETE FROM change_log`,
		`UPDATE sessions SET orchestrator_session_id = 'p-2' WHERE id = 'p-3'`,
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM change_log WHERE session_id = 'p-3' AND event_type = 'session_updated'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("session_updated events = %d, want 1", n)
	}
}
