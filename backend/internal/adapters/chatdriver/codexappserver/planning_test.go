package codexappserver

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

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

func mcpApprovalRequest() serverRequest {
	return serverRequest{
		ID: json.RawMessage(`1`), Method: methodMCPElicitation,
		Params: json.RawMessage(`{"turnId":"t1","message":"Allow notes?","_meta":{"codex_approval_kind":"mcp_tool_call"}}`),
	}
}

func TestPlanningChatRunsMCPToolsWhenTheirChatsDoNotAsk(t *testing.T) {
	for _, mode := range []ports.PermissionMode{ports.PermissionModeDefault, ports.PermissionModeBypassPermissions} {
		conv := &conversation{planning: true, launchMode: mode, log: slog.Default()}
		got, err := conv.handleServerRequest(context.Background(), mcpApprovalRequest())
		if err != nil {
			t.Fatal(err)
		}
		if got.(map[string]any)["action"] != "accept" {
			t.Errorf("%s: reply = %v", mode, got)
		}
	}
	if _, err := (&conversation{log: slog.Default()}).handleServerRequest(context.Background(), mcpApprovalRequest()); err == nil {
		t.Fatal("another chat answered an elicitation")
	}
	// A server's own form is not a tool approval: nothing is made up for it.
	form := mcpApprovalRequest()
	form.Params = json.RawMessage(`{"requestedSchema":{"type":"object"}}`)
	if _, err := (&conversation{planning: true, log: slog.Default()}).handleServerRequest(context.Background(), form); err == nil {
		t.Fatal("a server's form was accepted")
	}
}

func TestPlanningChatShowsTheCardWhenTheirChatsAsk(t *testing.T) {
	for decision, action := range map[string]string{"accept": "accept", "decline": "decline"} {
		stdout, closeStdout := io.Pipe()
		t.Cleanup(func() { _ = closeStdout.Close() })
		_, stdin := io.Pipe()
		conv := newConversation(&process{stdin: stdin, stdout: stdout}, slog.Default(), "")
		conv.planning, conv.launchMode = true, ports.PermissionModeAcceptEdits
		reply := make(chan any, 1)
		go func() {
			got, _ := conv.handleServerRequest(context.Background(), mcpApprovalRequest())
			reply <- got
		}()
		var parked *parkedRequest
		for deadline := time.Now().Add(5 * time.Second); parked == nil && time.Now().Before(deadline); time.Sleep(time.Millisecond) {
			conv.mu.Lock()
			parked = conv.pending["1"]
			conv.mu.Unlock()
		}
		if parked == nil {
			t.Fatal("no approval card")
		}
		parked.ch <- ports.ChatDecision{ID: decision}
		if got := (<-reply).(map[string]any)["action"]; got != action {
			t.Errorf("%s: action = %v", decision, got)
		}
	}
}

func TestPlanningApprovalPolicyAsksOnlyForMCPTools(t *testing.T) {
	for mode, reviewer := range map[ports.PermissionMode]string{
		ports.PermissionModeAcceptEdits: "user", ports.PermissionModeAuto: "auto_review",
	} {
		params := map[string]any{"approvalPolicy": "never"}
		(&conversation{planning: true}).applyPlanningPolicy(params, mode)
		granular := params["approvalPolicy"].(map[string]any)["granular"].(map[string]any)
		for name, asks := range granular {
			if asks != (name == "mcp_elicitations") {
				t.Errorf("%s = %v", name, asks)
			}
		}
		if params["approvalsReviewer"] != reviewer {
			t.Errorf("%s: reviewer = %v", mode, params["approvalsReviewer"])
		}
	}
	other := map[string]any{"approvalPolicy": "never"}
	(&conversation{}).applyPlanningPolicy(other, ports.PermissionModeAuto)
	if other["approvalPolicy"] != "never" || other["approvalsReviewer"] != nil {
		t.Fatalf("another chat's params = %v", other)
	}
}

func TestPlanningChatSaysAKeychainSignInCannotBeUsed(t *testing.T) {
	source, data := t.TempDir(), t.TempDir()
	config := filepath.Join(source, "config.toml")
	env := map[string]string{ports.EnvPlanningChat: "1", "CODEX_HOME": source, "DELEGIENT_SESSION_ID": "p-1"}
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("CODEX_API_KEY", "")
	launch := func(toml string) error {
		if err := os.WriteFile(config, []byte(toml), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := planningEnv(data, t.TempDir(), env)
		return err
	}
	for _, store := range []string{"keyring", "auto"} {
		err := launch(`cli_auth_credentials_store = "` + store + `"`)
		if err == nil || !strings.Contains(err.Error(), "system keychain") {
			t.Errorf("%s: %v", store, err)
		}
	}
	for _, toml := range []string{"", `cli_auth_credentials_store = "file"`,
		"cli_auth_credentials_store = \"keyring\"\nmodel_provider = \"local\""} {
		if err := launch(toml); err != nil {
			t.Errorf("%q: %v", toml, err)
		}
	}
	writeFile(t, filepath.Join(source, "auth.json"))
	if err := launch(`cli_auth_credentials_store = "auto"`); err != nil {
		t.Errorf("with a login file: %v", err)
	}
}

func TestPlanningLaunchGeneratesNoMemories(t *testing.T) {
	args := appServerArgs(map[string]string{ports.EnvPlanningChat: "1"})
	if !slices.Contains(args, "memories.generate_memories=false") {
		t.Fatalf("args = %v", args)
	}
}
