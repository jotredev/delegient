package gitlab

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

var discardRepo = ports.SCMRepo{Provider: "gitlab", Host: "gitlab.com", Owner: "group", Name: "project", Repo: "group/project"}

func discardProvider(t *testing.T, handler http.HandlerFunc) *Provider {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	p, err := NewProvider(ProviderOptions{Token: StaticTokenSource("t"), RESTBase: server.URL, SkipTokenPreflight: true})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestInspectBranchReportsProtectionAndTheMergeRequestsIntoIt(t *testing.T) {
	p := discardProvider(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case "/projects/group%2Fproject/repository/branches/feat%2Fx":
			_ = json.NewEncoder(w).Encode(map[string]any{"commit": map[string]any{"id": "abc"}, "protected": true})
		case "/projects/group%2Fproject/merge_requests":
			if r.URL.Query().Get("target_branch") != "feat/x" || r.URL.Query().Get("state") != "opened" {
				t.Errorf("query = %s", r.URL.RawQuery)
			}
			_ = json.NewEncoder(w).Encode([]any{
				map[string]any{"source_branch": "feat/a", "source_project_id": 1, "target_project_id": 1},
				map[string]any{"source_branch": "feat/b", "source_project_id": 2, "target_project_id": 1},
			})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.EscapedPath())
		}
	})

	got, err := p.InspectBranch(context.Background(), discardRepo, "feat/x")

	want := ports.SCMBranch{Tip: "abc", Protected: true, BasePRs: []string{"feat/a", ""}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("InspectBranch = %+v, %v; want %+v", got, err, want)
	}
}

func TestInspectBranchThatIsGone(t *testing.T) {
	p := discardProvider(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })

	got, err := p.InspectBranch(context.Background(), discardRepo, "feat/x")

	if err != nil || got.Tip != "" {
		t.Fatalf("InspectBranch = %+v, %v", got, err)
	}
}

func TestDeleteBranchAtDeletesOnlyAtThatCommit(t *testing.T) {
	cases := map[string]struct {
		tip     string // "" is a branch that is gone
		status  int    // of the delete
		kept    bool
		failed  bool
		deletes int
	}{
		"at that commit": {tip: "abc", status: http.StatusNoContent, deletes: 1},
		"it moved":       {tip: "def", kept: true},
		"already gone":   {},
		"refused":        {tip: "abc", status: http.StatusForbidden, kept: true, deletes: 1},
		"server error":   {tip: "abc", status: http.StatusBadGateway, failed: true, deletes: 1},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			deletes := 0
			p := discardProvider(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodDelete:
					deletes++
					w.WriteHeader(tc.status)
				case tc.tip == "":
					w.WriteHeader(http.StatusNotFound)
				default:
					_ = json.NewEncoder(w).Encode(map[string]any{"commit": map[string]any{"id": tc.tip}})
				}
			})

			kept, err := p.DeleteBranchAt(context.Background(), discardRepo, "feat/x", "abc")

			if (kept != "") != tc.kept || (err != nil) != tc.failed || deletes != tc.deletes {
				t.Fatalf("kept = %q, err = %v, deletes = %d", kept, err, deletes)
			}
		})
	}
}
