package sessionmanager

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	browsersvc "github.com/aoagents/agent-orchestrator/backend/internal/service/browser"
)

// A planning chat starts read-only in the project's own folder, and neither
// ending nor cleaning it up touches that folder.
func TestPlanningChatLeavesTheProjectFolderAlone(t *testing.T) {
	launcher := &recordingLauncher{}
	m, st, rt := newChatManager(launcher)
	m.browserCapabilities = browsersvc.NewAuthority()
	m.dataDir = t.TempDir()
	deferred := deferredBackground(m)
	ws := m.workspace.(*fakeWorkspace)
	folder := t.TempDir()
	kept := filepath.Join(folder, "mine.txt")
	if err := os.WriteFile(kept, []byte("uncommitted"), 0o600); err != nil {
		t.Fatal(err)
	}
	project := st.projects["mer"]
	project.Path = folder
	st.projects["mer"] = project
	ctx := context.Background()

	rec, _, _, err := m.Spawn(ctx, ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindPlanner, Prompt: "plan it"})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	for _, work := range *deferred {
		work()
	}
	got := st.sessions[rec.ID]
	if got.Mode != domain.SessionModeChat || got.Metadata.WorkspacePath != folder || got.Metadata.Branch != "" {
		t.Fatalf("session = mode %q path %q branch %q", got.Mode, got.Metadata.WorkspacePath, got.Metadata.Branch)
	}
	if ws.lastCfg.SessionID != "" || rt.created != 0 {
		t.Fatal("a planning chat must not create a worktree or a terminal")
	}
	if len(launcher.started) != 1 || launcher.started[0].WorkspacePath != folder {
		t.Fatalf("chat starts = %+v", launcher.started)
	}

	// A daemon restart must not take a branchless session for a failed spawn.
	if err := m.ReconcileBackground(ctx); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if after, ok := st.sessions[rec.ID]; !ok || after.IsTerminated {
		t.Fatalf("after restart: found %v, terminated %v", ok, after.IsTerminated)
	}
	if _, err := m.Kill(ctx, rec.ID); err != nil {
		t.Fatalf("kill: %v", err)
	}
	// Orchestrator deletion's steps never read or force-remove that folder.
	if work, err := m.InspectSessionWork(ctx, rec.ID, nil); err != nil || work.Dirty || len(work.Branches) != 0 {
		t.Fatalf("pending work = %+v, %v", work, err)
	}
	if err := m.ReleaseSessionForDelete(ctx, rec.ID, true); err != nil {
		t.Fatalf("release for delete: %v", err)
	}
	// One that ended without ever being marked clean is spared too.
	st.sessions["mer-8"] = domain.SessionRecord{ID: "mer-8", ProjectID: "mer", Kind: domain.KindPlanner, IsTerminated: true, Metadata: domain.SessionMetadata{WorkspacePath: t.TempDir()}}
	if err := m.ReleaseSessionForDelete(ctx, "mer-8", true); err != nil {
		t.Fatalf("release unsettled chat: %v", err)
	}
	if reason, err := m.CleanupSession(ctx, rec.ID); err != nil || reason != "" {
		t.Fatalf("cleanup session = %q, %v", reason, err)
	}
	if _, err := m.Cleanup(ctx, "mer"); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if ws.destroyed != 0 || slices.ContainsFunc(ws.calls, func(call string) bool { return strings.Contains(call, "Destroy") }) {
		t.Fatalf("destroyed %d workspaces, calls %v", ws.destroyed, ws.calls)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("the person's file: %v", err)
	}
}

func TestPlanningChatStartsOnlyWhatCanRunReadOnly(t *testing.T) {
	m, st, _ := newChatManager(&recordingLauncher{})
	ctx := context.Background()
	_, _, _, err := m.Spawn(ctx, ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindPlanner, Prompt: "x", Harness: domain.HarnessAider})
	if !errors.Is(err, ErrPlannerUnsupported) {
		t.Fatalf("aider planning chat = %v", err)
	}
	st.sessions["mer-9"] = domain.SessionRecord{ID: "mer-9", ProjectID: "mer", Kind: domain.KindPlanner}
	_, _, _, err = m.Spawn(ctx, ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindWorker, Prompt: "x", ParentSessionID: "mer-9"})
	if !errors.Is(err, ErrPlannerUnsupported) {
		t.Fatalf("worker spawned by a planning chat = %v", err)
	}
}

