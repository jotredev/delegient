package statemigrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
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

func TestRewriteStateFilesUpdatesJSONAndGitMetadataIdempotently(t *testing.T) {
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
	gitMeta := filepath.Join(newRoot, "repos", "repo", ".git", "worktrees", "s-1")
	if err := os.MkdirAll(gitMeta, 0o750); err != nil {
		t.Fatal(err)
	}
	gitFile := filepath.Join(newRoot, "worktrees", "s-1", ".git")
	oldGitMeta := filepath.Join(oldRoot, "repos", "repo", ".git", "worktrees", "s-1")
	if err := os.WriteFile(gitFile, []byte("gitdir: "+oldGitMeta+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitdirFile := filepath.Join(gitMeta, "gitdir")
	if err := os.WriteFile(gitdirFile, []byte(filepath.Join(oldRoot, "worktrees", "s-1", ".git")+"\n"), 0o600); err != nil {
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
	if got := string(readFile(t, gitdirFile)); got != filepath.Join(newRoot, "worktrees", "s-1", ".git")+"\n" {
		t.Fatalf("gitdir = %q", got)
	}
	if got := string(readFile(t, gitFile)); got != "gitdir: "+gitMeta+"\n" {
		t.Fatalf(".git pointer = %q", got)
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
