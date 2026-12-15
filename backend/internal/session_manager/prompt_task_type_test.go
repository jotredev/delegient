package sessionmanager

import (
	"context"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

const knownFixTaskTypeText = "## Task type\n\n- This is a `fix` task. Use `fix` as the conventional commit type (`fix(scope): …`) and start the pull request title the same way."

const autoTaskTypeText = "## Task type\n\n- This task's type is the first segment of your branch name (`feat`, `fix`, `refactor`, `docs`, `chore` or `test`). Delegient may rename your branch shortly after you start, so check it with `git branch --show-current` before your first commit, then use that type as the conventional commit type (`fix(scope): …`) and start the pull request title the same way."

func taskTypePromptManager(t *testing.T, kind domain.ProjectKind) *Manager {
	t.Helper()
	st := newFakeStore()
	st.projects["mer"] = domain.ProjectRecord{ID: "mer", Path: t.TempDir(), Kind: kind, Config: testRoleAgents()}
	return New(Deps{Runtime: &fakeRuntime{}, Agents: singleAgent{agent: &recordingAgent{}}, Workspace: &fakeWorkspace{}, Store: st, Messenger: &fakeMessenger{}, Lifecycle: &fakeLCM{store: st}, LookPath: func(string) (string, error) { return "/bin/true", nil }})
}

func spawnPrompt(t *testing.T, m *Manager, cfg ports.SpawnConfig) string {
	t.Helper()
	cfg.ProjectID = "mer"
	_, sp, err := m.spawnTexts(context.Background(), cfg, "mer-1")
	if err != nil {
		t.Fatal(err)
	}
	return sp
}

func TestWorkerPromptKnownTaskType(t *testing.T) {
	m := taskTypePromptManager(t, "")
	sp := spawnPrompt(t, m, ports.SpawnConfig{Kind: domain.KindWorker, Prompt: "x", TaskType: domain.TaskTypeFix})
	if !strings.Contains(sp, knownFixTaskTypeText) {
		t.Fatalf("missing known text:\n%s", sp)
	}
	if strings.Contains(sp, "first segment of your branch name") {
		t.Fatal("known type must not carry the automatic text")
	}
}

func TestWorkerPromptAutoTaskType(t *testing.T) {
	m := taskTypePromptManager(t, "")
	sp := spawnPrompt(t, m, ports.SpawnConfig{Kind: domain.KindWorker, Prompt: "x", NameFromPrompt: true})
	if !strings.Contains(sp, autoTaskTypeText) {
		t.Fatalf("missing automatic text:\n%s", sp)
	}
}

func TestWorkerPromptNoTaskTypeSection(t *testing.T) {
	cases := []struct {
		name string
		kind domain.ProjectKind
		cfg  ports.SpawnConfig
	}{
		{"explicit branch", "", ports.SpawnConfig{Kind: domain.KindWorker, Prompt: "x", NameFromPrompt: true, Branch: "my-branch"}},
		{"no naming no type", "", ports.SpawnConfig{Kind: domain.KindWorker, Prompt: "x"}},
		{"orchestrator", "", ports.SpawnConfig{Kind: domain.KindOrchestrator, Prompt: "x", NameFromPrompt: true, TaskType: domain.TaskTypeFix}},
		{"scratch known", domain.ProjectKindScratch, ports.SpawnConfig{Kind: domain.KindWorker, Prompt: "x", TaskType: domain.TaskTypeFix}},
		{"scratch auto", domain.ProjectKindScratch, ports.SpawnConfig{Kind: domain.KindWorker, Prompt: "x", NameFromPrompt: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sp := spawnPrompt(t, taskTypePromptManager(t, tc.kind), tc.cfg)
			if strings.Contains(sp, "## Task type") {
				t.Fatalf("unexpected section:\n%s", sp)
			}
		})
	}
	t.Run("standalone", func(t *testing.T) {
		m := taskTypePromptManager(t, "")
		sp, err := m.buildSystemPrompt(context.Background(), domain.KindWorker, "", "mer-1", "", false, taskTypePromptInput{Type: domain.TaskTypeFix, Auto: true})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(sp, "## Task type") {
			t.Fatalf("unexpected section:\n%s", sp)
		}
	})
}

func TestRestoredSessionGetsKnownTypePrompt(t *testing.T) {
	m := taskTypePromptManager(t, "")
	docs := taskTypePromptInput{Type: domain.TaskTypeDocs}
	sp, err := m.buildSystemPrompt(context.Background(), domain.KindWorker, "mer", "mer-1", "", false, docs)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sp, "- This is a `docs` task. Use `docs` as the conventional commit type (`docs(scope): …`)") {
		t.Fatalf("missing docs text:\n%s", sp)
	}
	legacy, err := m.buildSystemPrompt(context.Background(), domain.KindWorker, "mer", "mer-1", "", false, taskTypePromptInput{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(legacy, "## Task type") {
		t.Fatal("legacy untyped session must get no section")
	}
}

func TestInterfaceSwitchPreflightKeepsTaskTypeSection(t *testing.T) {
	m, store, _, _, _ := newTransitionManager(t, domain.SessionModeChat)
	rec := store.sessions["session-1"]
	rec.Kind, rec.TaskType = domain.KindWorker, domain.TaskTypeFix
	rec.Metadata.WorkspacePath = t.TempDir()
	agent := &deepseekPreflightAgent{}
	_ = m.preflightTerminalLaunch(context.Background(), agent, rec, store.projects["proj"], "native-1", map[string]string{})
	if !strings.Contains(agent.seen.SystemPrompt, knownFixTaskTypeText) {
		t.Fatalf("interface switch dropped the task type section:\n%s", agent.seen.SystemPrompt)
	}
}
