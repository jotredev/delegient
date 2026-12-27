package cli

import (
	"encoding/json"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/agent/claudecode/reviewercases"
)

func TestReviewerPermissionDecisionReadCommands(t *testing.T) {
	for _, tt := range reviewercases.ReadCommands() {
		t.Run(tt.Name, func(t *testing.T) {
			payload, err := json.Marshal(map[string]any{"tool_name": "Bash", "tool_input": map[string]string{"command": tt.Command}})
			if err != nil {
				t.Fatal(err)
			}
			want := "deny"
			if tt.Allowed {
				want = "allow"
			}
			if got := reviewerPermissionDecision(payload, "worker-7").HookSpecificOutput.Decision.Behavior; got != want {
				t.Fatalf("behavior for %q = %q, want %q", tt.Command, got, want)
			}
		})
	}
}
