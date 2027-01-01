package conpty

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// The private values reach their own host's environment and nothing else: not
// its command line, not the daemon's environment, not the next host.
func TestPrivateEnvReachesOnlyItsHost(t *testing.T) {
	var argvs [][]string
	var envs []map[string]string
	r := New(Options{RunFilePath: t.TempDir() + "/running.json"})
	r.spawner = func(_ context.Context, _, _ string, argv []string, env map[string]string, _ HostOptions) (string, int, error) {
		argvs = append(argvs, argv)
		envs = append(envs, env)
		return "127.0.0.1:1", os.Getpid(), nil
	}
	create := func(id string, private map[string]string) {
		if _, err := r.Create(context.Background(), ports.RuntimeConfig{
			SessionID: domain.SessionID(id), WorkspacePath: t.TempDir(),
			Argv: []string{"sh"}, Env: map[string]string{"A": "1"}, PrivateEnv: private,
		}); err != nil {
			t.Fatal(id, err)
		}
	}
	create("one", map[string]string{"SECRET": "MARKER-host", "A": "2"})
	create("two", nil)
	if len(envs) == 0 || envs[0]["SECRET"] != "MARKER-host" || envs[0]["A"] != "1" {
		t.Fatalf("first host env = %v", envs)
	}
	if strings.Contains(strings.Join(argvs[0], " "), "MARKER") || strings.Contains(strings.Join(os.Environ(), "\n"), "MARKER") {
		t.Fatal("the value reached arguments or the daemon's environment")
	}
	if len(envs) > 1 && envs[1]["SECRET"] != "" {
		t.Fatal("another host received the value")
	}
}
