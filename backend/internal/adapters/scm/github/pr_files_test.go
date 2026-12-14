package github

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestPullRequestFiles_ReadsFilesWithGitHubPatches(t *testing.T) {
	f := newFakeGH(t)
	f.on(http.MethodGet, "/repos/octocat/hello/pulls/7/files", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("per_page") != "100" || r.URL.Query().Get("page") != "1" {
			t.Errorf("query = %s, want per_page=100&page=1", r.URL.RawQuery)
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"filename": "a.go", "status": "modified", "additions": 2, "deletions": 1, "changes": 3, "patch": "@@ -1,2 +1,3 @@\n x\n-y\n+z\n+w"},
			{"filename": "new.go", "status": "added", "additions": 1, "deletions": 0, "changes": 1, "patch": "@@ -0,0 +1 @@\n+package a"},
			{"filename": "gone.go", "status": "removed", "additions": 0, "deletions": 4, "changes": 4, "patch": "@@ -1,4 +0,0 @@\n-a"},
			{"filename": "moved.go", "previous_filename": "old.go", "status": "renamed", "additions": 0, "deletions": 0, "changes": 0},
			{"filename": "logo.png", "status": "modified", "additions": 0, "deletions": 0, "changes": 0},
			{"filename": "big.json", "status": "modified", "additions": 9000, "deletions": 1, "changes": 9001},
		})
	})
	got, err := newProviderForTest(t, f).PullRequestFiles(ctx(), ports.SCMPRRef{Repo: stackRepo, Number: 7})
	if err != nil {
		t.Fatal(err)
	}
	if got.Truncated || len(got.Files) != 6 {
		t.Fatalf("got = %#v", got)
	}
	want := []struct {
		path, previous, status string
		omitted                bool
	}{
		{"a.go", "", "modified", false},
		{"new.go", "", "added", false},
		{"gone.go", "", "deleted", false},
		{"moved.go", "old.go", "renamed", false},
		{"logo.png", "", "modified", false},
		{"big.json", "", "modified", true},
	}
	for i, w := range want {
		file := got.Files[i]
		if file.Path != w.path || file.PreviousPath != w.previous || file.Status != w.status || file.PatchOmitted != w.omitted {
			t.Errorf("file %d = %#v, want %+v", i, file, w)
		}
	}
	if got.Files[0].Additions != 2 || got.Files[0].Deletions != 1 || got.Files[0].Patch == "" {
		t.Errorf("first file = %#v", got.Files[0])
	}
}

func TestPullRequestFiles_StopsAtTheCapAndSaysSo(t *testing.T) {
	f := newFakeGH(t)
	f.on(http.MethodGet, "/repos/octocat/hello/pulls/7/files", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("page"))
		rows := make([]map[string]any, prFilesPageSize)
		for i := range rows {
			rows[i] = map[string]any{"filename": "f" + strconv.Itoa(n) + "-" + strconv.Itoa(i), "status": "modified", "changes": 1, "additions": 1, "patch": "@@ -1 +1 @@\n+x"}
		}
		_ = json.NewEncoder(w).Encode(rows)
	})
	got, err := newProviderForTest(t, f).PullRequestFiles(ctx(), ports.SCMPRRef{Repo: stackRepo, Number: 7})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Truncated || len(got.Files) != prFilesPageSize*prFilesMaxPages {
		t.Fatalf("truncated = %v, files = %d", got.Truncated, len(got.Files))
	}
}

func TestPullRequestFiles_MissingPullRequestIsNotFound(t *testing.T) {
	f := newFakeGH(t)
	f.on(http.MethodGet, "/repos/octocat/hello/pulls/7/files", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	})
	_, err := newProviderForTest(t, f).PullRequestFiles(ctx(), ports.SCMPRRef{Repo: stackRepo, Number: 7})
	if !errors.Is(err, ports.ErrSCMNotFound) {
		t.Fatalf("err = %v, want ErrSCMNotFound", err)
	}
}

func TestPullRequestFiles_RejectsAnInvalidReference(t *testing.T) {
	if _, err := newProviderForTest(t, newFakeGH(t)).PullRequestFiles(ctx(), ports.SCMPRRef{Repo: stackRepo}); err == nil {
		t.Fatal("expected an error for pull request number 0")
	}
}
