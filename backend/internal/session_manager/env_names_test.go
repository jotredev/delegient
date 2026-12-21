package sessionmanager

import (
	"bytes"
	"context"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

const (
	sentinelRoot  = "SENTINEL-ROOT-VALUE-91"
	sentinelLocal = "SENTINEL-LOCAL-VALUE-92"
	sentinelWeb   = "SENTINEL-WEB-VALUE-93"
	sentinelOther = "SENTINEL-NONENV-OK-94"
)

func sentinels() []string {
	return []string{sentinelRoot, sentinelLocal, sentinelWeb}
}

func TestProvisionWorkspaceBlocksEnvFilesAndWritesNames(t *testing.T) {
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".gitignore"), ".env*\napps/web/.env\nother.settings\n")
	writeTestFile(t, filepath.Join(project, ".worktreeinclude"), ".env*\napps/web/.env\nother.settings\n")
	runManagerGit(t, project, "add", ".gitignore", ".worktreeinclude")
	runManagerGit(t, project, "commit", "-m", "include")
	writeTestFile(t, filepath.Join(project, ".env"), "# main\nexport API_KEY="+sentinelRoot+"\n\nDB_URL = \""+sentinelRoot+"\"\n")
	writeTestFile(t, filepath.Join(project, ".env.local"), "LOCAL_TOKEN="+sentinelLocal+"\n")
	writeTestFile(t, filepath.Join(project, "apps", "web", ".env"), "WEB_SECRET="+sentinelWeb+"\n# comment "+"\n")
	writeTestFile(t, filepath.Join(project, "other.settings"), "plain="+sentinelOther)
	workspace, adapter := newIncludedWorktree(t, project)

	var logs bytes.Buffer
	manager := &Manager{workspace: adapter, logger: slog.New(slog.NewTextHandler(&logs, nil))}
	if err := manager.provisionWorkspace(context.Background(), domain.ProjectRecord{Path: project}, workspace); err != nil {
		t.Fatal(err)
	}

	for _, rel := range []string{".env", ".env.local", "apps/web/.env"} {
		if _, err := os.Lstat(filepath.Join(workspace, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Errorf("%s reached the workspace: %v", rel, err)
		}
	}
	if got, err := os.ReadFile(filepath.Join(workspace, "other.settings")); err != nil || string(got) != "plain="+sentinelOther {
		t.Fatalf("other included file = %q, %v", got, err)
	}

	names, err := os.ReadFile(filepath.Join(workspace, ".delegient", "env-names.txt"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(names), "\n")
	got := strings.Join(lines[1:], "\n")
	want := "\n# .env\nAPI_KEY\nDB_URL\n\n# .env.local\nLOCAL_TOKEN\n\n# apps/web/.env\nWEB_SECRET\n"
	if got != want {
		t.Fatalf("env-names body = %q, want %q", got, want)
	}

	// No value of any source .env* file may appear anywhere in the copy or logs.
	_ = filepath.WalkDir(workspace, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.Contains(path, string(filepath.Separator)+".git"+string(filepath.Separator)) || d.Name() == ".git" {
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		for _, s := range sentinels() {
			if bytes.Contains(data, []byte(s)) {
				t.Errorf("%s contains a .env* value", path)
			}
		}
		return nil
	})
	for _, s := range sentinels() {
		if strings.Contains(logs.String(), s) {
			t.Errorf("log contains a .env* value: %s", logs.String())
		}
	}
	if !strings.Contains(logs.String(), "apps/web/.env") {
		t.Errorf("warning does not name the blocked path: %s", logs.String())
	}

	// The names file stays out of Git.
	if out := runManagerGit(t, workspace, "check-ignore", ".delegient/env-names.txt"); strings.TrimSpace(out) != ".delegient/env-names.txt" {
		t.Fatalf("env-names.txt is not ignored: %q", out)
	}
}

func TestProvisionWorkspaceWithoutBlockedEnvWritesNoNamesFile(t *testing.T) {
	project := newManagerGitRepo(t)
	writeTestFile(t, filepath.Join(project, ".gitignore"), "other.settings\n")
	writeTestFile(t, filepath.Join(project, ".worktreeinclude"), "other.settings\n")
	runManagerGit(t, project, "add", ".gitignore", ".worktreeinclude")
	runManagerGit(t, project, "commit", "-m", "include")
	writeTestFile(t, filepath.Join(project, "other.settings"), "x")
	workspace, adapter := newIncludedWorktree(t, project)
	if err := (&Manager{workspace: adapter}).provisionWorkspace(context.Background(), domain.ProjectRecord{Path: project}, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(workspace, ".delegient", "env-names.txt")); !os.IsNotExist(err) {
		t.Fatalf("names file created without a blocked .env*: %v", err)
	}
}

func TestApplySymlinksBlocksEnvFilesAndFoldersHoldingThem(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires a host privilege outside this unit test")
	}
	project := t.TempDir()
	workspace := t.TempDir()
	writeTestFile(t, filepath.Join(project, ".env"), "ROOT="+sentinelRoot+"\n")
	writeTestFile(t, filepath.Join(project, "config", ".env.production"), "PROD="+sentinelLocal+"\n")
	writeTestFile(t, filepath.Join(project, "config", "app.json"), "{}")
	writeTestFile(t, filepath.Join(project, "shared", "cache.txt"), "ok")

	var logs bytes.Buffer
	blocked, err := applySymlinks(project, workspace, []string{".env", "config", "shared"}, slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(blocked, ",") != ".env,config/.env.production" {
		t.Fatalf("blocked = %v", blocked)
	}
	for _, rel := range []string{".env", "config"} {
		if _, err := os.Lstat(filepath.Join(workspace, rel)); !os.IsNotExist(err) {
			t.Errorf("%s was linked: %v", rel, err)
		}
	}
	info, err := os.Lstat(filepath.Join(workspace, "shared"))
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("shared was not linked: %v, %v", info, err)
	}
	for _, s := range sentinels() {
		if strings.Contains(logs.String(), s) {
			t.Errorf("warning contains a value: %s", logs.String())
		}
	}
	if !strings.Contains(logs.String(), "config") {
		t.Errorf("warning does not name the path: %s", logs.String())
	}
}

func TestEnvVariableNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	writeTestFile(t, path, "# comment\n\nA=1\nexport B=two words\n  C = 3\nexported=1\nBARE\nnot valid=1\n9X=1\nD.E-F=1\n")
	names, err := envVariableNames(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(names, ","), "A,B,C,exported,BARE,D.E-F"; got != want {
		t.Fatalf("names = %s, want %s", got, want)
	}
}
