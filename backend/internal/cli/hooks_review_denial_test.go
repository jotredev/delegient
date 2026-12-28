package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestHooks_ReviewerDenialIsOnDiskWhenTheHookAnswers(t *testing.T) {
	const secret = "s3cr3t-token"
	t.Setenv("DELEGIENT_REVIEW_SESSION_ID", "review-7")
	t.Setenv("DELEGIENT_REVIEW_WORKER_SESSION_ID", "worker-7")
	t.Setenv("DELEGIENT_RUNTIME_LAUNCH_ID", "launch-7")
	dir := t.TempDir()
	t.Setenv("DELEGIENT_DATA_DIR", dir)

	ask := func(command string) string {
		t.Helper()
		out, errOut, err := executeCLI(t, Deps{
			In: strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"` + command + `"}}`),
		}, "hooks", "claude-code", "permission-request")
		if err != nil {
			t.Fatalf("err = %v, stderr=%s", err, errOut)
		}
		var res claudePermissionHookOutput
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Fatalf("decode %q: %v", out, err)
		}
		return res.HookSpecificOutput.Decision.Behavior
	}
	if got := ask("git status"); got != "allow" {
		t.Fatalf("read = %q", got)
	}
	if got := ask("rtk git push https://" + secret + "@host"); got != "deny" {
		t.Fatalf("push = %q", got)
	}

	// Published as one complete file; nothing half-written is left beside it.
	entries, err := os.ReadDir(domain.ReviewDenialDir(dir))
	if err != nil || len(entries) != 1 {
		t.Fatalf("denial files = %v, err=%v", entries, err)
	}
	if id, ok := domain.ReviewDenialReviewID(entries[0].Name()); !ok || id != "review-7" {
		t.Fatalf("denial file %q is not published for review-7", entries[0].Name())
	}
	data, err := os.ReadFile(filepath.Join(domain.ReviewDenialDir(dir), entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), secret) {
		t.Fatalf("denial file keeps command text: %q", data)
	}
	d, ok := domain.ParseReviewDenial(strings.TrimSuffix(string(data), "\n"))
	if !ok || d.Label != "git push" || d.LaunchID != "launch-7" || d.At.IsZero() {
		t.Fatalf("denial = %+v (%v) from %q", d, ok, data)
	}

	// A recording that fails changes nothing about the answer.
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DELEGIENT_DATA_DIR", blocked)
	if got := ask("git push"); got != "deny" {
		t.Fatalf("push without a writable data dir = %q", got)
	}
}

func TestHooks_CancelledReviewerHookStillDeniesAndWritesNothing(t *testing.T) {
	t.Setenv("DELEGIENT_REVIEW_SESSION_ID", "review-7")
	t.Setenv("DELEGIENT_REVIEW_WORKER_SESSION_ID", "worker-7")
	dir := t.TempDir()
	t.Setenv("DELEGIENT_DATA_DIR", dir)
	var out, errOut bytes.Buffer
	cmd := NewRootCommand(Deps{
		In:  strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"git push"}}`),
		Out: &out, Err: &errOut, Sleep: func(time.Duration) {},
	})
	cmd.SetArgs([]string{"hooks", "claude-code", "permission-request"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := cmd.ExecuteContext(ctx); err != nil {
		t.Fatalf("err = %v, stderr=%s", err, errOut.String())
	}
	var res claudePermissionHookOutput
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || res.HookSpecificOutput.Decision.Behavior != "deny" {
		t.Fatalf("answer = %q, err=%v", out.String(), err)
	}
	if _, err := os.Stat(domain.ReviewDenialDir(dir)); !os.IsNotExist(err) {
		t.Fatalf("cancelled hook touched the disk: %v", err)
	}
}
