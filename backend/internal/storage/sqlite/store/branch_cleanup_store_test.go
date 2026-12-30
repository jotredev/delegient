package store_test

import (
	"context"
	"testing"
	"time"
)

func TestBranchCleanupProgress(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	const url = "https://github.com/o/r/pull/1"
	check := func(wantDone, wantNotified bool) {
		t.Helper()
		done, notified, err := s.GetBranchCleanup(ctx, url)
		if err != nil || done != wantDone || notified != wantNotified {
			t.Fatalf("done = %v, notified = %v, err = %v", done, notified, err)
		}
	}
	check(false, false)
	if err := s.SaveBranchCleanup(ctx, url, false, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	check(false, true)
	if err := s.SaveBranchCleanup(ctx, url, true, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	check(true, true)
}
