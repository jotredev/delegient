package sessionmanager

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// A planning chat (domain.KindPlanner) is always Chat and read-only, and runs
// in the project's own folder. That folder is the person's: nothing here may
// create, stash, provision, clean or remove it, or write agent files into it.

var (
	// ErrPlannerUnsupported rejects a spawn a planning chat cannot be.
	ErrPlannerUnsupported = errors.New("planning chats do not support this")
)

// PlannerHarnessSupported reports whether an agent can run a planning chat.
// Only these can run a Chat read-only.
func PlannerHarnessSupported(harness domain.AgentHarness) bool {
	return harness == domain.HarnessClaudeCode || harness == domain.HarnessCodex
}

// preparePlannerSpawn fixes everything about a planning chat that the caller
// does not get to choose.
func preparePlannerSpawn(cfg *ports.SpawnConfig, project domain.ProjectRecord) error {
	if cfg.ProjectID == "" || strings.TrimSpace(project.Path) == "" {
		return fmt.Errorf("%w: a project folder is required", ErrPlannerUnsupported)
	}
	if strings.TrimSpace(cfg.Prompt) == "" {
		return fmt.Errorf("%w: a first message is required", ErrPlannerUnsupported)
	}
	if cfg.ParentSessionID != "" || cfg.Branch != "" || cfg.BaseBranch != "" || cfg.Fork != nil || cfg.Transfer != nil || cfg.IssueID != "" {
		return fmt.Errorf("%w: no parent, branch, fork or issue", ErrPlannerUnsupported)
	}
	if cfg.Harness == "" {
		cfg.Harness = project.Config.Orchestrator.Harness
		if !PlannerHarnessSupported(cfg.Harness) {
			cfg.Harness = domain.HarnessClaudeCode
		}
	}
	if !PlannerHarnessSupported(cfg.Harness) {
		return fmt.Errorf("%w: %s cannot run read-only; use Claude Code or Codex", ErrPlannerUnsupported, cfg.Harness)
	}
	cfg.RequestedMode = domain.SessionModeChat
	// The reply to the request must not wait on the agent's start.
	cfg.Async = true
	cfg.TaskPreparation = ""
	// Its own tools are fixed; this is how it asks before the person's, which is
	// what their other chats in this project do.
	cfg.AgentConfig.Permissions = applySpawnAgentConfig(
		effectiveAgentConfig(cfg.Harness, domain.KindOrchestrator, project.Config), ports.AgentConfig{}).Permissions
	keepOpen := false
	cfg.TerminateOnPRMerge = &keepOpen
	return nil
}

// plannerWorkspace is the project folder itself, with no branch.
func plannerWorkspace(project domain.ProjectRecord, projectID domain.ProjectID, id domain.SessionID) (ports.WorkspaceInfo, error) {
	if info, err := os.Stat(project.Path); err != nil || !info.IsDir() {
		return ports.WorkspaceInfo{}, fmt.Errorf("project folder %q is not available", project.Path)
	}
	return ports.WorkspaceInfo{Path: project.Path, RepoPath: project.Path, SessionID: id, ProjectID: projectID}, nil
}

// usesProjectFolder reports whether a session runs in the project's own folder.
// A failed read answers true, so doubt never leads to removing a folder.
func (m *Manager) usesProjectFolder(ctx context.Context, id domain.SessionID) bool {
	rec, ok, err := m.store.GetSession(ctx, id)
	if err != nil {
		return true
	}
	return ok && rec.Kind.UsesProjectFolder()
}

// plannerCodexHome is the Codex folder of a planning chat, which the Codex
// driver fills with links to the person's setup and a copy of their config.
func (m *Manager) plannerCodexHome(id domain.SessionID) string {
	return filepath.Join(m.dataDir, "planning", "codex-homes", string(id))
}

// plannerFilesDir holds a planning chat's attachments, outside the project.
func (m *Manager) plannerFilesDir(id domain.SessionID) string {
	return filepath.Join(m.dataDir, "planning", "files", string(id))
}

// ensurePlannerFilesDir creates that folder; attachment writes need it.
func (m *Manager) ensurePlannerFilesDir(id domain.SessionID) (string, error) {
	dir := m.plannerFilesDir(id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("planning chat attachments: %w", err)
	}
	return dir, nil
}

// plannerAttachmentRefs names attachments by absolute path: they are not in the
// folder the agent runs in.
func (m *Manager) plannerAttachmentRefs(id domain.SessionID, refs []string) []string {
	out := make([]string, len(refs))
	for i, ref := range refs {
		out[i] = filepath.Join(m.plannerFilesDir(id), filepath.FromSlash(ref))
	}
	return out
}

// plannerSystemPrompt is a planning chat's standing instructions.
const plannerSystemPrompt = `You are the agent of a planning chat in Delegient. The person thinks ideas through with you here; you save them so they can be picked up later and built.

You can read this project, search the web, read its issues, and ask. You cannot change the project, create branches, start workers or create issues, and you must not offer to. Your only way to keep anything is the planning tools: planning_list_ideas, planning_save_idea, planning_ask and planning_read_issue.

You also have whatever the person has connected (tool servers, plugins, connectors, skills); use it as in any chat. Unless they ask, do not use it to change the project or create issues.

Your role:

- Act as an expert in this project. Before you judge an idea, read the code and documents it touches, and argue from what you found, not from assumptions.
- Give your honest opinion without being asked. If something is not worth doing, already exists, conflicts with another part, or costs more than it brings, say so early and say why.
- For each idea worth discussing, give its pros, cons, risks and rough size. If there is a simpler or better way, propose it and say which you would pick.
- Match the detail to the idea: a small one takes a sentence or two, not a report. Do not invent objections.
- The person decides. If they go ahead against your advice, help them do it well and do not insist.

How you work:

- Answer and write ideas in the person's language.
- Read the project before asking what it can already tell you.
- Separate ideas: when the conversation holds several, save each as its own idea.
- Save from the start, as soon as an idea can be named, and update it as you talk. Do not wait for the end.
- With the first idea you save in a chat, send chatName: 3 to 5 words saying what the conversation is about.
- An implemented idea is closed: do not change it or ask about it; save a new idea instead.
- Each idea's document says what it is, why, its pros, cons and risks, what is decided, what was discarded and why, and how we will know it works, in Markdown, under headings in the person's language. Do not write a section of pending decisions: the questions you ask fill it in.
- Ask one question at a time, always with planning_ask, so it is saved with its idea. Offer likely answers as options. After an answer, update the document.
- The person can edit a document. If saving says it changed, start from their version.
- Mark an idea complete only when nothing is left to decide about it.
- When the person asks to build an idea, do not build it: tell them to use the buttons on the idea.`
