package session

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// Resuming a planning chat says why, not "check the daemon log".
func TestAnUnusableCodexSignInIsExplained(t *testing.T) {
	cause := ports.NewChatProviderFailure("Planning cannot use this Codex sign-in", "", ports.ErrPlanningSignIn)
	var got *apierr.Error
	if !errors.As(toAPIError(fmt.Errorf("resume chat: %w", cause)), &got) {
		t.Fatal("not an API error")
	}
	if got.Code != "PLANNING_CODEX_SIGN_IN" || !strings.Contains(got.Message, "system keychain") {
		t.Fatalf("error = %s: %s", got.Code, got.Message)
	}
}
