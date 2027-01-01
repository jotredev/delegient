package copyenv

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The real ownership decision: a listener run from inside the copy is its own,
// one run from elsewhere is not.
func TestListenedFromInside(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the owner of a port cannot be told on Windows")
	}
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skip("lsof is not installed")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	inside, outside := filepath.Join(root, "copy", "web"), filepath.Join(root, "elsewhere")
	for _, dir := range []string{inside, outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for dir, want := range map[string]bool{inside: true, outside: false} {
		probe, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := probe.Addr().(*net.TCPAddr).Port
		_ = probe.Close()
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperApp$")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "HELPER_APP=server", "PORT="+strconv.Itoa(port))
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
		for range 200 {
			if !portFree(context.Background(), port) {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		if got := listenedFromInside(context.Background(), port, filepath.Join(root, "copy")); got != want {
			out, _ := exec.Command("lsof", "-nP", "-iTCP:"+strconv.Itoa(port)).CombinedOutput()
			t.Errorf("%s: own = %v, want %v (%s)", strings.TrimPrefix(dir, root), got, want, fmt.Sprintf("%q", out))
		}
	}
}
