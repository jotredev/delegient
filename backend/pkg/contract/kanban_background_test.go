package contract_test

import (
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/pkg/contract"
)

func TestDeriveKanbanPresentationBackgroundTask(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	waiting := func(activity contract.ActivityState) contract.KanbanSessionFacts {
		s := sessionAt(activity)
		s.BackgroundTask = true
		return s
	}
	changes := contract.KanbanPRFacts{URL: "pr1", CI: contract.CIPassing,
		ReviewRun: contract.KanbanReviewRunFacts{Present: true, Outcome: true, ChangesRequested: true}}
	merged := contract.KanbanPRFacts{URL: "pr1", Merged: true}
	draft := contract.KanbanPRFacts{URL: "pr1", Draft: true}

	report := waiting(contract.ActivityIdle)
	report.PendingReport = true
	artifacts := waiting(contract.ActivityIdle)
	artifacts.HasArtifactOutput = true
	interrupted := waiting(contract.ActivityIdle)
	interrupted.Interrupted = true

	cases := []struct {
		name    string
		session contract.KanbanSessionFacts
		prs     []contract.KanbanPRFacts
		want    contract.DisplayStatus
	}{
		{"no PR", waiting(contract.ActivityIdle), nil, contract.DisplayBackgroundTask},
		{"artifact output", artifacts, nil, contract.DisplayBackgroundTask},
		{"interrupted turn", interrupted, nil, contract.DisplayBackgroundTask},
		{"outranks changes requested", waiting(contract.ActivityIdle), []contract.KanbanPRFacts{changes}, contract.DisplayBackgroundTask},
		{"outranks draft", waiting(contract.ActivityIdle), []contract.KanbanPRFacts{draft}, contract.DisplayBackgroundTask},
		{"yields to needs orchestrator", report, []contract.KanbanPRFacts{changes}, contract.DisplayNeedsOrchestrator},
		{"yields to needs input", waiting(contract.ActivityWaitingInput), []contract.KanbanPRFacts{changes}, contract.DisplayNeedsInput},
		{"yields to merged", waiting(contract.ActivityIdle), []contract.KanbanPRFacts{merged}, contract.DisplayMerged},
		{"back to changes requested once over", sessionAt(contract.ActivityIdle), []contract.KanbanPRFacts{changes}, contract.DisplayChangesRequested},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := contract.DeriveKanbanPresentation(tc.session, tc.prs, now, testGrace)
			if got.DisplayStatus != tc.want {
				t.Fatalf("status = %q, want %q", got.DisplayStatus, tc.want)
			}
		})
	}
}
