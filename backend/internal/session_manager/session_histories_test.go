package sessionmanager

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

type historyAgent struct {
	fakeAgent
	configs, dirs []string
	removed       bool
}

func (a *historyAgent) Agent(domain.AgentHarness) (ports.Agent, bool) { return a, true }

func (a *historyAgent) RemoveHistories(configDirs, workDirs []string, remove bool) ([]string, error) {
	a.configs, a.dirs, a.removed = configDirs, workDirs, remove
	return []string{"left"}, nil
}

type accountStore struct{ *fakeStore }

func (accountStore) ListAgentAccounts(context.Context) ([]domain.AgentAccount, error) {
	return []domain.AgentAccount{
		{Provider: domain.AgentAccountProviderClaude},
		{Provider: domain.AgentAccountProviderClaude, Home: "/accounts/one"},
		{Provider: domain.AgentAccountProviderCodex, Home: "/accounts/codex"},
	}, nil
}

// Only the histories of worktrees AO made for this family are offered for
// removal: never the person's own repository, nor a worktree another
// orchestrator's session uses.
func TestSessionHistories(t *testing.T) {
	_, st, rt, ws := newManager()
	dataDir := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	agent := &historyAgent{}
	m := New(Deps{Runtime: rt, Agents: agent, Workspace: ws, Store: accountStore{st}, Lifecycle: &fakeLCM{store: st}, DataDir: dataDir})
	project := st.projects["mer"]
	project.Path = filepath.Join(dataDir, "repo")
	project.Config.Env = map[string]string{"CLAUDE_CONFIG_DIR": "/project/claude"}
	st.projects["mer"] = project
	seed := func(id, parent, path string) {
		seedTerminal(st, domain.SessionID(id), domain.SessionMetadata{WorkspacePath: path})
		rec := st.sessions[domain.SessionID(id)]
		rec.OrchestratorSessionID = domain.SessionID(parent)
		st.sessions[rec.ID] = rec
	}
	mine := filepath.Join(dataDir, "worktrees", "mer-1")
	seed("mer-1", "boss", mine)
	seed("mer-2", "boss", project.Path)
	seed("mer-3", "boss", filepath.Join(home, "elsewhere"))
	shared := filepath.Join(dataDir, "worktrees", "shared")
	seed("mer-4", "boss", shared)
	seed("mer-5", "other-boss", shared)

	for _, id := range []domain.SessionID{"mer-2", "mer-3", "mer-4"} {
		if kept, err := m.SessionHistories(context.Background(), id); err != nil || kept != nil || agent.dirs != nil {
			t.Fatalf("%s: kept=%v err=%v asked about %v", id, kept, err, agent.dirs)
		}
	}
	kept, err := m.SessionHistories(context.Background(), "mer-1")
	if err != nil || !slices.Equal(kept, []string{"left"}) || agent.removed || !slices.Equal(agent.dirs, []string{mine}) {
		t.Fatalf("kept=%v err=%v removed=%v dirs=%v", kept, err, agent.removed, agent.dirs)
	}
	for _, config := range []string{filepath.Join(home, ".claude"), "/accounts/one", "/project/claude"} {
		if !slices.Contains(agent.configs, config) {
			t.Fatalf("config folders %v miss %s", agent.configs, config)
		}
	}
	if slices.Contains(agent.configs, "/accounts/codex") {
		t.Fatalf("config folders include another agent's: %v", agent.configs)
	}
	if err := m.ReleaseSessionForDelete(context.Background(), "mer-1", false); err != nil {
		t.Fatal(err)
	}
	if !agent.removed {
		t.Fatal("releasing the session left its history")
	}
	if _, err := os.Stat(project.Path); err == nil {
		t.Fatal("unexpected project folder")
	}
}
