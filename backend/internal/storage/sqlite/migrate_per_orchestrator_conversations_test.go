package sqlite

import (
	"testing"
	"time"
)

// The one project conversation an existing database holds stays with the
// orchestrator that owns it, and another orchestrator of the project can then
// open its own, but never a second one for the same session.
func TestPerOrchestratorConversationsKeepExistingOwner(t *testing.T) {
	db := openMigratedDatabaseCopyNoForeignKeys(t, 20261227220006042)
	now := time.Date(2026, time.December, 28, 12, 0, 0, 0, time.UTC)

	mustExec(t, db, `
INSERT INTO projects (id, path, display_name, registered_at) VALUES ('proj', '/tmp/proj', 'Proj', ?);
INSERT INTO conversations (
    id, scope, project_id, current_session_id, latest_sequence, active_branch_id, created_at, updated_at
) VALUES ('existing', 'project', 'proj', 'owner', 4, 'existing:root', ?, ?);`,
		now, now, now)

	upTo(t, db, 20261229024628144)

	var owner string
	var sequence int
	if err := db.QueryRow(`SELECT current_session_id, latest_sequence FROM conversations WHERE id = 'existing'`).
		Scan(&owner, &sequence); err != nil {
		t.Fatalf("read existing conversation: %v", err)
	}
	if owner != "owner" || sequence != 4 {
		t.Fatalf("existing conversation = owner %q sequence %d, want owner at 4", owner, sequence)
	}
	insert := `INSERT INTO conversations (
    id, scope, project_id, current_session_id, active_branch_id, created_at, updated_at
) VALUES (?, 'project', 'proj', ?, '', ?, ?)`
	mustExec(t, db, insert, "second", "other", now, now)
	if _, err := db.Exec(insert, "duplicate", "owner", now, now); err == nil {
		t.Fatal("one session got two project conversations")
	}
}
