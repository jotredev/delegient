//go:build unix

package copyenv

import (
	"context"
	"path/filepath"
	"syscall"
	"testing"
)

// A .env served by a password manager is a named pipe: opening it would block.
func TestNamedPipeIsSkippedWithoutBlocking(t *testing.T) {
	f := newFixture(t)
	if err := syscall.Mkfifo(filepath.Join(f.main, ".env"), 0o600); err != nil {
		t.Skip(err)
	}
	_, problems := f.manager.Variables(context.Background(), Input{MainRoot: f.main})
	if len(problems) != 1 || problems[0].Reason != ReasonNotFile {
		t.Fatalf("problems = %+v", problems)
	}
}
