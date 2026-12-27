package claudecode

import (
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/agent/claudecode/reviewercases"
)

func TestReviewerShellCommandAllowedReadCommands(t *testing.T) {
	for _, tt := range reviewercases.ReadCommands() {
		t.Run(tt.Name, func(t *testing.T) {
			if got := ReviewerShellCommandAllowed(tt.Command, "w-1"); got != tt.Allowed {
				t.Fatalf("ReviewerShellCommandAllowed(%q) = %v, want %v", tt.Command, got, tt.Allowed)
			}
			if ReviewerShellCommandAllowed(tt.Command, "") {
				t.Fatalf("a launch without a worker allowed %q", tt.Command)
			}
		})
	}
}
