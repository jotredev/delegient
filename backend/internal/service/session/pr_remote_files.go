package session

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// PRRemoteFile is one changed file of an associated pull request as the code
// host reports it. Patch is a complete unified diff for the file (with its
// `diff --git` header), ready for a diff viewer.
type PRRemoteFile struct {
	Path         string
	PreviousPath string
	Status       WorkspaceFileStatus
	Additions    int
	Deletions    int
	Patch        string
	// PatchOmitted means the file changed but the host sent no patch (binary
	// files and diffs past the host's size limits).
	PatchOmitted bool
}

// PRRemoteFiles is the changed-file set of an associated pull request read
// from the code host, not from a local checkout.
type PRRemoteFiles struct {
	SessionID domain.SessionID
	Files     []PRRemoteFile
	Truncated bool
}

// ListPRRemoteFiles reads an associated pull request's changed files and their
// patches from the code host. Unlike ListPRFiles it needs no workspace, so it
// still answers once a finished worker's worktree has been removed. It is
// read-only and uses the same SCM provider as every other pull request read.
func (s *Service) ListPRRemoteFiles(ctx context.Context, id domain.SessionID, number int, sourceURL string) (PRRemoteFiles, error) {
	if _, ok, err := s.store.GetSession(ctx, id); err != nil {
		return PRRemoteFiles{}, fmt.Errorf("get %s: %w", id, err)
	} else if !ok {
		return PRRemoteFiles{}, apierr.NotFound("SESSION_NOT_FOUND", "Unknown session")
	}
	prs, err := s.store.ListPRsBySession(ctx, id)
	if err != nil {
		return PRRemoteFiles{}, fmt.Errorf("list PRs for files: %w", err)
	}
	for _, pr := range prs {
		if pr.Number != number || (sourceURL != "" && !strings.EqualFold(strings.TrimSpace(pr.URL), strings.TrimSpace(sourceURL))) {
			continue
		}
		return s.readPRRemoteFiles(ctx, id, pr)
	}
	return PRRemoteFiles{}, apierr.NotFound("PR_NOT_FOUND", "Pull request is not associated with this session")
}

func (s *Service) readPRRemoteFiles(ctx context.Context, id domain.SessionID, pr domain.PullRequest) (PRRemoteFiles, error) {
	reader, ok := s.scm.(ports.SCMPRFilesReader)
	owner, name, found := strings.Cut(strings.Trim(pr.Repo, "/"), "/")
	if !ok || !found || owner == "" || name == "" {
		return PRRemoteFiles{}, apierr.NotImplemented("PR_FILES_UNSUPPORTED", "This pull request's provider cannot list its files")
	}
	ref := ports.SCMPRRef{
		Repo:   ports.SCMRepo{Provider: pr.Provider, Host: pr.Host, Owner: owner, Name: name, Repo: pr.Repo},
		Number: pr.Number,
		URL:    pr.URL,
	}
	got, err := reader.PullRequestFiles(ctx, ref)
	switch {
	case errors.Is(err, ports.ErrSCMNotFound):
		return PRRemoteFiles{}, ErrPRNotFound
	case errors.Is(err, ports.ErrSCMUnsupported):
		return PRRemoteFiles{}, apierr.NotImplemented("PR_FILES_UNSUPPORTED", "This pull request's provider cannot list its files")
	case err != nil:
		return PRRemoteFiles{}, fmt.Errorf("%w: %w", ErrSCMUnavailable, err)
	}
	files := make([]PRRemoteFile, 0, len(got.Files))
	for _, file := range got.Files {
		files = append(files, PRRemoteFile{
			Path:         file.Path,
			PreviousPath: file.PreviousPath,
			Status:       WorkspaceFileStatus(file.Status),
			Additions:    file.Additions,
			Deletions:    file.Deletions,
			Patch:        remotePatch(file),
			PatchOmitted: file.PatchOmitted,
		})
	}
	return PRRemoteFiles{SessionID: id, Files: files, Truncated: got.Truncated}, nil
}

// remotePatch wraps the host's hunks in the `diff --git` header a diff viewer
// expects. A file with no hunks has no patch.
func remotePatch(file ports.SCMPRFile) string {
	if file.Patch == "" {
		return ""
	}
	from, to := "a/"+file.Path, "b/"+file.Path
	if file.PreviousPath != "" {
		from = "a/" + file.PreviousPath
	}
	switch file.Status {
	case string(WorkspaceFileAdded):
		from = "/dev/null"
	case string(WorkspaceFileDeleted):
		to = "/dev/null"
	}
	header := "diff --git a/" + firstNonEmpty(file.PreviousPath, file.Path) + " b/" + file.Path + "\n--- " + from + "\n+++ " + to + "\n"
	return header + file.Patch
}
