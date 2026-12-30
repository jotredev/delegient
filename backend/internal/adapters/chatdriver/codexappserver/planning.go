package codexappserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// A planning chat cannot rely on the reviewer's read-only sandbox alone: an
// `allow` execpolicy rule in the person's or a trusted project's rules runs a
// command outside the sandbox. So it runs under its own CODEX_HOME, which has
// the person's setup without their rules and keeps this chat's own records,
// reads a project that has rules as untrusted, and has no network from its
// shell. What the person has connected (MCP servers, plugins, connectors, hooks,
// skills, instructions) loads as in any chat.

// planningToolTimeoutSec keeps planning_ask open until the person answers.
const planningToolTimeoutSec = 24 * 60 * 60

// planningUntrustedEnv carries the folders the launch must not trust.
const planningUntrustedEnv = "DELEGIENT_PLANNING_UNTRUSTED_DIRS"

const methodMCPElicitation = "mcpServer/elicitation/request"

// planningDisabledFeatures are the agent's own ways to change something past
// the sandbox.
var planningDisabledFeatures = []string{
	"computer_use", "browser_use", "browser_use_external", "in_app_browser",
	"image_generation", "multi_agent", "multi_agent_v2",
}

// planningArgs are the app-server flags of a planning chat.
func planningArgs(env map[string]string) []string {
	if !ports.IsPlanningChatEnv(env) {
		return nil
	}
	var args []string
	for _, feature := range planningDisabledFeatures {
		args = append(args, "--disable", feature)
	}
	if dirs := env[planningUntrustedEnv]; dirs != "" {
		var entries []string
		for _, dir := range strings.Split(dirs, "\n") {
			entries = append(entries, strconv.Quote(dir)+`={trust_level="untrusted"}`)
		}
		args = append(args, "-c", "projects={"+strings.Join(entries, ",")+"}")
	}
	// A chat's own memory records are not the person's: generating from them would
	// rewrite the person's memories through the link.
	return append(args, "-c", `web_search="live"`, "-c", "memories.generate_memories=false")
}

// planningEnv points a planning chat at its own CODEX_HOME. Other launches are
// returned unchanged.
func planningEnv(dataDir, workdir string, env map[string]string) (map[string]string, error) {
	if !ports.IsPlanningChatEnv(env) {
		return env, nil
	}
	session := env["DELEGIENT_SESSION_ID"]
	if dataDir == "" || session == "" || session != filepath.Base(session) {
		return nil, fmt.Errorf("planning chat: no folder for its Codex configuration")
	}
	root := filepath.Join(dataDir, "planning", "codex-homes")
	home := filepath.Join(root, session)
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, fmt.Errorf("planning chat Codex home: %w", err)
	}
	source, err := personCodexHome(env, root)
	if err != nil {
		return nil, err
	}
	if err := keychainLoginError(source, env); err != nil {
		return nil, err
	}
	if err := linkCodexHome(source, home); err != nil {
		return nil, fmt.Errorf("planning chat Codex home: %w", err)
	}
	out := maps.Clone(env)
	out["CODEX_HOME"] = home
	delete(out, planningUntrustedEnv)
	if dirs := dirsWithRules(workdir); len(dirs) > 0 {
		out[planningUntrustedEnv] = strings.Join(dirs, "\n")
	}
	return out, nil
}

// codexState are the records Codex writes as it runs. A planning chat keeps its
// own, so it writes none into the person's home.
var codexState = []string{
	"sessions", "archived_sessions", "shell_snapshots", "thread-writer-locks", "log", "tmp", "cache",
	"ipc", "app-server-control", "app-server-daemon", "sqlite", "rollout-migrations", "generated_images",
	"visualizations", "dictation-history", "ambient-suggestions", "models_cache.json", "version.json",
}

func codexStateEntry(name string) bool {
	return slices.Contains(codexState, name) || strings.Contains(name, ".sqlite") ||
		strings.Contains(name, ".jsonl") || strings.HasPrefix(name, ".codex-global-state")
}

