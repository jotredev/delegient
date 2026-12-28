package store

import (
	"testing"
	"time"
)

// The reviewer's answer waits for this call, so it must not wait for a writer.
func TestQueueReviewDenialDoesNotWaitForTheWriter(t *testing.T) {
	s := &Store{writeMu: newContextMutex(), denials: &reviewDenials{}}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	done := make(chan struct{})
	go func() { s.QueueReviewDenial("rev-1", "", "git push"); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("queueing a denial waited for the write lock")
	}
}
