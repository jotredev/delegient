package sqlite

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

const walSizeLimit = 32 << 20

// plainDSN opens delegient.db without AO's pragmas, so no limit is set on the
// connection and its commits leave the -wal file at whatever size it reached.
func plainDSN(dataDir string) string {
	return databaseURI(dataDir) + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
}

func TestPragmasSetJournalSizeLimit(t *testing.T) {
	db, err := sql.Open("sqlite", databaseURI(t.TempDir())+pragmas)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer func() { _ = db.Close() }()
	var limit int64
	if err := db.QueryRow(`PRAGMA journal_size_limit`).Scan(&limit); err != nil {
		t.Fatalf("read journal_size_limit: %v", err)
	}
	if limit != walSizeLimit {
		t.Fatalf("journal_size_limit = %d, want %d", limit, walSizeLimit)
	}
}

// A burst that grows the -wal file past the cap (a large migration, or a reader
// holding back the checkpoint) must not leave it at that size for the life of
// the daemon: the writer Open returns cuts it back at the next WAL reset.
func TestOpenWriterTrimsAnInflatedWALAtTheNextReset(t *testing.T) {
	dir := t.TempDir()
	store := openAfterTimestampRepair(t, dir)

	// Inflate the log from a connection that has no limit. It checkpoints the
	// log into the database right after the commit, so the writer is free to
	// reset it on its next transaction.
	burst, err := sql.Open("sqlite", plainDSN(dir))
	if err != nil {
		t.Fatalf("open burst connection: %v", err)
	}
	burst.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = burst.Close() })
	if _, err := burst.Exec(`CREATE TABLE wal_burst (payload BLOB)`); err != nil {
		t.Fatalf("create burst table: %v", err)
	}
	if _, err := burst.Exec(`INSERT INTO wal_burst VALUES (zeroblob(?))`, walSizeLimit+(2<<20)); err != nil {
		t.Fatalf("write burst: %v", err)
	}
	wal := filepath.Join(dir, "delegient.db-wal")
	grown, err := os.Stat(wal)
	if err != nil {
		t.Fatalf("stat wal: %v", err)
	}
	if grown.Size() <= walSizeLimit {
		t.Fatalf("setup left the -wal file at %d bytes; it must exceed the %d byte cap", grown.Size(), walSizeLimit)
	}

	if err := store.UpsertProject(context.Background(), domain.ProjectRecord{ID: "after-burst", Path: filepath.Join(dir, "repo")}); err != nil {
		t.Fatalf("write after burst: %v", err)
	}
	trimmed, err := os.Stat(wal)
	if err != nil {
		t.Fatalf("stat wal after write: %v", err)
	}
	if trimmed.Size() > walSizeLimit {
		t.Fatalf("-wal file is %d bytes after the next reset, want at most %d", trimmed.Size(), walSizeLimit)
	}
}

// openAfterTimestampRepair opens the store and waits for the repair Open leaves
// running. It reads through the reader pool, and SQLite cannot reset the log
// while a read is in progress, so a WAL test has to start after it.
func openAfterTimestampRepair(t *testing.T, dir string) *Store {
	t.Helper()
	done := make(chan struct{})
	store, err := openWithTimestampOptions(dir, timestampOpenOptions{fenceBudget: timestampFenceTimeout, repairDone: done})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	<-done
	return store
}

// In real use a read can be in progress during a burst. That only delays the
// trim: once the read ends, the next commit checkpoints the log and the one
// after it resets it.
func TestOpenWriterTrimsAnInflatedWALAfterAReaderLetsGo(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store := openAfterTimestampRepair(t, dir)

	burst, err := sql.Open("sqlite", plainDSN(dir))
	if err != nil {
		t.Fatalf("open burst connection: %v", err)
	}
	t.Cleanup(func() { _ = burst.Close() })
	if _, err := burst.Exec(`CREATE TABLE wal_burst (payload BLOB)`); err != nil {
		t.Fatalf("create burst table: %v", err)
	}
	reader, err := burst.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatalf("begin read: %v", err)
	}
	defer func() { _ = reader.Rollback() }()
	var rows int
	if err := reader.QueryRow(`SELECT count(*) FROM wal_burst`).Scan(&rows); err != nil {
		t.Fatalf("read: %v", err)
	}
	if _, err := burst.Exec(`INSERT INTO wal_burst VALUES (zeroblob(?))`, walSizeLimit+(2<<20)); err != nil {
		t.Fatalf("write burst: %v", err)
	}

	write := func(id string) int64 {
		t.Helper()
		if err := store.UpsertProject(ctx, domain.ProjectRecord{ID: id, Path: filepath.Join(dir, id)}); err != nil {
			t.Fatalf("write %s: %v", id, err)
		}
		info, err := os.Stat(filepath.Join(dir, "delegient.db-wal"))
		if err != nil {
			t.Fatalf("stat wal: %v", err)
		}
		return info.Size()
	}
	if size := write("while-reading"); size <= walSizeLimit {
		t.Fatalf("-wal file is %d bytes while a read holds it, want more than %d", size, walSizeLimit)
	}
	if err := reader.Rollback(); err != nil {
		t.Fatalf("end read: %v", err)
	}
	write("checkpoints")
	if size := write("resets"); size > walSizeLimit {
		t.Fatalf("-wal file is %d bytes after the read ended, want at most %d", size, walSizeLimit)
	}
}
