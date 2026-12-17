package sqlite

import "testing"

func TestReaderPoolHoldsTwoConnections(t *testing.T) {
	readDB, err := openTimestampReaders("ao-sqlite", databaseURI(t.TempDir())+readOnlyPragmas)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = readDB.Close() })
	if got := readDB.Stats().MaxOpenConnections; got != 2 {
		t.Fatalf("reader pool max open connections = %d, want 2", got)
	}
}
