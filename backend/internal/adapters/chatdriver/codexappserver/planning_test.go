package codexappserver

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestPlanningLaunchTurnsConnectorsAndPluginsOff(t *testing.T) {
	args := appServerArgs(map[string]string{ports.EnvPlanningChat: "1"})
	for _, feature := range []string{"apps", "plugins", "hooks", "computer_use", "browser_use", "multi_agent"} {
		i := slices.Index(args, feature)
		if i < 1 || args[i-1] != "--disable" {
			t.Errorf("args do not disable %s: %v", feature, args)
		}
	}
	if !slices.Contains(args, `web_search="live"`) {
		t.Errorf("args = %v, want web search kept", args)
	}
	if got := appServerArgs(nil); !slices.Equal(got, []string{"app-server"}) {
		t.Fatalf("other chats launch with %v", got)
	}
}

func TestPlanningEnvUsesAHomeWithOnlyTheLogin(t *testing.T) {
	source, data := t.TempDir(), t.TempDir()
	auth := filepath.Join(source, "auth.json")
	if err := os.WriteFile(auth, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{ports.EnvPlanningChat: "1", "CODEX_HOME": source, "DELEGIENT_SESSION_ID": "proj-1"}
	home := filepath.Join(data, "planning", "codex-homes", "proj-1")
	// Whatever an earlier launch left that could widen the sandbox goes.
	if err := os.MkdirAll(filepath.Join(home, "rules"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte("x=1"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := planningEnv(data, env)
	if err != nil {
		t.Fatal(err)
	}
	if got["CODEX_HOME"] != home || env["CODEX_HOME"] != source {
		t.Fatalf("CODEX_HOME = %q (caller %q), want %q", got["CODEX_HOME"], env["CODEX_HOME"], home)
	}
	if linked, err := os.Readlink(filepath.Join(home, "auth.json")); err != nil || linked != auth {
		t.Fatalf("login link = %q, %v", linked, err)
	}
	for _, name := range []string{"rules", "config.toml"} {
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Errorf("%s survived: %v", name, err)
		}
	}
	// A second launch from the planner home itself keeps the person's login.
	again, err := planningEnv(data, got)
	if err != nil {
		t.Fatal(err)
	}
	if linked, _ := os.Readlink(filepath.Join(again["CODEX_HOME"], "auth.json")); linked == filepath.Join(home, "auth.json") {
		t.Fatalf("login linked to itself")
	}
}

func TestPlanningEnvLeavesOtherChatsAlone(t *testing.T) {
	env := map[string]string{"CODEX_HOME": "/somewhere"}
	got, err := planningEnv(t.TempDir(), env)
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
