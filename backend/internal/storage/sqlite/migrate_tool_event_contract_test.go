package sqlite

import (
	"testing"
)

const (
	toolEventMigration      = 20261210154937411
	toolEventPriorMigration = 20261210150608333
)

// TestMigrationToolEventContract checks the table rebuild keeps every row and
// the unique key, accepts the new kinds and nullable columns, still rejects an
// unknown kind, and that the down migration maps file calls back to "tool" and
// drops the kinds the old table could not hold.
func TestMigrationToolEventContract(t *testing.T) {
	db := openMigratedDatabaseCopy(t, 215)
	upTo(t, db, toolEventPriorMigration)
	mustExec(t, db, `INSERT INTO projects (id, path, registered_at) VALUES ('te-project', '/tmp/te-project', CURRENT_TIMESTAMP)`)
	mustExec(t, db, `INSERT INTO sessions (id, project_id, num, harness, created_at, updated_at, activity_last_at) VALUES ('te-1', 'te-project', 1, 'claude-code', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	insert := `INSERT INTO session_tool_calls (session_id, tool_use_id, kind, name, mcp_server, command, started_at, file_path, response_bytes, in_subagent) VALUES ('te-1', ?, ?, ?, ?, ?, '2026-12-10 09:00:00', ?, ?, ?)`
	mustExec(t, db, insert, "c1", "command", "Bash", "", "ls", "", nil, 0)
	mustExec(t, db, insert, "m1", "mcp", "get", "figma", "", "", 12, 1)
	mustExec(t, db, insert, "f1", "tool", "Edit", "", "", "a.go", nil, 0)
	if _, err := db.Exec(insert, "x", "search", "Grep", "", "", "", nil, 0); err == nil {
		t.Fatal("search accepted before its migration")
	}

	upTo(t, db, toolEventMigration)
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM session_tool_calls WHERE source IS NULL AND status IS NULL AND harness IS NULL AND time_origin IS NULL`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("rows kept with null contract columns = %d err=%v", n, err)
	}
	var bytes, sub int
	if err := db.QueryRow(`SELECT response_bytes, in_subagent FROM session_tool_calls WHERE tool_use_id = 'm1'`).Scan(&bytes, &sub); err != nil || bytes != 12 || sub != 1 {
		t.Fatalf("mcp row = %d %d %v", bytes, sub, err)
	}
	for i, kind := range []string{"read", "edit", "search", "web", "subagent", "other"} {
		mustExec(t, db, insert, "n"+string(rune('a'+i)), kind, "T", "", "", "", nil, 0)
	}
	mustExec(t, db, `UPDATE session_tool_calls SET harness='claude-code', source='hook', status='ok', time_origin='received', tool_name='Bash' WHERE tool_use_id='c1'`)
	if _, err := db.Exec(insert, "bad", "nonsense", "T", "", "", "", nil, 0); err == nil {
		t.Fatal("an unknown kind bypassed the CHECK constraint")
	}
	if _, err := db.Exec(`UPDATE session_tool_calls SET status='bogus' WHERE tool_use_id='c1'`); err == nil {
		t.Fatal("an unknown status bypassed the CHECK constraint")
	}
	if _, err := db.Exec(insert, "c1", "command", "Bash", "", "ls", "", nil, 0); err == nil {
		t.Fatal("the (session, tool use id) key was lost")
	}

	downTo(t, db, toolEventPriorMigration)
	if err := db.QueryRow(`SELECT count(*) FROM session_tool_calls`).Scan(&n); err != nil || n != 5 {
		t.Fatalf("rows after down = %d err=%v: search, web, subagent and other are dropped; read and edit become tool", n, err)
	}
	var kind string
	if err := db.QueryRow(`SELECT kind FROM session_tool_calls WHERE tool_use_id = 'f1'`).Scan(&kind); err != nil || kind != "tool" {
		t.Fatalf("file call kind after down = %q %v", kind, err)
	}
}
