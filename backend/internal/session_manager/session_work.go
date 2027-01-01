package sessionmanager

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// SessionWork is what deleting a session would lose from its repositories.
type SessionWork struct {
	// Dirty says a worktree holds uncommitted changes.
	Dirty bool
	// Branches are its branches with commits missing from the default branch.
	Branches []RepoBranch
}

// RepoBranch is an unintegrated branch and the repository that holds it, empty
// for a single-repository project.
type RepoBranch struct {
	Repo string
	ports.BranchWork
}

// InspectSessionWork reads a session's uncommitted changes and unintegrated
// branches without changing anything. merged are the last commits of pull
// requests already in the default branch. An error means something could not be
// checked; the work found up to then is still returned, so the caller never
// reads it as "nothing pending".
func (m *Manager) InspectSessionWork(ctx context.Context, id domain.SessionID, merged []string) (work SessionWork, err error) {
	rec, ok, err := m.store.GetSession(ctx, id)
	// What only an orchestrator's issue copy holds is unsaved work of its own.
	if err == nil && ok && m.issueCopies != nil && rec.Kind == domain.KindOrchestrator {
		unsaved, err := m.issueCopies.Unsaved(ctx, rec)
		if err != nil {
			return work, err
		}
		defer func() { work.Dirty = work.Dirty || unsaved }()
	}
	if err != nil || !ok || rec.Metadata.WorkspacePath == "" || rec.Kind.UsesProjectFolder() {
		// A planning chat's folder is the person's: nothing there is its work.
		return work, err
	}
	project, err := m.loadProject(ctx, rec.ProjectID)
	if err != nil {
		return work, err
	}
	if projectKindForSession(project, rec.ProjectID) == domain.ProjectKindScratch {
		return work, nil
	}
	if work.Dirty, err = m.hasPreservedWork(ctx, rec); err != nil {
		return work, err
	}
	infos, names, err := m.sessionRepos(ctx, rec)
	if err != nil {
		return work, err
	}
	bases := map[string]string{}
	if len(names) > 1 {
		repos, err := m.store.ListWorkspaceRepos(ctx, string(rec.ProjectID))
		if err != nil {
			return work, err
		}
		for _, repo := range repos {
			bases[repo.Name] = repo.DefaultBranch
		}
	}
	observer, _ := m.workspace.(ports.WorkspaceObserver)
	inspector, _ := m.workspace.(ports.WorkspaceBranchInspector)
	var failures []error
	for i, info := range infos {
		branches := []string{info.Branch}
		// Archiving already removed the worktree: only its branch is left.
		if _, err := os.Stat(info.Path); observer != nil && !errors.Is(err, fs.ErrNotExist) {
			observed, err := observer.ObserveWorkspace(ctx, info)
			switch {
			case errors.Is(err, ports.ErrWorkspaceStale):
			case err != nil:
				failures = append(failures, err)
			default:
				work.Dirty = work.Dirty || observed.Dirty
				if observed.Branch != "" && observed.Branch != info.Branch {
					branches = append(branches, observed.Branch)
				}
			}
		}
		if inspector == nil {
			failures = append(failures, errors.New("this workspace cannot read unintegrated commits"))
			continue
		}
		base := bases[names[i]]
		if base == "" {
			base = project.Config.WorktreeBaseBranch()
		}
		for _, branch := range branches {
			info.Branch = branch
			got, err := inspector.BranchWork(ctx, info, base, merged)
			if err != nil {
				failures = append(failures, err)
				continue
			}
			// A branch still where the session started holds nothing of its own.
			if got.Unintegrated > 0 && got.HeadSHA != rec.Metadata.DiffBaseSHA {
				work.Branches = append(work.Branches, RepoBranch{Repo: names[i], BranchWork: got})
			}
		}
	}
	if err := errors.Join(failures...); err != nil {
		return work, fmt.Errorf("inspect session %s: %w", id, err)
	}
	return work, nil
}

// sessionRepos is the session's worktrees: one, or one per repository of a
// workspace project, with each repository's name (empty for a single one).
func (m *Manager) sessionRepos(ctx context.Context, rec domain.SessionRecord) ([]ports.WorkspaceInfo, []string, error) {
	rows, ok, err := m.workspaceProjectRows(ctx, rec)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return []ports.WorkspaceInfo{workspaceInfo(rec)}, []string{""}, nil
	}
	var infos []ports.WorkspaceInfo
	var names []string
	for _, row := range rows {
		if row.Path != "" {
			infos = append(infos, workspaceInfoFromRepoInfo(row))
			names = append(names, row.RepoName)
		}
	}
	return infos, names, nil
}

