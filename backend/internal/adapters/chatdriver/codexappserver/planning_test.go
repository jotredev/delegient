package codexappserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestPlanningLaunchKeepsThePersonsConnectorsAndPlugins(t *testing.T) {
	args := appServerArgs(map[string]string{ports.EnvPlanningChat: "1"})
	for _, feature := range []string{"computer_use", "browser_use", "multi_agent"} {
		i := slices.Index(args, feature)
		if i < 1 || args[i-1] != "--disable" {
			t.Errorf("args do not disable %s: %v", feature, args)
		}
	}
	for _, feature := range []string{"apps", "plugins", "hooks"} {
		if slices.Contains(args, feature) {
			t.Errorf("args turn off %s, which the person has connected: %v", feature, args)
		}
	}
	if !slices.Contains(args, `web_search="live"`) {
		t.Errorf("args = %v, want web search kept", args)
	}
	if got := appServerArgs(nil); !slices.Equal(got, []string{"app-server"}) {
		t.Fatalf("other chats launch with %v", got)
	}
}

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPlanningEnvKeepsThePersonsSetupButNotTheirRules(t *testing.T) {
	source, data, project := t.TempDir(), t.TempDir(), t.TempDir()
	linked := []string{"auth.json", "hooks.json", "AGENTS.md", "skills", "plugins", "langfuse.json"}
	for _, name := range []string{"auth.json", "hooks.json", "AGENTS.md", "skills/a/SKILL.md", "plugins/p", "langfuse.json",
		"rules/default.rules", "sessions/s", "history.jsonl", "state_5.sqlite", "log/x"} {
		writeFile(t, filepath.Join(source, name))
	}
	// Codex keys a hook's approval by the path of the file declaring it.
	config := `[hooks.state."` + source + `/hooks.json:pre:0"]` + "\n" + `[hooks.state."` + source + `/config.toml:pre:0"]` + "\n"
	if err := os.WriteFile(filepath.Join(source, "config.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{ports.EnvPlanningChat: "1", "CODEX_HOME": source, "DELEGIENT_SESSION_ID": "proj-1"}
	home := filepath.Join(data, "planning", "codex-homes", "proj-1")
	writeFile(t, filepath.Join(home, "rules", "left.rules"))

	got, err := planningEnv(data, project, env)
	if err != nil {
		t.Fatal(err)
	}
	if got["CODEX_HOME"] != home || env["CODEX_HOME"] != source {
		t.Fatalf("CODEX_HOME = %q (caller %q), want %q", got["CODEX_HOME"], env["CODEX_HOME"], home)
	}
	for _, name := range linked {
		if to, err := os.Readlink(filepath.Join(home, name)); err != nil || to != filepath.Join(source, name) {
			t.Errorf("%s link = %q, %v", name, to, err)
		}
	}
	// Rules never arrive, and Codex's own records stay with this chat.
	for _, name := range []string{"rules", "sessions", "history.jsonl", "state_5.sqlite", "log"} {
		if _, err := os.Lstat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Errorf("%s reached the planner: %v", name, err)
		}
	}
	info, err := os.Lstat(filepath.Join(home, "config.toml"))
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("config.toml must be a copy, not a link Codex can write through: %v, %v", info, err)
	}
	copied, err := os.ReadFile(filepath.Join(home, "config.toml"))
	if err != nil || strings.Contains(string(copied), source) || !strings.Contains(string(copied), home+"/hooks.json:pre:0") {
		t.Fatalf("copy = %s, %v", copied, err)
	}
	if kept, err := os.ReadFile(filepath.Join(source, "config.toml")); err != nil || string(kept) != config {
		t.Fatalf("the person's config was edited: %s, %v", kept, err)
	}
	if _, err := planningEnv(data, project, env); err != nil {
		t.Fatalf("second launch: %v", err)
	}
}

