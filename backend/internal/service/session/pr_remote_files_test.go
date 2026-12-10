package session

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// filesSCM is an SCM provider that can also list a pull request's files.
type filesSCM struct {
	fakeSCM
	files ports.SCMPRFiles
	err   error
	asked ports.SCMPRRef
}

func (f *filesSCM) PullRequestFiles(_ context.Context, ref ports.SCMPRRef) (ports.SCMPRFiles, error) {
	f.asked = ref
	return f.files, f.err
}

func remoteFilesStore() *fakeStore {
	st := newFakeStore()
	// No WorkspacePath: the worktree of a finished worker is gone.
	st.sessions["ao-1"] = domain.SessionRecord{ID: "ao-1"}
	st.prs["ao-1"] = []domain.PullRequest{{Number: 42, URL: "https://github.com/acme/repo/pull/42", Provider: "github", Host: "github.com", Repo: "acme/repo"}}
	return st
}

func TestListPRRemoteFilesReadsFromTheProviderWithoutAWorkspace(t *testing.T) {
	scm := &filesSCM{files: ports.SCMPRFiles{Files: []ports.SCMPRFile{
		{Path: "a.go", Status: "modified", Additions: 1, Deletions: 1, Patch: "@@ -1 +1 @@\n-x\n+y"},
		{Path: "new.go", Status: "added", Additions: 1, Patch: "@@ -0,0 +1 @@\n+z"},
		{Path: "gone.go", Status: "deleted", Deletions: 1, Patch: "@@ -1 +0,0 @@\n-z"},
		{Path: "moved.go", PreviousPath: "old.go", Status: "renamed", Patch: "@@ -1 +1 @@\n-a\n+b"},
		{Path: "logo.png", Status: "modified", PatchOmitted: true},
	}, Truncated: true}}
	svc := &Service{store: remoteFilesStore(), scm: scm}

	got, err := svc.ListPRRemoteFiles(context.Background(), "ao-1", 42, "")
	if err != nil {
		t.Fatal(err)
	}
	if scm.asked.Number != 42 || scm.asked.Repo.Owner != "acme" || scm.asked.Repo.Name != "repo" || scm.asked.Repo.Host != "github.com" {
		t.Fatalf("provider asked for %+v", scm.asked)
	}
	if got.SessionID != "ao-1" || !got.Truncated || len(got.Files) != 5 {
		t.Fatalf("got = %+v", got)
	}
	if want := "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-x\n+y"; got.Files[0].Patch != want {
		t.Errorf("modified patch = %q, want %q", got.Files[0].Patch, want)
	}
	if !strings.Contains(got.Files[1].Patch, "--- /dev/null\n+++ b/new.go\n") {
		t.Errorf("added patch header = %q", got.Files[1].Patch)
	}
	if !strings.Contains(got.Files[2].Patch, "--- a/gone.go\n+++ /dev/null\n") {
		t.Errorf("deleted patch header = %q", got.Files[2].Patch)
	}
	if !strings.HasPrefix(got.Files[3].Patch, "diff --git a/old.go b/moved.go\n--- a/old.go\n+++ b/moved.go\n") || got.Files[3].PreviousPath != "old.go" {
		t.Errorf("renamed file = %+v", got.Files[3])
	}
	if got.Files[4].Patch != "" || !got.Files[4].PatchOmitted {
		t.Errorf("omitted file = %+v", got.Files[4])
	}
}

func TestListPRRemoteFilesRejectsWhatItCannotAnswer(t *testing.T) {
	ctx := context.Background()
	t.Run("unknown session", func(t *testing.T) {
		svc := &Service{store: remoteFilesStore(), scm: &filesSCM{}}
		_, err := svc.ListPRRemoteFiles(ctx, "nope", 42, "")
		var apiErr *apierr.Error
		if !errors.As(err, &apiErr) || apiErr.Code != "SESSION_NOT_FOUND" {
			t.Fatalf("err = %v, want SESSION_NOT_FOUND", err)
		}
	})
	t.Run("pull request not on the session", func(t *testing.T) {
		svc := &Service{store: remoteFilesStore(), scm: &filesSCM{}}
		_, err := svc.ListPRRemoteFiles(ctx, "ao-1", 7, "")
		var apiErr *apierr.Error
		if !errors.As(err, &apiErr) || apiErr.Code != "PR_NOT_FOUND" {
			t.Fatalf("err = %v, want PR_NOT_FOUND", err)
		}
	})
	t.Run("source url picks the pull request", func(t *testing.T) {
		svc := &Service{store: remoteFilesStore(), scm: &filesSCM{}}
		_, err := svc.ListPRRemoteFiles(ctx, "ao-1", 42, "https://github.com/other/repo/pull/42")
		var apiErr *apierr.Error
		if !errors.As(err, &apiErr) || apiErr.Code != "PR_NOT_FOUND" {
			t.Fatalf("err = %v, want PR_NOT_FOUND", err)
		}
	})
	t.Run("provider without the capability", func(t *testing.T) {
		svc := &Service{store: remoteFilesStore(), scm: fakeSCM{}}
		_, err := svc.ListPRRemoteFiles(ctx, "ao-1", 42, "")
		var apiErr *apierr.Error
		if !errors.As(err, &apiErr) || apiErr.Code != "PR_FILES_UNSUPPORTED" {
			t.Fatalf("err = %v, want PR_FILES_UNSUPPORTED", err)
		}
	})
	t.Run("provider says unsupported", func(t *testing.T) {
		svc := &Service{store: remoteFilesStore(), scm: &filesSCM{err: ports.ErrSCMUnsupported}}
		_, err := svc.ListPRRemoteFiles(ctx, "ao-1", 42, "")
		var apiErr *apierr.Error
		if !errors.As(err, &apiErr) || apiErr.Code != "PR_FILES_UNSUPPORTED" {
			t.Fatalf("err = %v, want PR_FILES_UNSUPPORTED", err)
		}
	})
	t.Run("provider cannot find it", func(t *testing.T) {
		svc := &Service{store: remoteFilesStore(), scm: &filesSCM{err: ports.ErrSCMNotFound}}
		if _, err := svc.ListPRRemoteFiles(ctx, "ao-1", 42, ""); !errors.Is(err, ErrPRNotFound) {
			t.Fatalf("err = %v, want ErrPRNotFound", err)
		}
	})
	t.Run("provider fails", func(t *testing.T) {
		svc := &Service{store: remoteFilesStore(), scm: &filesSCM{err: errors.New("boom")}}
		if _, err := svc.ListPRRemoteFiles(ctx, "ao-1", 42, ""); !errors.Is(err, ErrSCMUnavailable) {
			t.Fatalf("err = %v, want ErrSCMUnavailable", err)
		}
	})
}
