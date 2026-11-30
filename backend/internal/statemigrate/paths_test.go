package statemigrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestRewriteDatabasePathsIsIdempotent(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE persisted (path TEXT, note TEXT, paths_json TEXT)`); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	oldRoot := filepath.Join(root, ".ao")
	newRoot := filepath.Join(root, ".delegient")
	legacyPaths, err := json.Marshal([]string{filepath.Join(oldRoot, "artifacts", "file.txt")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO persisted VALUES (?, ?, ?)`, filepath.Join(oldRoot, "worktrees", "s-1"), "unchanged", string(legacyPaths)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := RewriteDatabasePaths(context.Background(), db, oldRoot, newRoot); err != nil {
			t.Fatalf("RewriteDatabasePaths: %v", err)
		}
	}
	var gotPath, gotNote, gotJSON string
	if err := db.QueryRow(`SELECT path, note, paths_json FROM persisted`).Scan(&gotPath, &gotNote, &gotJSON); err != nil {
		t.Fatal(err)
	}
	currentPaths, err := json.Marshal([]string{filepath.Join(newRoot, "artifacts", "file.txt")})
	if err != nil {
		t.Fatal(err)
	}
	wantJSON := string(currentPaths)
	if gotPath != filepath.Join(newRoot, "worktrees", "s-1") || gotNote != "unchanged" || gotJSON != wantJSON {
		t.Fatalf("stored values = (%q, %q, %q), want migrated path and JSON paths with unchanged note", gotPath, gotNote, gotJSON)
	}
}

func TestRewriteStateFilesUpdatesKnownJSONIdempotently(t *testing.T) {
	root := t.TempDir()
	oldRoot := filepath.Join(root, ".ao")
	newRoot := filepath.Join(root, ".delegient")
	if err := os.MkdirAll(filepath.Join(newRoot, "worktrees", "s-1"), 0o750); err != nil {
		t.Fatal(err)
	}
	jsonFile := filepath.Join(newRoot, "app-state.json")
	contents, err := json.Marshal(map[string]any{"nested": []any{map[string]any{"workspace": filepath.Join(oldRoot, "worktrees", "s-1")}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jsonFile, contents, 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := RewriteStateFiles(newRoot, oldRoot, newRoot); err != nil {
			t.Fatalf("RewriteStateFiles: %v", err)
		}
	}
	var state map[string]any
	if err := json.Unmarshal(readFile(t, jsonFile), &state); err != nil {
		t.Fatal(err)
	}
	got := state["nested"].([]any)[0].(map[string]any)["workspace"]
	if got != filepath.Join(newRoot, "worktrees", "s-1") {
		t.Fatalf("JSON workspace = %v", got)
	}
}

func TestMigrateLegacyPathsOnceSkipsAfterSuccessAndOnlyTouchesKnownState(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dataDir := filepath.Join(root, "delegient", "data")
	legacyRoot := filepath.Join(root, "ao")
	newRoot := filepath.Join(root, "delegient")
	stateRoot := newRoot
	if err := os.MkdirAll(filepath.Join(dataDir, "worktrees", "project", "session", "src"), 0o750); err != nil {
		t.Fatal(err)
	}
	worktree := filepath.Join(dataDir, "worktrees", "project", "session")
	projectGitDir := filepath.Join(root, "projects", "repo", ".git", "worktrees", "session")
	if err := os.MkdirAll(projectGitDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, ".git"), []byte("gitdir: "+projectGitDir+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitdir := filepath.Join(projectGitDir, "gitdir")
	if err := os.WriteFile(gitdir, []byte(filepath.Join(legacyRoot, "data", "worktrees", "project", "session", ".git")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	worktreeFile := filepath.Join(worktree, "src", "user.json")
	if err := os.WriteFile(worktreeFile, []byte(`{"path":"`+filepath.Join(legacyRoot, "private")+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	knownJSON := filepath.Join(stateRoot, "app-state.json")
	if err := os.WriteFile(knownJSON, []byte(`{"path":"`+filepath.Join(legacyRoot, "artifacts")+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	unknownJSON := filepath.Join(stateRoot, "update-settings.json")
	if err := os.WriteFile(unknownJSON, []byte(`{"path":"`+filepath.Join(legacyRoot, "private")+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE sessions (workspace_path TEXT); INSERT INTO sessions VALUES (?)`, filepath.Join(legacyRoot, "data", "worktrees", "project", "session")); err != nil {
		t.Fatal(err)
	}

	if err := MigrateLegacyPathsOnce(ctx, db, dataDir, []string{stateRoot}, legacyRoot, newRoot); err != nil {
		t.Fatalf("first MigrateLegacyPathsOnce: %v", err)
	}
	if got := string(readFile(t, gitdir)); got != filepath.Join(newRoot, "data", "worktrees", "project", "session", ".git")+"\n" {
		t.Fatalf("repo gitdir = %q", got)
	}
	if got := string(readFile(t, worktreeFile)); !strings.Contains(got, legacyRoot) {
		t.Fatalf("worktree project content changed: %q", got)
	}
	if got := string(readFile(t, unknownJSON)); !strings.Contains(got, legacyRoot) {
		t.Fatalf("unknown JSON changed: %q", got)
	}
	if got := string(readFile(t, knownJSON)); !strings.Contains(got, newRoot) || strings.Contains(got, legacyRoot) {
		t.Fatalf("known state JSON = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dataDir, LegacyPathsMigrationMarker)); err != nil {
		t.Fatalf("migration marker: %v", err)
	}

	// Add legacy data after success. The second invocation must return at the
	// marker check without scanning or rewriting it.
	late := knownJSON
	if err := os.WriteFile(late, []byte(`{"path":"`+filepath.Join(legacyRoot, "late")+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyPathsOnce(ctx, db, dataDir, []string{stateRoot}, legacyRoot, newRoot); err != nil {
		t.Fatalf("second MigrateLegacyPathsOnce: %v", err)
	}
	if got := string(readFile(t, late)); !strings.Contains(got, legacyRoot) {
		t.Fatalf("second run did work after marker: %q", got)
	}
}

func TestMigrateLegacyPathsOnceDoesNotTouchLegacyStateRoot(t *testing.T) {
	root := t.TempDir()
	legacyRoot := filepath.Join(root, ".ao")
	newRoot := filepath.Join(root, ".delegient")
	if err := os.MkdirAll(legacyRoot, 0o750); err != nil {
		t.Fatal(err)
	}
	legacyJSON := filepath.Join(legacyRoot, "app-state.json")
	if err := os.WriteFile(legacyJSON, []byte(`{"path":"`+filepath.Join(legacyRoot, "saved")+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	dataDir := filepath.Join(newRoot, "data")
	if err := MigrateLegacyPathsOnce(context.Background(), db, dataDir, []string{newRoot}, legacyRoot, newRoot); err != nil {
		t.Fatal(err)
	}
	if got := string(readFile(t, legacyJSON)); !strings.Contains(got, legacyRoot) {
		t.Fatalf("legacy state root was modified: %q", got)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
