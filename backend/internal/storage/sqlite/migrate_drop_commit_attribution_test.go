package sqlite

import (
	"database/sql"
	"testing"
)

const (
	dropCommitAttributionMigration      = 20261215132717387
	dropCommitAttributionPriorMigration = 20261214151023721
)

func columnExists(t *testing.T, db *sql.DB, table, column string) bool {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info(?) WHERE name = ?`, table, column).Scan(&n); err != nil {
		t.Fatalf("table_info %s: %v", table, err)
	}
	return n > 0
}

func tableExists(t *testing.T, db *sql.DB, table string) bool {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n); err != nil {
		t.Fatalf("lookup %s: %v", table, err)
	}
	return n > 0
}

// TestMigrateDropsCommitAttribution checks the attribution setting and the
// per-session table are gone after the migration, and that a down migration
// restores them so the migration can be applied again.
func TestMigrateDropsCommitAttribution(t *testing.T) {
	db := openMigratedDatabaseCopy(t, 215)
	upTo(t, db, dropCommitAttributionPriorMigration)
	if !columnExists(t, db, "app_settings", "commit_attribution") || !tableExists(t, db, "session_commit_attribution") {
		t.Fatal("attribution storage is missing before the migration")
	}

	upTo(t, db, dropCommitAttributionMigration)
	if columnExists(t, db, "app_settings", "commit_attribution") {
		t.Fatal("app_settings.commit_attribution survived the migration")
	}
	if tableExists(t, db, "session_commit_attribution") {
		t.Fatal("session_commit_attribution survived the migration")
	}

	downTo(t, db, dropCommitAttributionPriorMigration)
	if !columnExists(t, db, "app_settings", "commit_attribution") {
		t.Fatal("down migration did not restore app_settings.commit_attribution")
	}
	if !columnExists(t, db, "session_commit_attribution", "co_author") || !columnExists(t, db, "session_commit_attribution", "pr_footer") {
		t.Fatal("down migration did not restore session_commit_attribution")
	}

	upTo(t, db, dropCommitAttributionMigration)
	if tableExists(t, db, "session_commit_attribution") {
		t.Fatal("session_commit_attribution survived the second up migration")
	}
}
