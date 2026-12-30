package sqlite

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
)

// planningSnapshot is every row and schema object the sessions change must keep.
func planningSnapshot(t *testing.T, db *sql.DB) string {
	t.Helper()
	var out strings.Builder
	for _, query := range []string{
		`SELECT * FROM sessions ORDER BY id`,
		`SELECT * FROM conversations ORDER BY id`,
		`SELECT type, name, sql FROM sqlite_master WHERE tbl_name IN ('sessions', 'conversations') AND type IN ('trigger', 'index') ORDER BY name`,
	} {
		dumpRows(t, db, query, &out)
	}
	return out.String()
}

func dumpRows(t *testing.T, db *sql.DB, query string, out *strings.Builder) {
	t.Helper()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	values := make([]any, len(cols))
	refs := make([]any, len(cols))
	for i := range values {
		refs[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(refs...); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintln(out, values...)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

// Widening the session kinds keeps every session, conversation, trigger and
// index of a populated database.
func TestMigratePlanningKeepsSessionsConversationsAndTriggers(t *testing.T) {
	const after = 20261230045156774
	db := openMigratedDatabaseCopyAt(t, t.TempDir(), after-1, pragmas)
	for _, query := range []string{
		`INSERT INTO projects (id, path, registered_at) VALUES ('p', '/tmp/p', CURRENT_TIMESTAMP)`,
		`INSERT INTO sessions (id, project_id, num, kind, activity_last_at, created_at, updated_at) VALUES
		 ('p-1', 'p', 1, 'orchestrator', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
		 ('p-2', 'p', 2, 'worker', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		`INSERT INTO conversations (id, scope, project_id, session_id, current_session_id, created_at, updated_at) VALUES
		 ('c-1', 'session', 'p', 'p-2', 'p-2', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	before := planningSnapshot(t, db)
	upTo(t, db, after)
	if got := planningSnapshot(t, db); got != before {
		t.Fatalf("migration changed sessions or conversations:\n--- before\n%s\n--- after\n%s", before, got)
	}
	insert := `INSERT INTO sessions (id, project_id, num, kind, activity_last_at, created_at, updated_at) VALUES
		 (?, 'p', ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`
	if _, err := db.Exec(insert, "p-3", 3, "planner"); err != nil {
		t.Fatalf("insert planner: %v", err)
	}
	if _, err := db.Exec(insert, "p-4", 4, "other"); err == nil {
		t.Fatal("the kind check no longer rejects unknown kinds")
	}
	var check string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&check); err != nil || check != "ok" {
		t.Fatalf("integrity check = %q, %v", check, err)
	}
}
