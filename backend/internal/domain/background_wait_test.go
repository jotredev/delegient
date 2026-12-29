package domain

import (
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/pkg/contract"
)

func TestWaitingOnBackgroundTask(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	rec := func(mod func(*SessionRecord)) SessionRecord {
		since := now.Add(-time.Hour)
		r := SessionRecord{Kind: KindWorker, Activity: Activity{State: ActivityIdle}, BackgroundTaskSince: &since}
		if mod != nil {
			mod(&r)
		}
		return r
	}
	at := func(d time.Duration) func(*SessionRecord) {
		return func(r *SessionRecord) { since := now.Add(-d); r.BackgroundTaskSince = &since }
	}
	cases := []struct {
		name string
		rec  SessionRecord
		want bool
	}{
		{"idle with a running task", rec(nil), true},
		{"just under the limit", rec(at(BackgroundTaskLimit - time.Second)), true},
		{"at the limit", rec(at(BackgroundTaskLimit)), false},
		{"no task", rec(func(r *SessionRecord) { r.BackgroundTaskSince = nil }), false},
		{"still working", rec(func(r *SessionRecord) { r.Activity.State = ActivityActive }), false},
		{"asking the person", rec(func(r *SessionRecord) { r.Activity.State = ActivityWaitingInput }), false},
		{"terminated", rec(func(r *SessionRecord) { r.IsTerminated = true }), false},
		{"orchestrator", rec(func(r *SessionRecord) { r.Kind = KindOrchestrator }), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.rec.WaitingOnBackgroundTask(now); got != tc.want {
				t.Fatalf("waiting = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIdleSinceCountsFromTheEndOfTheBackgroundWait(t *testing.T) {
	last := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	ended := last.Add(time.Hour)
	r := SessionRecord{Activity: Activity{LastActivityAt: last}}
	if got := r.IdleSince(ended.Add(2 * time.Minute)); !got.Equal(last) {
		t.Fatalf("idle since = %v, want %v", got, last)
	}
	r.BackgroundTaskEndedAt = &ended
	if got := r.IdleSince(ended.Add(2 * time.Minute)); !got.Equal(ended) {
		t.Fatalf("idle since = %v, want %v", got, ended)
	}
	r.Activity.LastActivityAt = ended.Add(time.Minute)
	if got := r.IdleSince(ended.Add(2 * time.Minute)); !got.Equal(r.Activity.LastActivityAt) {
		t.Fatalf("idle since = %v, want the later activity", got)
	}
}

// The monitor may not have written the end of an expired wait yet.
func TestIdleSinceCountsFromTheExpiryOfAPendingWait(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	since := now.Add(-BackgroundTaskLimit - time.Second)
	r := SessionRecord{Activity: Activity{LastActivityAt: now.Add(-3 * time.Hour)}, BackgroundTaskSince: &since}
	if got, want := r.IdleSince(now), since.Add(BackgroundTaskLimit); !got.Equal(want) {
		t.Fatalf("idle since = %v, want the expiry %v", got, want)
	}
}

func TestDeriveNodeStateWithABackgroundTask(t *testing.T) {
	const branch = "feat/19"
	s := wfSession(StatusChangesRequested, ActivityIdle)
	s.DisplayStatus = contract.DisplayBackgroundTask
	facts := NodeFacts{Session: s, IssueBranch: branch, ChangesRequested: true,
		PRs: []PRFacts{{TargetBranch: branch, CI: CIPassing}}}
	if got := DeriveNodeState(facts); got != NodeFixing {
		t.Fatalf("state = %q, want %q: the worker is busy with the requested changes", got, NodeFixing)
	}
}