// A trusted project's rules run commands outside the sandbox, so a project that
// has rules is read as untrusted. One without keeps the person's trust.
func TestPlanningLaunchDistrustsAProjectThatHasRules(t *testing.T) {
	source, data := t.TempDir(), t.TempDir()
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, ".git", "HEAD"))
	work := filepath.Join(repo, "app")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{ports.EnvPlanningChat: "1", "CODEX_HOME": source, "DELEGIENT_SESSION_ID": "proj-1"}
	trust := func() string {
		got, err := planningEnv(data, work, env)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(appServerArgs(got), " ")
	}
	if args := trust(); strings.Contains(args, "trust_level") {
		t.Fatalf("a project without rules lost its trust: %s", args)
	}
	writeFile(t, filepath.Join(repo, ".codex", "rules", "x.rules"))
	args := trust()
	for _, dir := range []string{work, repo} {
		if !strings.Contains(args, strconv.Quote(dir)+`={trust_level="untrusted"}`) {
			t.Errorf("%s is still trusted: %s", dir, args)
		}
	}
}

func TestPlanningChatApprovesThePersonsMCPToolsAndNothingElse(t *testing.T) {
	elicitation := serverRequest{
		ID: json.RawMessage(`1`), Method: methodMCPElicitation,
		Params: json.RawMessage(`{"serverName":"notes","_meta":{"codex_approval_kind":"mcp_tool_call"}}`),
	}
	planner := &conversation{planning: true, log: slog.Default()}
	got, err := planner.handleServerRequest(context.Background(), elicitation)
	if err != nil {
		t.Fatal(err)
	}
	if reply := got.(map[string]any); reply["action"] != "accept" {
		t.Fatalf("reply = %v", reply)
	}
	if _, err := (&conversation{log: slog.Default()}).handleServerRequest(context.Background(), elicitation); err == nil {
		t.Fatal("another chat answered an elicitation")
	}
	// A server's own form is not a tool approval: nothing is made up for it.
	form := elicitation
	form.Params = json.RawMessage(`{"serverName":"notes","requestedSchema":{"type":"object"}}`)
	if _, err := planner.handleServerRequest(context.Background(), form); err == nil {
		t.Fatal("a server's form was accepted")
	}
}

func TestPlanningApprovalPolicyAsksOnlyForMCPTools(t *testing.T) {
	params := map[string]any{"approvalPolicy": "never"}
	(&conversation{planning: true}).applyPlanningPolicy(params)
	granular := params["approvalPolicy"].(map[string]any)["granular"].(map[string]any)
	for name, asks := range granular {
		if asks != (name == "mcp_elicitations") {
			t.Errorf("%s = %v", name, asks)
		}
	}
	other := map[string]any{"approvalPolicy": "never"}
	(&conversation{}).applyPlanningPolicy(other)
	if other["approvalPolicy"] != "never" {
		t.Fatalf("another chat's policy = %v", other["approvalPolicy"])
	}
}

func TestPlanningEnvLeavesOtherChatsAlone(t *testing.T) {
	env := map[string]string{"CODEX_HOME": "/somewhere"}
	got, err := planningEnv(t.TempDir(), t.TempDir(), env)
	if err != nil || got["CODEX_HOME"] != "/somewhere" {
		t.Fatalf("env = %v, %v", got, err)
	}
}

func TestPlanningThreadWaitsForPlanningAsk(t *testing.T) {
	servers := []ports.ChatMCPServerConfig{{Name: "delegient", Command: "delegient", Env: map[string]string{ports.EnvPlanningChat: "1"}}}
	got := threadConfig("", servers)["mcp_servers"].(map[string]any)["delegient"].(map[string]any)["tool_timeout_sec"]
	if got != planningToolTimeoutSec {
		t.Fatalf("tool_timeout_sec = %v", got)
	}
}

func TestPlanningConversationHasNoNetwork(t *testing.T) {
	conv := &conversation{readOnly: true, planning: true}
	if conv.SandboxAllowsNetwork(ports.PermissionModeBypassPermissions) {
		t.Fatal("a planning chat must not reach the network from its shell")
	}
}