// A planning chat asks before the person's tools exactly as their other chats
// do: the project's permission, or the default of a new chat.
func TestPlanningChatUsesTheProjectsPermissions(t *testing.T) {
	for _, tc := range []struct{ configured, want ports.PermissionMode }{
		{"", ports.PermissionModeAuto},
		{ports.PermissionModeBypassPermissions, ports.PermissionModeBypassPermissions},
		{ports.PermissionModeAcceptEdits, ports.PermissionModeAcceptEdits},
	} {
		var project domain.ProjectRecord
		project.Path = t.TempDir()
		project.Config.Orchestrator.AgentConfig.Permissions = tc.configured
		cfg := ports.SpawnConfig{ProjectID: "mer", Kind: domain.KindPlanner, Prompt: "x"}
		if err := preparePlannerSpawn(&cfg, project); err != nil {
			t.Fatal(err)
		}
		if cfg.AgentConfig.Permissions != tc.want {
			t.Errorf("configured %q: permissions = %q, want %q", tc.configured, cfg.AgentConfig.Permissions, tc.want)
		}
	}
}

// Deleting a planning chat removes its Codex folder, with its copy of the
// person's config, and nothing its links point to.
func TestDeletingAPlanningChatRemovesItsCodexHome(t *testing.T) {
	m, st, _ := newChatManager(&recordingLauncher{})
	m.dataDir = t.TempDir()
	person := t.TempDir()
	skill := filepath.Join(person, "skills", "a.md")
	home := m.plannerCodexHome("mer-7")
	for _, dir := range []string{filepath.Dir(skill), home} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{skill, filepath.Join(person, "auth.json"), filepath.Join(home, "config.toml")} {
		if err := os.WriteFile(file, []byte("mine"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"skills", "auth.json"} {
		if err := os.Symlink(filepath.Join(person, name), filepath.Join(home, name)); err != nil {
			t.Fatal(err)
		}
	}
	st.sessions["mer-7"] = domain.SessionRecord{ID: "mer-7", ProjectID: "mer", Kind: domain.KindPlanner, IsTerminated: true}

	if err := m.DeleteSession(context.Background(), "mer-7", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("codex home survived: %v", err)
	}
	for _, file := range []string{skill, filepath.Join(person, "auth.json")} {
		if content, err := os.ReadFile(file); err != nil || string(content) != "mine" {
			t.Errorf("the person's %s = %q, %v", filepath.Base(file), content, err)
		}
	}
}

// The wording the person approved in #194: the chat gives its honest opinion,
// and still cannot change anything.
func TestPlanningChatPromptAsksForAnExpertsHonestOpinion(t *testing.T) {
	for _, want := range []string{
		`as in any chat. Unless they ask, do not use it to change the project or create issues.

Your role:

- Act as an expert in this project. Before you judge an idea, read the code and documents it touches, and argue from what you found, not from assumptions.
- Give your honest opinion without being asked. If something is not worth doing, already exists, conflicts with another part, or costs more than it brings, say so early and say why.
- For each idea worth discussing, give its pros, cons, risks and rough size. If there is a simpler or better way, propose it and say which you would pick.
- Match the detail to the idea: a small one takes a sentence or two, not a report. Do not invent objections.
- The person decides. If they go ahead against your advice, help them do it well and do not insist.

How you work:

- Answer and write ideas in the person's language.
`,
		"\n- Each idea's document says what it is, why, its pros, cons and risks, what is decided, what was discarded and why, and how we will know it works, in Markdown, under headings in the person's language. Do not write a section of pending decisions: the questions you ask fill it in.\n",
		"You cannot change the project, create branches, start workers or create issues, and you must not offer to.",
	} {
		if !strings.Contains(plannerSystemPrompt, want) {
			t.Errorf("prompt is missing:\n%s", want)
		}
	}
}
