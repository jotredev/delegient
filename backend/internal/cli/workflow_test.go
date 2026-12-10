package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const planOK = `{"plan":{"id":"plan-1","status":"running","issue":{"number":19},"nodes":[{},{}]}}`

func workflowPlanServer(t *testing.T, status int, resp string, got *capturedRequest) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got.method, got.path, got.body = r.Method, r.URL.Path, string(b)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(resp))
	}))
	t.Cleanup(srv.Close)
	return srv
}

type capturedRequest struct{ method, path, body string }

func TestWorkflowPlanPutSendsFileAndFillsIdentity(t *testing.T) {
	cfg := setConfigEnv(t)
	t.Setenv("DELEGIENT_SESSION_ID", "orch-1")
	t.Setenv("DELEGIENT_PROJECT_ID", "proj-1")
	var got capturedRequest
	writeRunFileFor(t, cfg, workflowPlanServer(t, http.StatusOK, planOK, &got))
	file := filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(file, []byte(`{"issue":{"number":19},"nodes":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out, errOut, err := executeCLI(t, aliveDeps(), "workflow", "plan", "put", "--file", file)
	if err != nil {
		t.Fatalf("unexpected error: %v\nstderr=%s", err, errOut)
	}
	if got.method != http.MethodPut || got.path != "/api/v1/workflow-plans" {
		t.Fatalf("request = %s %s", got.method, got.path)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(got.body), &body); err != nil {
		t.Fatal(err)
	}
	if body["projectId"] != "proj-1" || body["orchestratorSessionId"] != "orch-1" {
		t.Fatalf("identity not filled: %s", got.body)
	}
	if !strings.Contains(out, "registered workflow plan plan-1 for issue #19: 2 nodes, status running") {
		t.Fatalf("stdout = %q", out)
	}
}

func TestWorkflowPlanPutKeepsExplicitIdentityAndReadsStdin(t *testing.T) {
	cfg := setConfigEnv(t)
	t.Setenv("DELEGIENT_SESSION_ID", "orch-env")
	var got capturedRequest
	writeRunFileFor(t, cfg, workflowPlanServer(t, http.StatusOK, planOK, &got))
	var out, errOut bytes.Buffer
	cmd := NewRootCommand(Deps{ProcessAlive: func(int) bool { return true }, Out: &out, Err: &errOut, Sleep: func(time.Duration) {}})
	cmd.SetIn(strings.NewReader(`{"projectId":"p","orchestratorSessionId":"orch-file","nodes":[]}`))
	cmd.SetArgs([]string{"workflow", "plan", "put", "--file", "-"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(got.body), &body); err != nil {
		t.Fatal(err)
	}
	if body["projectId"] != "p" || body["orchestratorSessionId"] != "orch-file" {
		t.Fatalf("explicit identity overwritten: %s", got.body)
	}
}

func TestWorkflowPlanPutUsageErrors(t *testing.T) {
	setConfigEnv(t)
	dir := t.TempDir()
	array := filepath.Join(dir, "array.json")
	bad := filepath.Join(dir, "bad.json")
	_ = os.WriteFile(array, []byte(`[1]`), 0o600)
	_ = os.WriteFile(bad, []byte(`{nope`), 0o600)
	for name, args := range map[string][]string{
		"no file":   {"workflow", "plan", "put"},
		"array":     {"workflow", "plan", "put", "--file", array},
		"bad json":  {"workflow", "plan", "put", "--file", bad},
		"extra arg": {"workflow", "plan", "put", "--file", bad, "x"},
	} {
		_, _, err := executeCLI(t, aliveDeps(), args...)
		if got := ExitCode(err); got != 2 {
			t.Fatalf("%s: exit code = %d, want 2; err=%v", name, got, err)
		}
	}
	_, _, err := executeCLI(t, aliveDeps(), "workflow", "plan", "put", "--file", filepath.Join(dir, "missing.json"))
	if got := ExitCode(err); got != 1 {
		t.Fatalf("missing file: exit code = %d, want 1; err=%v", got, err)
	}
}

func TestWorkflowPlanPutSurfacesDaemonRejection(t *testing.T) {
	cfg := setConfigEnv(t)
	t.Setenv("DELEGIENT_SESSION_ID", "orch-1")
	var got capturedRequest
	env, _ := json.Marshal(map[string]string{"message": "dependency cycle", "code": "WORKFLOW_PLAN_INVALID", "requestId": "req-7"})
	writeRunFileFor(t, cfg, workflowPlanServer(t, http.StatusBadRequest, string(env), &got))
	_, _, err := executeCLI(t, aliveDeps(), "workflow", "plan", "put", "--file", "-")
	if got := ExitCode(err); got != 2 {
		// empty stdin is a usage error before the daemon is reached
		t.Fatalf("exit code = %d, want 2; err=%v", got, err)
	}
	file := filepath.Join(t.TempDir(), "plan.json")
	_ = os.WriteFile(file, []byte(`{"nodes":[]}`), 0o600)
	_, _, err = executeCLI(t, aliveDeps(), "workflow", "plan", "put", "--file", file)
	if got := ExitCode(err); got != 1 {
		t.Fatalf("exit code = %d, want 1; err=%v", got, err)
	}
	for _, want := range []string{"dependency cycle", "WORKFLOW_PLAN_INVALID", "req-7"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %q, want %q", err, want)
		}
	}
}

func TestWorkflowPlanPutHelpDocumentsShape(t *testing.T) {
	setConfigEnv(t)
	out, _, err := executeCLI(t, aliveDeps(), "workflow", "plan", "put", "--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--file", "dependsOn", "subIssue", "stdin", "DELEGIENT_SESSION_ID"} {
		if !strings.Contains(out, want) {
			t.Fatalf("help = %q, want %q", out, want)
		}
	}
}
