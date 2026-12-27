//go:build !windows

package sessionmanager

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestWriteEnvNamesDoesNotBlockOnANamedPipe(t *testing.T) {
	project := newManagerGitRepo(t)
	if err := syscall.Mkfifo(filepath.Join(project, ".env"), 0o600); err != nil {
		t.Fatal(err)
	}
	workspace, adapter := newIncludedWorktree(t, project)
	done := make(chan error, 1)
	go func() {
		done <- writeEnvNames(context.Background(), domain.ProjectRecord{Path: project}, workspace, adapter, []string{".env"}, nil)
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("writeEnvNames blocked on a named pipe")
	}
	got, err := os.ReadFile(filepath.Join(workspace, ".delegient", "env-names.txt"))
	if err != nil || !strings.Contains(string(got), "# .env\n") {
		t.Fatalf("names file = %q, %v", got, err)
	}
}

// A line break in a folder name must not split the path header, or the next
// provisioning no longer recognises the file as its own listing. A folder named
// with a literal backslash and "n" must keep a header of its own.
func TestWriteEnvNamesEscapesLineBreaksInAPath(t *testing.T) {
	project := newManagerGitRepo(t)
	blocked := []string{"a\nb/.env", `a\nb/.env`, "c\rd/.env"}
	for i, key := range []string{"BROKEN", "LITERAL", "RETURN"} {
		writeTestFile(t, filepath.Join(project, blocked[i]), key+"=1\n")
	}
	workspace, adapter := newIncludedWorktree(t, project)
	for range 2 {
		if err := writeEnvNames(context.Background(), domain.ProjectRecord{Path: project}, workspace, adapter, blocked, nil); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(filepath.Join(workspace, ".delegient", "env-names.txt"))
	want := envNamesHeader + "\n\n# a\\nb/.env\nBROKEN\n\n# a\\\\nb/.env\nLITERAL\n\n# c\\rd/.env\nRETURN\n"
	if err != nil || string(got) != want {
		t.Fatalf("names file = %q, %v; want %q", got, err, want)
	}
}
