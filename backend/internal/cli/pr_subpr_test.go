package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/caller"
)

func TestPRMergeSubAndSyncPostToTheirRoutes(t *testing.T) {
	for _, tc := range []struct {
		command, path, body, want string
	}{
		{"merge-sub", "/api/v1/prs/42/merge-sub", `{"ok":true,"prNumber":42,"method":"merge"}`, "merged sub-PR #42 into its issue branch with a merge commit"},
		{"sync", "/api/v1/prs/42/sync", `{"ok":true,"prNumber":42}`, "merged the default branch into the branch of PR #42"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			cfg := setConfigEnv(t)
			t.Setenv("DELEGIENT_SESSION_ID", "orch-1")
			t.Setenv(caller.ShellTerminalEnv, "")
			var gotCaller string
			var capture reviewCapture
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotCaller = r.Header.Get(caller.Header)
				capture.method, capture.path = r.Method, r.URL.Path
				var sb strings.Builder
				buf := make([]byte, 512)
				for {
					n, err := r.Body.Read(buf)
					sb.Write(buf[:n])
					if err != nil {
						break
					}
				}
				capture.body = sb.String()
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)
			writeRunFileFor(t, cfg, srv)

			out, errOut, err := executeCLI(t, aliveDeps(), "pr", tc.command, "#42", "--url", "  "+prMergeTestURL+" ", "--expected-head-sha", prMergeTestHeadSHA)
			if err != nil {
				t.Fatalf("unexpected error: %v\nstderr=%s", err, errOut)
			}
			if capture.method != http.MethodPost || capture.path != tc.path {
				t.Fatalf("request = %s %s", capture.method, capture.path)
			}
			var req map[string]string
			if err := json.Unmarshal([]byte(capture.body), &req); err != nil {
				t.Fatal(err)
			}
			if req["prUrl"] != prMergeTestURL || req["expectedHeadSha"] != prMergeTestHeadSHA {
				t.Fatalf("body = %s", capture.body)
			}
			if gotCaller != "orch-1" {
				t.Fatalf("caller header = %q, want the session id", gotCaller)
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("stdout = %q, want %q", out, tc.want)
			}
		})
	}
}

func TestPRMergeSubAndSyncRequireURLAndHead(t *testing.T) {
	for _, command := range []string{"merge-sub", "sync"} {
		for _, args := range [][]string{
			nil,
			{"--url", prMergeTestURL},
			{"--expected-head-sha", prMergeTestHeadSHA},
			{"--url", " ", "--expected-head-sha", prMergeTestHeadSHA},
		} {
			cfg := setConfigEnv(t)
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/prs/") {
					requests.Add(1)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{}`))
			}))
			t.Cleanup(srv.Close)
			writeRunFileFor(t, cfg, srv)
			_, _, err := executeCLI(t, aliveDeps(), append([]string{"pr", command, "42"}, args...)...)
			if got := ExitCode(err); got != 2 || requests.Load() != 0 {
				t.Fatalf("%s %v: exit code = %d, requests = %d; want usage error without a request", command, args, got, requests.Load())
			}
		}
	}
}

func TestPRMergeSubSurfacesNoChecksEnvelope(t *testing.T) {
	cfg := setConfigEnv(t)
	body, _ := json.Marshal(map[string]string{"message": "No check ran on this sub-PR, so it is not merged automatically; tell the person", "code": "SUB_PR_NO_CHECKS", "requestId": "req-9"})
	srv, _ := reviewServer(t, http.StatusConflict, string(body))
	writeRunFileFor(t, cfg, srv)
	_, _, err := executeCLI(t, aliveDeps(), "pr", "merge-sub", "42", "--url", prMergeTestURL, "--expected-head-sha", prMergeTestHeadSHA)
	if got := ExitCode(err); got != 1 {
		t.Fatalf("exit code = %d, want 1; err=%v", got, err)
	}
	for _, want := range []string{"SUB_PR_NO_CHECKS", "req-9"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %q, want %q", err, want)
		}
	}
}

func TestPRSyncHelpMentionsRequiredFlags(t *testing.T) {
	setConfigEnv(t)
	out, _, err := executeCLI(t, aliveDeps(), "pr", "sync", "--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--url", "--expected-head-sha", "never rebases"} {
		if !strings.Contains(out, want) {
			t.Fatalf("help = %q, want %q", out, want)
		}
	}
}
