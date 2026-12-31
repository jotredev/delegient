package sessionmanager

import (
	"context"
	"path/filepath"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// orchestratorLineage is optional so focused fakes keep implementing the stable
// store surface.
type orchestratorLineage interface {
	OrchestratorPredecessors(ctx context.Context, id domain.SessionID) ([]domain.SessionID, error)
	OrchestratorSuccessor(ctx context.Context, id domain.SessionID) (domain.SessionID, bool, error)
}

// deletionKin maps each orchestrator of rec's replacement chain to the one that
// holds its chat. They are deleted together, so for deleting, and only for that,
// they are one family.
func (m *Manager) deletionKin(ctx context.Context, rec domain.SessionRecord) (map[domain.SessionID]domain.SessionID, error) {
	lineage, ok := m.store.(orchestratorLineage)
	root := familyOf(rec)
	if !ok || root == "" {
		return nil, nil
	}
	successor, found, err := lineage.OrchestratorSuccessor(ctx, root)
	if err != nil {
		return nil, err
	}
	if found {
		root = successor
	}
	predecessors, err := lineage.OrchestratorPredecessors(ctx, root)
	if err != nil {
		return nil, err
	}
	kin := map[domain.SessionID]domain.SessionID{root: root}
	for _, id := range predecessors {
		kin[id] = root
	}
	return kin, nil
}

// familyOf is the orchestrator a session belongs to, empty for a task a person
// opened.
func familyOf(rec domain.SessionRecord) domain.SessionID {
	if rec.Kind == domain.KindOrchestrator {
		return rec.ID
	}
	return rec.OrchestratorSessionID
}

// preservedRepos are the repositories that may hold work set aside for rec. A
// retired session no longer records its worktrees, so they come from the
// project.
func (m *Manager) preservedRepos(ctx context.Context, rec domain.SessionRecord) ([]ports.WorkspaceInfo, error) {
	project, err := m.loadProject(ctx, rec.ProjectID)
	if err != nil {
		return nil, err
	}
	root := ports.WorkspaceInfo{ProjectID: rec.ProjectID, SessionID: rec.ID}
	infos := []ports.WorkspaceInfo{root}
	if project.Kind.WithDefault() != domain.ProjectKindWorkspace {
		return infos, nil
	}
	repos, err := m.store.ListWorkspaceRepos(ctx, project.ID)
	if err != nil {
		return nil, err
	}
	for _, repo := range repos {
		info := root
		info.RepoPath = filepath.Join(project.Path, repo.RelativePath)
		infos = append(infos, info)
	}
	return infos, nil
}

// hasPreservedWork reports uncommitted work AO set aside for the session.
func (m *Manager) hasPreservedWork(ctx context.Context, rec domain.SessionRecord) (bool, error) {
	preserved, ok := m.workspace.(ports.WorkspacePreservedWork)
	if !ok {
		return false, nil
	}
	infos, err := m.preservedRepos(ctx, rec)
	if err != nil {
		return false, err
	}
	for _, info := range infos {
		sha, err := preserved.PreservedWork(ctx, info)
		if err != nil || sha != "" {
			return sha != "", err
		}
	}
	return false, nil
}

func (m *Manager) dropSessionRefs(ctx context.Context, rec domain.SessionRecord) error {
	preserved, ok := m.workspace.(ports.WorkspacePreservedWork)
	if !ok || rec.Kind.UsesProjectFolder() {
		return nil
	}
	infos, err := m.preservedRepos(ctx, rec)
	if err != nil {
		return err
	}
	for _, info := range infos {
		if err := preserved.DropSessionRefs(ctx, info); err != nil {
			return err
		}
	}
	return nil
}
