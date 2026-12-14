package sqlite

import (
	"database/sql"
	"testing"
)

const (
	reviewRoundMigration      = 20261213203024793
	reviewRoundPriorMigration = 20261210154937411
)

// TestMigrationDeliveredPromptReviewRound checks that prompts stored before the
// migration keep no round, that only a reviewer's correction takes one, that a
// round below 1 is refused, and that the down migration keeps every prompt.
func TestMigrationDeliveredPromptReviewRound(t *testing.T) {
	db := openMigratedDatabaseCopy(t, 215)
	upTo(t, db, reviewRoundPriorMigration)
	mustExec(t, db, `INSERT INTO projects (id, path, registered_at) VALUES ('rr-project', '/tmp/rr-project', CURRENT_TIMESTAMP)`)
	mustExec(t, db, `INSERT INTO sessions (id, project_id, num, harness, created_at, updated_at, activity_last_at) VALUES ('rr-1', 'rr-project', 1, 'codex', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	mustExec(t, db, `INSERT INTO session_delivered_prompts (session_id, role, origin, text, created_at) VALUES ('rr-1', 'correction', 'reviewer', 'older fix', '2026-12-10 09:00:00')`)

	upTo(t, db, reviewRoundMigration)
	var old sql.NullInt64
	if err := db.QueryRow(`SELECT review_round FROM session_delivered_prompts WHERE text = 'older fix'`).Scan(&old); err != nil || old.Valid {
		t.Fatalf("a prompt stored before the migration has round %v (err %v); it must stay NULL", old, err)
	}
	insert := `INSERT INTO session_delivered_prompts (session_id, role, origin, text, created_at, review_round) VALUES ('rr-1', 'correction', ?, ?, '2026-12-13 09:00:00', ?)`
	mustExec(t, db, insert, "reviewer", "round two", 2)
	mustExec(t, db, insert, "orchestrator", "no round", nil)
	for _, bad := range []struct {
		origin string
		round  int
	}{{"orchestrator", 1}, {"person", 2}, {"", 1}, {"reviewer", 0}} {
		if _, err := db.Exec(insert, bad.origin, "bad", bad.round); err == nil {
			t.Fatalf("round %d accepted for origin %q", bad.round, bad.origin)
		}
	}

	downTo(t, db, reviewRoundPriorMigration)
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM session_delivered_prompts`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("prompts after down = %d err=%v", n, err)
	}
}
