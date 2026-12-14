package cli

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func queueServer(t *testing.T, spawnBody string, onDelete func(*http.Request)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/projects/demo":
			_, _ = io.WriteString(w, `{"project":{"id":"demo","repo":"https://github.com/acme/repo"}}`)
		case "POST /api/v1/sessions":
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, spawnBody)
		case "GET /api/v1/projects/demo/worker-queue":
			_, _ = io.WriteString(w, `{"active":5,"limit":5,"entries":[
				{"id":7,"projectId":"demo","issueNumber":12,"displayName":"Panels","reason":"capacity","waitingOn":[],"position":1,"createdAt":"2026-12-14T09:00:00Z","active":5,"limit":5},
				{"id":8,"projectId":"demo","displayName":"Docs pass","reason":"dependencies","waitingOn":[4,5],"position":2,"createdAt":"2026-12-14T09:01:00Z","active":5,"limit":5}]}`)
		case "DELETE /api/v1/projects/demo/worker-queue/7":
			onDelete(r)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSpawnPrintsWhyTheTaskIsQueued(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
	}{
		{"capacity", `{"queued":{"id":7,"projectId":"demo","issueNumber":12,"reason":"capacity","waitingOn":[],"position":1,"createdAt":"2026-12-14T09:00:00Z","active":3,"limit":3}}`,
			"Worker limit of 3 reached; the task is queued and starts on its own when a place frees.\n"},
		{"dependencies", `{"queued":{"id":7,"projectId":"demo","issueNumber":12,"reason":"dependencies","waitingOn":[4,5],"position":1,"createdAt":"2026-12-14T09:00:00Z","active":1,"limit":3}}`,
			"The task waits for #4, #5 to be merged into the issue branch; it is queued and starts on its own.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := setConfigEnv(t)
			writeRunFileFor(t, cfg, queueServer(t, tc.body, nil))
			out, errOut, err := executeCLI(t, Deps{ProcessAlive: func(int) bool { return true }}, "spawn", "--project", "demo", "--agent", "codex", "--name", "worker", "--skip-agent-check", "--issue", "12")
			if err != nil {
				t.Fatalf("spawn: %v stderr=%s", err, errOut)
			}
			if out != tc.want {
				t.Fatalf("output = %q; want %q", out, tc.want)
			}
		})
	}
}

func TestSpawnQueueListAndRemove(t *testing.T) {
	cfg := setConfigEnv(t)
	var by []string
	writeRunFileFor(t, cfg, queueServer(t, "", func(r *http.Request) { by = append(by, r.URL.Query().Get("by")) }))
	deps := Deps{ProcessAlive: func(int) bool { return true }}
	out, errOut, err := executeCLI(t, deps, "spawn", "queue", "list", "--project", "demo")
	if err != nil {
		t.Fatalf("list: %v stderr=%s", err, errOut)
	}
	for _, want := range []string{"5 of 5 workers active, 2 queued", "7  #12  waiting for a place", `8  "Docs pass"  waiting for #4, #5`} {
		if !strings.Contains(out, want) {
			t.Fatalf("list output = %q; missing %q", out, want)
		}
	}
	t.Setenv("DELEGIENT_SESSION_ID", "demo-orch")
	if out, errOut, err = executeCLI(t, deps, "spawn", "queue", "remove", "7", "--project", "demo"); err != nil {
		t.Fatalf("remove: %v stderr=%s", err, errOut)
	}
	if out != "removed queued task 7\n" || len(by) != 1 || by[0] != "demo-orch" {
		t.Fatalf("remove output = %q, by = %v", out, by)
	}
}
