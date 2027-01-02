package domain

import (
	"testing"
	"time"
)

func TestDerivePlanningIdeaStatus(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	stale := now.Add(-PlanningIdeaPausedAfter)
	base := PlanningIdeaFacts{LastActivity: now, Now: now}
	with := func(edit func(*PlanningIdeaFacts)) PlanningIdeaFacts {
		f := base
		edit(&f)
		return f
	}
	// Every fact at once, so each row below proves which one wins.
	all := PlanningIdeaFacts{
		DoneByPerson: true, HasLaunch: true, SessionLive: true,
		PendingQuestions: 1, Complete: true, LastActivity: stale, Now: now,
	}
	cases := []struct {
		name  string
		facts PlanningIdeaFacts
		want  PlanningIdeaStatus
	}{
		{"done beats everything", all, PlanningIdeaDone},
		{"integrated launch is done", with(func(f *PlanningIdeaFacts) { f.HasLaunch, f.LaunchIntegrated = true, true }), PlanningIdeaDone},
		{"completed issue is done", with(func(f *PlanningIdeaFacts) { f.IssueCompleted = true }), PlanningIdeaDone},
		{"running beats a question", with(func(f *PlanningIdeaFacts) { f.HasLaunch, f.SessionLive, f.PendingQuestions = true, true, 1 }), PlanningIdeaRunning},
		{"queued beats a question", with(func(f *PlanningIdeaFacts) { f.HasLaunch, f.LaunchQueued, f.PendingQuestions = true, true, 1 }), PlanningIdeaQueued},
		{"ended orchestrator falls back", with(func(f *PlanningIdeaFacts) { f.HasLaunch = true }), PlanningIdeaNew},
		{"question beats ready", with(func(f *PlanningIdeaFacts) { f.PendingQuestions, f.Complete = 1, true }), PlanningIdeaNeedsYou},
		{"ready beats paused", with(func(f *PlanningIdeaFacts) { f.Complete, f.LastActivity = true, stale }), PlanningIdeaReady},
		{"paused at exactly three days", with(func(f *PlanningIdeaFacts) { f.LastActivity = stale }), PlanningIdeaPaused},
		{"still an idea one second earlier", with(func(f *PlanningIdeaFacts) { f.LastActivity = stale.Add(time.Second) }), PlanningIdeaNew},
		{"new idea", base, PlanningIdeaNew},
	}
	for _, tc := range cases {
		if got := DerivePlanningIdeaStatus(tc.facts); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}
