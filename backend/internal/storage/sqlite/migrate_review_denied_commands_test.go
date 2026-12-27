package sqlite

import "testing"

func TestMigrationReviewDeniedCommandsKeepsExistingRuns(t *testing.T) {
	db := openMigratedDatabaseCopyNoForeignKeys(t, 20261216203033574)
	if _, err := db.Exec(
		`INSERT INTO review_run (id, review_id, session_id, harness, pr_url, target_sha, status, verdict, body, created_at)
		 VALUES ('old', 'rev-1', 's1', 'claude-code', '', 'sha', 'failed', '', 'kept', '2026-06-01T00:00:00Z')`,
	); err != nil {
		t.Fatal(err)
	}
	upTo(t, db, 20261227220006042)

	var body, labels string
	var count int
	if err := db.QueryRow(`SELECT body, denied_command_count, denied_commands FROM review_run WHERE id = 'old'`).Scan(&body, &count, &labels); err != nil {
		t.Fatal(err)
	}
	if body != "kept" || count != 0 || labels != "[]" {
		t.Fatalf("body=%q count=%d labels=%q", body, count, labels)
	}

	downTo(t, db, 20261216203033574)
	if err := db.QueryRow(`SELECT body FROM review_run WHERE id = 'old'`).Scan(&body); err != nil || body != "kept" {
		t.Fatalf("after down: body=%q err=%v", body, err)
	}
}
