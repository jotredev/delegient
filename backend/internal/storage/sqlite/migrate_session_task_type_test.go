package sqlite

import "testing"

const (
	sessionTaskTypeMigration      = 20261215181255831
	sessionTaskTypePriorMigration = 20261215132717387
)

// TestMigrationSessionTaskType checks the nullable task_type column: only the
// six known types or NULL are accepted, and a down migration drops it.
func TestMigrationSessionTaskType(t *testing.T) {
	db := openMigratedDatabaseCopy(t, 215)
	upTo(t, db, sessionTaskTypePriorMigration)
	upTo(t, db, sessionTaskTypeMigration)

	column := func() int {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('sessions') WHERE name = 'task_type'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if column() != 1 {
		t.Fatal("sessions.task_type missing after up")
	}
	mustExec(t, db, `INSERT INTO projects (id, path, registered_at) VALUES ('tt-project', '/tmp/tt-project', CURRENT_TIMESTAMP)`)
	insert := `INSERT INTO sessions (id, project_id, num, kind, harness, activity_state, activity_last_at, created_at, updated_at, task_type) VALUES (?, 'tt-project', ?, 'worker', 'claude-code', 'idle', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, ?)`
	mustExec(t, db, insert, "tt-1", 1, nil)
	for i, v := range []string{"feat", "fix", "refactor", "docs", "chore", "test"} {
		mustExec(t, db, insert, "tt-ok-"+v, 10+i, v)
	}
	if _, err := db.Exec(insert, "tt-bad", 99, "bug"); err == nil {
		t.Fatal("an unknown task type was accepted")
	}

	downTo(t, db, sessionTaskTypePriorMigration)
	if column() != 0 {
		t.Fatal("sessions.task_type still present after down")
	}
}
