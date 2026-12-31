package gitworktree

import (
	"context"
	"os"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/filesnapshot"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

var _ ports.WorkspacePreservedWork = (*Workspace)(nil)

const preservedRefPrefix = "refs/ao/preserved/"

// PreservedWork is the commit StashUncommitted left for info.SessionID in the
// repository, if it is still there.
func (w *Workspace) PreservedWork(ctx context.Context, info ports.WorkspaceInfo) (string, error) {
	repo, err := w.repoPathForInfo(info)
	if err != nil {
		return "", err
	}
	// A repository that is gone took the ref with it.
	if _, err := os.Stat(repo); os.IsNotExist(err) {
		return "", nil
	}
	out, err := w.run(ctx, w.binary, "-C", repo, "for-each-ref", "--format=%(objectname)", preservedRefPrefix+string(info.SessionID))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// DropSessionRefs deletes that ref and the session's Chat file snapshots.
func (w *Workspace) DropSessionRefs(ctx context.Context, info ports.WorkspaceInfo) error {
	repo, err := w.repoPathForInfo(info)
	if err != nil {
		return err
	}
	if _, err := os.Stat(repo); os.IsNotExist(err) {
		return nil
	}
	if err := filesnapshot.DeleteAll(ctx, repo, filesnapshot.SessionPrefix(info.SessionID)); err != nil {
		return err
	}
	sha, err := w.PreservedWork(ctx, info)
	if err != nil || sha == "" {
		return err
	}
	_, err = w.run(ctx, w.binary, deleteRefArgs(repo, preservedRefPrefix+string(info.SessionID))...)
	return err
}
