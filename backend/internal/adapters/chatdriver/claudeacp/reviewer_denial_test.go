package claudeacp

import (
	"slices"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"

	acpdriver "github.com/aoagents/agent-orchestrator/backend/internal/adapters/chatdriver/acp"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestReviewerChatReportsDenialsByLabelBeforeAnswering(t *testing.T) {
	const secret = "s3cr3t-token"
	launch := acpdriver.LaunchConfig{ReadOnly: true, Env: map[string]string{
		"DELEGIENT_REVIEW_SESSION_ID": "review-7", "DELEGIENT_RUNTIME_LAUNCH_ID": "launch-7", "DELEGIENT_REVIEW_WORKER_SESSION_ID": "worker-7",
	}}
	var got []string
	session := claudeReadOnlySession(launch, func(reviewID, launchID, label string) { got = append(got, reviewID+"|"+launchID+"|"+label) })
	silent := claudeReadOnlySession(launch, nil)
	options := []acpsdk.PermissionOption{
		{OptionId: "reject", Kind: acpsdk.PermissionOptionKindRejectOnce},
		{OptionId: "allow", Kind: acpsdk.PermissionOptionKindAllowOnce},
	}
	for _, tc := range []struct {
		call acpsdk.ToolCallUpdate
		want acpsdk.PermissionOptionId
	}{
		{acpsdk.ToolCallUpdate{Kind: acpsdk.Ptr(acpsdk.ToolKindExecute), RawInput: map[string]any{"command": "git push " + secret}}, "reject"},
		{acpsdk.ToolCallUpdate{Kind: acpsdk.Ptr(acpsdk.ToolKindEdit), Meta: map[string]any{"claudeCode": map[string]any{"toolName": "Write"}}}, "reject"},
		{acpsdk.ToolCallUpdate{Kind: acpsdk.Ptr(acpsdk.ToolKindExecute), RawInput: map[string]any{"command": "git status"}}, "allow"},
	} {
		request := acpsdk.RequestPermissionRequest{Options: options, ToolCall: tc.call}
		for _, policy := range []acpdriver.PermissionPolicy{session.PermissionPolicy, silent.PermissionPolicy} {
			if id, handled := policy(ports.PermissionModeAuto, request); !handled || id != tc.want {
				t.Fatalf("answer = %q (%v), want %q", id, handled, tc.want)
			}
		}
	}
	if want := []string{"review-7|launch-7|git push", "review-7|launch-7|Write"}; !slices.Equal(got, want) {
		t.Fatalf("recorded %q, want %q", got, want)
	}
}
