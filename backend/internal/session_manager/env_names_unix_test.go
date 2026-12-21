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
