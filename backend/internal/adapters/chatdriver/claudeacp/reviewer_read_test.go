package claudeacp

import (
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"

	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/agent/claudecode/reviewercases"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestReviewerPermissionPolicyReadCommands(t *testing.T) {
	options := []acpsdk.PermissionOption{
		{OptionId: "reject", Kind: acpsdk.PermissionOptionKindRejectOnce},
		{OptionId: "allow", Kind: acpsdk.PermissionOptionKindAllowOnce},
	}
	for _, tt := range reviewercases.ReadCommands() {
		t.Run(tt.Name, func(t *testing.T) {
			request := acpsdk.RequestPermissionRequest{Options: options, ToolCall: acpsdk.ToolCallUpdate{
				ToolCallId: "call-1", Kind: acpsdk.Ptr(acpsdk.ToolKindExecute), RawInput: map[string]any{"command": tt.Command},
			}}
			want := acpsdk.PermissionOptionId("reject")
			if tt.Allowed {
				want = "allow"
			}
			got, handled := reviewerPermissionPolicy("proj-7", nil)(ports.PermissionModeAuto, request)
			if !handled || got != want {
				t.Fatalf("policy for %q = (%q, %v), want (%q, true)", tt.Command, got, handled, want)
			}
		})
	}
}
