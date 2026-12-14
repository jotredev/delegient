package github

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func validUpdateBranchRequest() ports.SCMBranchUpdateRequest {
	return ports.SCMBranchUpdateRequest{
		PR:              validMergeRequest().PR,
		ExpectedHeadSHA: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
}

func TestUpdatePullRequestBranch_UsesUpdateBranchEndpointAndExpectedHead(t *testing.T) {
	f := newFakeGH(t)
	f.on(http.MethodPut, "/repos/octocat/hello/pulls/42/update-branch", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]string
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatal(err)
		}
		if body["expected_head_sha"] != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" || len(body) != 1 {
			t.Fatalf("body = %s", raw)
		}
		if strings.Contains(strings.ToLower(string(raw)), "rebase") {
			t.Fatalf("update-branch must never ask for a rebase: %s", raw)
		}
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": "Updating pull request branch."})
	})
	if err := newProviderForTest(t, f).UpdatePullRequestBranch(ctx(), validUpdateBranchRequest()); err != nil {
		t.Fatal(err)
	}
}

func TestUpdatePullRequestBranch_MapsFailures(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		message string
		want    error
	}{
		{name: "not found", status: http.StatusNotFound, message: "Not Found", want: ports.ErrSCMNotFound},
		{name: "conflicts", status: http.StatusUnprocessableEntity, message: "merge conflict between base and head", want: ports.ErrSCMNotMergeable},
		{name: "head changed", status: http.StatusUnprocessableEntity, message: "Expected head sha didn't match current head ref.", want: ports.ErrSCMHeadChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeGH(t)
			f.on(http.MethodPut, "/repos/octocat/hello/pulls/42/update-branch", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": tc.message})
			})
			err := newProviderForTest(t, f).UpdatePullRequestBranch(ctx(), validUpdateBranchRequest())
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestUpdatePullRequestBranch_RejectsIncompleteGuard(t *testing.T) {
	request := validUpdateBranchRequest()
	request.ExpectedHeadSHA = "abc"
	if err := newProviderForTest(t, newFakeGH(t)).UpdatePullRequestBranch(ctx(), request); err == nil {
		t.Fatal("update with invalid expected head succeeded")
	}
}
