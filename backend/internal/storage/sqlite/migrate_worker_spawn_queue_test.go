package sqlite

import "testing"

const (
	workerSpawnQueueMigration      = 20261214151023721
	workerSpawnQueuePriorMigration = 20261213203024793
)

// TestMigrationWorkerSpawnQueue checks the queue table: a known reason only, one
// entry per project issue while entries without an issue never collide, and a
// down migration that drops it.
func TestMigrationWorkerSpawnQueue(t *testing.T) {
	db := openMigratedDatabaseCopy(t, 215)
	upTo(t, db, workerSpawnQueuePriorMigration)
	mustExec(t, db, `INSERT INTO projects (id, path, registered_at) VALUES ('wq-project', '/tmp/wq-project', CURRENT_TIMESTAMP)`)

	upTo(t, db, workerSpawnQueueMigration)
	insert := `INSERT INTO worker_spawn_queue (project_id, issue_number, request_json, reason, created_at) VALUES ('wq-project', ?, '{}', ?, '2026-12-14 09:00:00')`
	mustExec(t, db, insert, 12, "capacity")
	mustExec(t, db, insert, 0, "dependencies")
	mustExec(t, db, insert, 0, "capacity")
	if _, err := db.Exec(insert, 12, "dependencies"); err == nil {
		t.Fatal("the same issue was queued twice in one project")
	}
	if _, err := db.Exec(insert, 13, "later"); err == nil {
		t.Fatal("an unknown reason was accepted")
	}
	if _, err := db.Exec(insert, -1, "capacity"); err == nil {
		t.Fatal("a negative issue number was accepted")
	}
	var waiting string
	if err := db.QueryRow(`SELECT waiting_on_json FROM worker_spawn_queue WHERE issue_number = 12`).Scan(&waiting); err != nil || waiting != "[]" {
		t.Fatalf("waiting_on_json default = %q err=%v", waiting, err)
	}

	downTo(t, db, workerSpawnQueuePriorMigration)
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'worker_spawn_queue'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("queue table after down: count=%d err=%v", n, err)
	}
}