// ReleaseSessionForDelete prepares a terminated session for deletion: it
// stops whatever process it still has, removes the files AO keeps for it, and with force, its worktrees even with
// uncommitted changes. Without force the delete itself releases them and keeps
// a dirty one. It can be repeated.
func (m *Manager) ReleaseSessionForDelete(ctx context.Context, id domain.SessionID, force bool) error {
	rec, ok, err := m.store.GetSession(ctx, id)
	if err != nil || !ok {
		return err
	}
	if !rec.IsTerminated {
		return fmt.Errorf("release %s: %w", id, ErrSessionNotTerminated)
	}
	// A finished session can still have processes, which would outlive it and
	// write into what is removed below.
	if err := m.stopSessionProcesses(ctx, rec); err != nil {
		return fmt.Errorf("release %s: %w", id, err)
	}
	if err := m.removeIssueCopy(ctx, rec, force); err != nil {
		return fmt.Errorf("release %s: %w", id, err)
	}
	// Before the worktree records that name its folders are gone.
	if _, err := m.sessionHistories(ctx, rec, true); err != nil {
		return fmt.Errorf("release %s: %w", id, err)
	}
	// Work set aside counts as uncommitted, so without force there is none.
	if err := m.dropSessionRefs(ctx, rec); err != nil {
		return fmt.Errorf("release %s: %w", id, err)
	}
	kin, err := m.deletionKin(ctx, rec)
	if err != nil {
		return fmt.Errorf("release %s: %w", id, err)
	}
	shared, err := m.sharedWorktree(ctx, rec, kin)
	switch {
	case err != nil:
	case shared:
		// The folder stays with whoever else records it, and this session lets
		// go of it, so its delete neither removes it nor waits for it.
		if err = m.store.DeleteSessionWorktrees(ctx, rec.ID); err == nil {
			err = m.recordWorkspaceCleanup(ctx, rec, domain.DispositionNotApplicable, "", false)
		}
	case force && rec.Metadata.WorkspacePath != "" && !rec.Kind.UsesProjectFolder() && !m.workspaceCleanupSettled(ctx, rec):
		err = m.forceReleaseWorkspace(ctx, rec)
	}
	if err != nil {
		return fmt.Errorf("release %s: %w", id, err)
	}
	return m.removeSessionFiles(id)
}

// stopSessionProcesses stops the session's chat host and terminal runtime, with
// their agents. Both are asked whatever mode it is in now, which it may have
// changed, and both accept a session that has none.
func (m *Manager) stopSessionProcesses(ctx context.Context, rec domain.SessionRecord) error {
	if m.chat != nil {
		if err := m.chat.StopChat(ctx, rec.ID); err != nil {
			return fmt.Errorf("stop chat: %w", err)
		}
	}
	if h := runtimeHandle(rec.Metadata); h.ID != "" && m.runtime != nil {
		if err := m.destroySessionRuntime(ctx, h); err != nil {
			return fmt.Errorf("stop runtime: %w", err)
		}
	}
	return nil
}

func (m *Manager) forceReleaseWorkspace(ctx context.Context, rec domain.SessionRecord) error {
	release, err := m.beginShellTerminalTeardown(ctx, rec.ID)
	if err != nil {
		return err
	}
	if release != nil {
		defer release()
	}
	infos, _, err := m.sessionRepos(ctx, rec)
	if err != nil {
		return err
	}
	m.runReplacementPreRemove(rec.ID, rec.ProjectID, rec.Kind, rec.Metadata.WorkspacePath)
	gate := m.acquireWorkspaceGate(rec.ProjectID)
	defer gate()
	// Child repositories are nested below the root one, so go backwards.
	for i := len(infos) - 1; i >= 0; i-- {
		if err := m.workspace.ForceDestroy(ctx, infos[i]); err != nil {
			return err
		}
	}
	m.cleanupAgentWorkspace(ctx, rec, rec.Metadata.WorkspacePath)
	if err := m.store.DeleteSessionWorktrees(ctx, rec.ID); err != nil {
		return err
	}
	return m.recordWorkspaceCleanup(ctx, rec, domain.DispositionRemoved, "", false)
}

// removeSessionFiles removes the per-session folders under the data dir that
// the record's own deletion does not: the agent hosts', hooks' and reviewer's.
func (m *Manager) removeSessionFiles(id domain.SessionID) error {
	if m.dataDir == "" || id == "" || filepath.Base(string(id)) != string(id) {
		return nil
	}
	reviewer := "review-" + string(id)
	var failures []error
	for _, dir := range [][2]string{
		{"chat-hosts", string(id)}, {"chat-hosts", reviewer}, {"prompts", reviewer},
		{"hooks", string(id)}, {"pi-acp", string(id)}, {"handoffs", string(id)},
	} {
		failures = append(failures, os.RemoveAll(filepath.Join(m.dataDir, dir[0], dir[1])))
	}
	return errors.Join(failures...)
}
