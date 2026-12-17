package store_test

import (
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

func TestReaderPoolStaysAtTwoWithSearchIndex(t *testing.T) {
	s := newTestStore(t)
	if err := s.SessionSearchUnavailable(); err != nil {
		t.Fatalf("search unavailable: %v", err)
	}
	if got := s.ReaderMaxOpenForTest(); got != 2 {
		t.Fatalf("reader pool max open connections = %d, want 2", got)
	}
}

// Without the search index, chat search shares the app readers, so they get
// the room they had before.
func TestReaderPoolWidensWhenSearchIndexIsOff(t *testing.T) {
	t.Setenv("DELEGIENT_SESSION_SEARCH", "off")
	s, err := sqlite.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if s.SessionSearchUnavailable() == nil {
		t.Fatal("search index should be off")
	}
	if got := s.ReaderMaxOpenForTest(); got != 8 {
		t.Fatalf("reader pool max open connections = %d, want 8", got)
	}
}