// linkCodexHome gives home the person's Codex setup without their rules. It
// links, so a refreshed login stays theirs, except config.toml, which is copied
// so Codex cannot write into it.
func linkCodexHome(source, home string) error {
	if err := os.RemoveAll(filepath.Join(home, "rules")); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == "rules" || name == "config.toml" || codexStateEntry(name) {
			continue
		}
		link := filepath.Join(home, name)
		if info, err := os.Lstat(link); err == nil {
			// A folder Codex made here itself holds this chat's own data.
			if info.IsDir() {
				continue
			}
			if err := os.Remove(link); err != nil {
				return err
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := os.Symlink(filepath.Join(source, name), link); err != nil {
			return err
		}
	}
	return copyCodexConfig(source, home)
}

// copyCodexConfig writes the person's config.toml into home. Codex keys a hook's
// approval by the path of the file declaring it, so those paths move with it.
func copyCodexConfig(source, home string) error {
	target := filepath.Join(home, "config.toml")
	// Removed first: writing through an old link would edit the person's file.
	if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	data, err := os.ReadFile(filepath.Join(source, "config.toml"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	config := string(data)
	for _, name := range []string{"config.toml", "hooks.json"} {
		config = strings.ReplaceAll(config, filepath.Join(source, name), filepath.Join(home, name))
	}
	return os.WriteFile(target, []byte(config), 0o600)
}

// dirsWithRules returns the folders to distrust when the project has execpolicy
// rules between workdir and its repository root, and nothing otherwise, so a
// project without rules keeps the person's trust and its own tool servers.
func dirsWithRules(workdir string) []string {
	if resolved, err := filepath.EvalSymlinks(workdir); err == nil {
		workdir = resolved
	}
	root, rules := workdir, false
	for dir := workdir; ; dir = filepath.Dir(dir) {
		if found, err := os.ReadDir(filepath.Join(dir, ".codex", "rules")); err == nil && len(found) > 0 {
			rules = true
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			root = dir
			break
		}
		if dir == filepath.Dir(dir) {
			// Not a repository: only the folder itself is the project.
			found, err := os.ReadDir(filepath.Join(workdir, ".codex", "rules"))
			rules = err == nil && len(found) > 0
			break
		}
	}
	switch {
	case !rules:
		return nil
	case root == workdir:
		return []string{workdir}
	default:
		return []string{workdir, root}
	}
}

// keychainLoginError reports a sign-in kept only in the system keychain. Codex
// finds it by the path of its home, which a planning chat does not share, so the
// chat would ask to sign in again without saying why.
func keychainLoginError(source string, env map[string]string) error {
	if _, err := os.Stat(filepath.Join(source, "auth.json")); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, key := range []string{"OPENAI_API_KEY", "CODEX_API_KEY"} {
		if env[key] != "" || os.Getenv(key) != "" {
			return nil
		}
	}
	if !keychainOnly(filepath.Join(source, "config.toml")) {
		return nil
	}
	return ports.NewChatProviderFailure("Planning cannot use this Codex sign-in", ports.PlanningSignInMessage, ports.ErrPlanningSignIn)
}

// keychainOnly reports whether the config keeps OpenAI's sign-in in the system
// keychain. A config that cannot be read is Codex's to report.
func keychainOnly(path string) bool {
	data, err := os.ReadFile(path)
	var config struct {
		Store    string `toml:"cli_auth_credentials_store"`
		Provider string `toml:"model_provider"`
	}
	return err == nil && toml.Unmarshal(data, &config) == nil &&
		(config.Store == "keyring" || config.Store == "auto") &&
		(config.Provider == "" || config.Provider == "openai")
}

// applyPlanningPolicy lets a planning chat ask about one thing only: the
// person's MCP tools, reviewed as in their other chats. A command or an edit
// past the sandbox is refused.
func (c *conversation) applyPlanningPolicy(params map[string]any, mode ports.PermissionMode) {
	if !c.planning {
		return
	}
	c.mu.Lock()
	c.planningMode = mode
	c.mu.Unlock()
	params["approvalPolicy"] = map[string]any{"granular": map[string]any{
		"mcp_elicitations": true, "sandbox_approval": false, "rules": false,
		"request_permissions": false, "skill_approval": false,
	}}
	params["approvalsReviewer"] = approvalReviewer(mode)
}

// personToolRequest answers Codex asking to run one of the person's MCP tools.
// Where their other chats run it without asking (full access) it is accepted;
// otherwise it shows the usual approval card. A server's own form is refused:
// there is nobody's answer to put in it.
func (c *conversation) personToolRequest(ctx context.Context, req serverRequest) (any, error) {
	var request struct {
		TurnID  string `json:"turnId"`
		Message string `json:"message"`
		Meta    struct {
			Kind string `json:"codex_approval_kind"`
		} `json:"_meta"`
	}
	if err := json.Unmarshal(req.Params, &request); err != nil || request.Meta.Kind != "mcp_tool_call" {
		return nil, fmt.Errorf("unsupported request %s", methodMCPElicitation)
	}
	reply := func(action string) (any, error) {
		return map[string]any{"action": action, "content": map[string]any{}}, nil
	}
	c.mu.Lock()
	mode := c.planningMode
	if mode == "" {
		mode = c.launchMode
	}
	c.mu.Unlock()
	if policy, _ := approvalSettings(mode); policy == "never" {
		return reply("accept")
	}
	decision, err := c.parkApproval(ctx, req, domain.ActivityKindApproval, []ports.ChatDecisionOption{
		{ID: "accept", Label: decisionLabel("accept"), Kind: codexDecisionKind("accept")},
		{ID: "decline", Label: decisionLabel("decline"), Kind: codexDecisionKind("decline")},
	}, request.Message, nil, request.TurnID)
	if err != nil {
		return nil, err
	}
	if decision.ID == "accept" {
		return reply("accept")
	}
	return reply("decline")
}

// personCodexHome is the Codex home holding the login this launch would use.
func personCodexHome(env map[string]string, plannerRoot string) (string, error) {
	for _, home := range []string{env["CODEX_HOME"], os.Getenv("CODEX_HOME")} {
		if home = strings.TrimSpace(home); home != "" && !strings.HasPrefix(home, plannerRoot+string(filepath.Separator)) {
			return home, nil
		}
	}
	userHome := env["HOME"]
	if userHome == "" {
		var err error
		if userHome, err = os.UserHomeDir(); err != nil {
			return "", fmt.Errorf("planning chat Codex login: %w", err)
		}
	}
	return filepath.Join(userHome, ".codex"), nil
}

// planningPrepare applies planningEnv to a late environment too.
func planningPrepare(dataDir, workdir string, prepare func(context.Context) (map[string]string, error)) func(context.Context) (map[string]string, error) {
	if prepare == nil {
		return nil
	}
	return func(ctx context.Context) (map[string]string, error) {
		env, err := prepare(ctx)
		if err != nil {
			return nil, err
		}
		return planningEnv(dataDir, workdir, env)
	}
}
