package claudecode

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRemoveHistoriesDeletesOnlyTheConversationsOfThoseDirectories(t *testing.T) {
	root := t.TempDir()
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	path := func(parts ...string) string { return filepath.Join(append([]string{root}, parts...)...) }
	write := func(file, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	work := path("data", ".w", "delegient-2")
	other := path("data", ".w", "delegient-20")
	folder := func(config, dir string) string { return path(config, "projects", historyFolderName(dir)) }
	talk := func(config, dir, id, cwd string) string {
		file := filepath.Join(folder(config, dir), id+".jsonl")
		write(file, `{"type":"summary"}`+"\n"+`{"cwd":"`+cwd+`"}`+"\n"+`{"cwd":"`+cwd+`/sub"}`+"\n")
		return file
	}

	gone := []string{
		talk("claude", work, "a", work),
		talk("account", work, "b", work),
	}
	write(filepath.Join(folder("claude", work), "a", "subagents", "x.jsonl"), "{}")
	gone = append(gone, filepath.Join(folder("claude", work), "a"), folder("account", work))
	kept := []string{
		talk("claude", other, "c", other),
		path("claude", "settings.json"),
		path("claude", "history.jsonl"),
		filepath.Join(folder("claude", work), "memory", "MEMORY.md"),
		path("elsewhere", "d.jsonl"),
	}
	write(kept[1], "{}")
	write(kept[2], "{}")
	write(kept[3], "note")
	write(kept[4], `{"cwd":"`+work+`"}`)
	// Another path that encodes to the same folder name, and one that says nothing.
	foreign := talk("claude", work, "e", path("data", "-w", "delegient-2"))
	mute := filepath.Join(folder("claude", work), "f.jsonl")
	write(mute, `{"type":"summary"}`+"\n")
	// Links are never followed: neither a conversation nor a whole folder.
	link := filepath.Join(folder("claude", work), "g.jsonl")
	if err := os.Symlink(kept[4], link); err != nil {
		t.Fatal(err)
	}
	linkedFolder := folder("linked", work)
	if err := os.MkdirAll(filepath.Dir(linkedFolder), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path("elsewhere"), linkedFolder); err != nil {
		t.Fatal(err)
	}
	kept = append(kept, foreign, mute, link, linkedFolder)
	configs := []string{path("claude"), path("account"), path("linked"), path("missing")}
	wantKept := []string{foreign, mute, link, linkedFolder}
	slices.Sort(wantKept)

	check := func(remove bool) {
		t.Helper()
		got, err := New().RemoveHistories(configs, []string{work}, remove)
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(got)
		if !slices.Equal(got, wantKept) {
			t.Fatalf("kept = %v, want %v", got, wantKept)
		}
	}
	exists := func(file string) bool { _, err := os.Lstat(file); return err == nil }

	check(false)
	for _, file := range append(slices.Clone(gone), kept...) {
		if !exists(file) {
			t.Fatalf("a check removed %s", file)
		}
	}
	check(true)
	check(true) // repeatable
	for _, file := range gone {
		if exists(file) {
			t.Fatalf("%s was not removed", file)
		}
	}
	for _, file := range kept {
		if !exists(file) {
			t.Fatalf("%s was removed", file)
		}
	}
}
