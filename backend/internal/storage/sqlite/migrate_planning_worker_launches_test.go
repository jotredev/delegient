package sqlite

import (
	"testing"

	"github.com/pressly/goose/v3"
)

// Launches recorded before workers could take an idea keep their orchestrator.
func TestPlanningWorkerLaunchesKeepsEarlierLaunches(t *testing.T) {
	db := openMigratedDatabaseCopy(t, 20270101193003524)
	mustExec(t, db, `PRAGMA foreign_keys = OFF`)
	mustExec(t, db, `INSERT INTO planning_idea_launches (id, idea_id, orchestrator_session_id, request_id, created_at)
		VALUES ('l1', 'a', 'p-1', 'r1', '2026-12-29'), ('l2', 'b', 'p-1', 'r1', '2026-12-29')`)
	gooseMu.Lock()
	defer gooseMu.Unlock()
	goose.SetBaseFS(migrationsFS)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(db, "migrations"); err != nil {
		t.Fatal(err)
	}
	var kept int
	if err := db.QueryRow(`SELECT COUNT(*) FROM planning_idea_launches WHERE target = 'orchestrator' AND orchestrator_session_id = 'p-1'`).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if kept != 2 {
		t.Fatalf("kept = %d, want 2", kept)
	}
}
