package domain

import "testing"

func TestOrchestratorWorktreeName(t *testing.T) {
	for id, want := range map[SessionID]string{
		"my-app-7": "app-orchestrator-7",
		"mer-orch": "app-orchestrator-mer-orch",
		"solo":     "app-orchestrator-solo",
		"":         "app-orchestrator",
	} {
		if got := OrchestratorWorktreeName("app", id); got != want {
			t.Errorf("OrchestratorWorktreeName(app, %q) = %q, want %q", id, got, want)
		}
	}
}
