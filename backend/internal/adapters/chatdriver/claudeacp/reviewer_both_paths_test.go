package claudeacp_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"

	acpdriver "github.com/aoagents/agent-orchestrator/backend/internal/adapters/chatdriver/acp"
	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/chatdriver/claudeacp"
	"github.com/aoagents/agent-orchestrator/backend/internal/cli"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// deniedOnce runs one denied tool call past both observers a reviewer Claude
// Code has, the ACP permission policy (Chat only) and the workspace's
// PermissionRequest hook, and returns the label of every record left and what
// the hook answered.
func deniedOnce(t *testing.T, env map[string]string, chat bool, tool string, input map[string]any, call acpsdk.ToolCallUpdate) (labels []string, answer string) {
	t.Helper()
	dataDir := t.TempDir()
	t.Setenv("DELEGIENT_DATA_DIR", dataDir)
	t.Setenv("DELEGIENT_REVIEW_CHAT", "")
	for name, value := range env {
		if strings.HasPrefix(name, "DELEGIENT_") {
			t.Setenv(name, value)
		}
	}
	if chat {
		session := claudeacp.ReadOnlySession(acpdriver.LaunchConfig{ReadOnly: true, Env: env},
			func(_, _, label string) { labels = append(labels, label) })
		session.PermissionPolicy(ports.PermissionModeAuto, acpsdk.RequestPermissionRequest{
			ToolCall: call, Options: []acpsdk.PermissionOption{{OptionId: "reject", Kind: acpsdk.PermissionOptionKindRejectOnce}},
		})
	}
	payload, err := json.Marshal(map[string]any{"hook_event_name": "PermissionRequest", "tool_name": tool, "tool_input": input})
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	cmd := cli.NewRootCommand(cli.Deps{In: strings.NewReader(string(payload)), Out: &out, Err: &out})
	cmd.SetArgs([]string{"hooks", "claude-code", "permission-request"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(domain.ReviewDenialDir(dataDir))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, entry := range entries {
		data, err := os.ReadFile(domain.ReviewDenialDir(dataDir) + "/" + entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		d, ok := domain.ParseReviewDenial(string(data))
		if !ok {
			t.Fatalf("unreadable denial %q", data)
		}
		labels = append(labels, d.Label)
	}
	return labels, out.String()
}

// A main thread request carries no tool name, as claude-agent-acp 0.70.0 sends
// it; a subagent's does.
func TestReviewerDenialCountsOnceWithBothPaths(t *testing.T) {
	base := map[string]string{
		"DELEGIENT_REVIEW_SESSION_ID": "review-7", "DELEGIENT_RUNTIME_LAUNCH_ID": "launch-7",
		"DELEGIENT_REVIEW_WORKER_SESSION_ID": "worker-7",
	}
	chatEnv := claudeacp.ReviewerLaunchEnv(acpdriver.LaunchConfig{ReadOnly: true, Env: base}, "claude", nil)
	for _, tc := range []struct {
		tool, title, label string
		kind               acpsdk.ToolKind
		input              map[string]any
		subagent           bool
	}{
		{tool: "Bash", kind: acpsdk.ToolKindExecute, label: "git push", input: map[string]any{"command": "git push"}},
		{tool: "Bash", kind: acpsdk.ToolKindExecute, label: "touch", input: map[string]any{"command": "touch a"}, subagent: true},
		{tool: "WebSearch", kind: acpsdk.ToolKindFetch, title: `"go"`, label: "WebSearch", input: map[string]any{"query": "go"}},
		{tool: "WebFetch", kind: acpsdk.ToolKindFetch, title: "Fetch https://go.dev", label: "WebFetch", input: map[string]any{"url": "https://go.dev", "prompt": "p"}},
		{tool: "WebFetch", kind: acpsdk.ToolKindFetch, title: "Fetch https://go.dev", label: "WebFetch", input: map[string]any{"url": "https://go.dev"}, subagent: true},
		{tool: "Read", kind: acpsdk.ToolKindRead, title: "Read /etc/hosts", label: "Read", input: map[string]any{"file_path": "/etc/hosts"}},
		{tool: "Grep", kind: acpsdk.ToolKindSearch, title: `grep "x" /etc`, label: "Grep", input: map[string]any{"pattern": "x", "path": "/etc"}},
		{tool: "Glob", kind: acpsdk.ToolKindSearch, title: "Find `/etc` `*`", label: "Glob", input: map[string]any{"pattern": "*", "path": "/etc"}},
		{tool: "Agent", kind: acpsdk.ToolKindThink, title: "Explore", label: "Agent", input: map[string]any{"prompt": "p"}},
		{tool: "Skill", kind: acpsdk.ToolKindOther, title: "Load skill: x", label: "Skill", input: map[string]any{"skill": "x"}},
		{tool: "KillShell", kind: acpsdk.ToolKindOther, title: "KillShell", label: "KillShell", input: map[string]any{}},
		{tool: "Monitor", kind: acpsdk.ToolKindOther, title: "Monitor", label: "other", input: map[string]any{}},
	} {
		call := acpsdk.ToolCallUpdate{ToolCallId: "t", Kind: acpsdk.Ptr(tc.kind), Title: acpsdk.Ptr(tc.title), RawInput: tc.input}
		if tc.subagent {
			call.Meta = map[string]any{"claudeCode": map[string]any{"toolName": tc.tool, "parentToolUseId": "p"}}
		}
		labels, answer := deniedOnce(t, chatEnv, true, tc.tool, tc.input, call)
		if !slices.Equal(labels, []string{tc.label}) || answer != "" {
			t.Errorf("Chat %s: recorded %q, hook answered %q; want one %q and no hook answer", tc.tool, labels, answer, tc.label)
		}
	}
}

// Outside its Chat launch the hook is the only observer: it denies and records,
// also after a Chat reviewer moved to a terminal pane with the marker inherited.
func TestReviewerTerminalHookStillDeniesAndRecords(t *testing.T) {
	base := map[string]string{
		"DELEGIENT_REVIEW_SESSION_ID": "review-7", "DELEGIENT_RUNTIME_LAUNCH_ID": "launch-7",
		"DELEGIENT_REVIEW_WORKER_SESSION_ID": "worker-7",
	}
	inherited := claudeacp.ReviewerLaunchEnv(acpdriver.LaunchConfig{ReadOnly: true, Env: base}, "claude", nil)
	inherited["DELEGIENT_RUNTIME_LAUNCH_ID"] = "launch-8"
	workerChat := claudeacp.ReviewerLaunchEnv(acpdriver.LaunchConfig{Env: base}, "claude", nil)
	for name, env := range map[string]map[string]string{"terminal": base, "later launch": inherited, "not read-only": workerChat} {
		labels, answer := deniedOnce(t, env, false, "Bash", map[string]any{"command": "git push"}, acpsdk.ToolCallUpdate{})
		if !slices.Equal(labels, []string{"git push"}) || !strings.Contains(answer, `"behavior":"deny"`) {
			t.Errorf("%s: recorded %q, hook answered %q", name, labels, answer)
		}
	}
}
