package codexappserver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// A planning chat cannot rely on the reviewer's read-only sandbox alone. An
// `allow` execpolicy rule in the person's or a trusted project's rules runs a
// command outside the sandbox, and the ChatGPT account's connectors write
// without using the shell at all. So it runs under its own CODEX_HOME, holding
// only the person's login, with those features off and no network.

// planningToolTimeoutSec keeps planning_ask open until the person answers.
const planningToolTimeoutSec = 24 * 60 * 60

// planningDisabledFeatures are the ways to change something past the sandbox.
var planningDisabledFeatures = []string{
	"apps", "plugins", "hooks", "computer_use", "browser_use", "browser_use_external",
	"in_app_browser", "image_generation", "multi_agent", "multi_agent_v2", "tool_suggest", "goals",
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
	return append(args, "-c", `web_search="live"`)
}

// planningEnv points a planning chat at its own CODEX_HOME. Other launches are
// returned unchanged.
func planningEnv(dataDir string, env map[string]string) (map[string]string, error) {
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
	for _, name := range []string{"config.toml", "rules", "hooks.json"} {
		if err := os.RemoveAll(filepath.Join(home, name)); err != nil {
			return nil, fmt.Errorf("planning chat Codex home: %w", err)
		}
	}
	source, err := personCodexHome(env, root)
	if err != nil {
		return nil, err
	}
	if err := linkLogin(source, home); err != nil {
		return nil, fmt.Errorf("planning chat Codex login: %w", err)
	}
	out := maps.Clone(env)
	out["CODEX_HOME"] = home
	return out, nil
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

// linkLogin links, never copies, the login: Codex rewrites it when it
// refreshes a token. A login kept elsewhere (an API key in the environment) has
// no file to link.
func linkLogin(source, home string) error {
	link := filepath.Join(home, "auth.json")
	if err := os.Remove(link); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	target := filepath.Join(source, "auth.json")
	if _, err := os.Stat(target); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return os.Symlink(target, link)
}

// planningPrepare applies planningEnv to a late environment too.
func planningPrepare(dataDir string, prepare func(context.Context) (map[string]string, error)) func(context.Context) (map[string]string, error) {
	if prepare == nil {
		return nil
	}
	return func(ctx context.Context) (map[string]string, error) {
		env, err := prepare(ctx)
		if err != nil {
			return nil, err
		}
		return planningEnv(dataDir, env)
	}
}
