package domain

import (
	"testing"
	"time"
)

func placeSession(kind SessionKind, status SessionStatus) Session {
	return Session{SessionRecord: SessionRecord{Kind: kind}, Status: status}
}

func TestOccupiesWorkerPlace(t *testing.T) {
	asleep := time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)
	hibernated := placeSession(KindWorker, StatusIdle)
	hibernated.HibernatedAt = &asleep
	closed := placeSession(KindWorker, StatusWorking)
	closed.IsTerminated = true
	preparing := placeSession(KindWorker, StatusWorking)
	preparing.IsTaskPreparation = true

	for _, tc := range []struct {
		name string
		s    Session
		want bool
	}{
		{"working worker", placeSession(KindWorker, StatusWorking), true},
		{"worker waiting on its PR", placeSession(KindWorker, StatusPROpen), true},
		{"worker asked for changes", placeSession(KindWorker, StatusChangesRequested), true},
		{"hibernated worker", hibernated, true},
		{"orchestrator", placeSession(KindOrchestrator, StatusWorking), false},
		{"terminated status", placeSession(KindWorker, StatusTerminated), false},
		{"closed worker", closed, false},
		{"merged worker", placeSession(KindWorker, StatusMerged), false},
		{"hidden task preparation row", preparing, false},
	} {
		if got := OccupiesWorkerPlace(tc.s); got != tc.want {
			t.Errorf("%s: OccupiesWorkerPlace = %t; want %t", tc.name, got, tc.want)
		}
	}
}
