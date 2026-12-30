package github

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

const (
	mergedHead = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	oldTip     = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	movedTip   = "cccccccccccccccccccccccccccccccccccccccc"
)

// fakeBranch is one branch of the fake repository octocat/hello.
type fakeBranch struct {
	tip                  string // "" is a branch that does not exist
	asHead, asBase       int
	compare              string
	mutationError        string
	tipAfterError        string
	reads, deletes       int
	deletedBeforeOid     string
	deletedAfterOid      string
	deletedQualifiedName string
}

func (b *fakeBranch) serve(t *testing.T) *Provider {
	t.Helper()
	f := newFakeGH(t)
	f.on(http.MethodPost, "/graphql", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(req.Query, "updateRefs") {
			b.deletes++
			b.deletedBeforeOid, _ = req.Variables["before"].(string)
			b.deletedAfterOid, _ = req.Variables["after"].(string)
			b.deletedQualifiedName, _ = req.Variables["name"].(string)
			if b.mutationError != "" {
				b.tip = b.tipAfterError
				_ = json.NewEncoder(w).Encode(map[string]any{"errors": []any{map[string]any{"message": b.mutationError}}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"updateRefs": map[string]any{"clientMutationId": nil}}})
			return
		}
		b.reads++
		var ref any
		if b.tip != "" {
			ref = map[string]any{"target": map[string]any{"oid": b.tip}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": map[string]any{
			"id": "R_1", "defaultBranchRef": map[string]any{"name": "main"}, "ref": ref,
			"asHead": map[string]any{"totalCount": b.asHead}, "asBase": map[string]any{"totalCount": b.asBase},
		}}})
	})
	if b.compare != "" {
		f.on(http.MethodGet, "/repos/octocat/hello/compare/"+mergedHead+"..."+b.tip, func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]string{"status": b.compare})
		})
	}
	return newProviderForTest(t, f)
}

func deleteMerged(t *testing.T, b *fakeBranch, branch string) (string, error) {
	t.Helper()
	return b.serve(t).DeleteMergedBranch(ctx(), validMergeRequest().PR.Repo, branch, mergedHead)
}

func TestDeleteMergedBranch_DeletesOnlyAtTheCheckedCommit(t *testing.T) {
	b := &fakeBranch{tip: oldTip, compare: "behind"}
	kept, err := deleteMerged(t, b, "work")
	if err != nil || kept != "" {
		t.Fatalf("kept = %q, err = %v", kept, err)
	}
	if b.deletes != 1 || b.deletedBeforeOid != oldTip || b.deletedAfterOid != strings.Repeat("0", 40) || b.deletedQualifiedName != "refs/heads/work" {
		t.Fatalf("delete = %+v", b)
	}
}

func TestDeleteMergedBranch_Keeps(t *testing.T) {
	for _, tc := range []struct {
		name, branch, want string
		b                  fakeBranch
	}{
		{"commits outside", "work", "commits", fakeBranch{tip: oldTip, compare: "diverged"}},
		{"open PR from it", "work", "open pull request", fakeBranch{tip: mergedHead, asHead: 1}},
		{"open PR into it", "work", "open pull request", fakeBranch{tip: mergedHead, asBase: 1}},
		{"default branch", "main", "default branch", fakeBranch{tip: mergedHead}},
		{"refused by GitHub", "work", "protected", fakeBranch{tip: mergedHead, mutationError: "protected branch", tipAfterError: mergedHead}},
		{"refused by a ruleset", "work", "rule violations", fakeBranch{tip: mergedHead, mutationError: "Repository rule violations found", tipAfterError: mergedHead}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := tc.b
			kept, err := deleteMerged(t, &b, tc.branch)
			if err != nil || !strings.Contains(kept, tc.want) {
				t.Fatalf("kept = %q, err = %v", kept, err)
			}
		})
	}
}

func TestDeleteMergedBranch_KeepsABranchThatChangedAfterTheCheck(t *testing.T) {
	b := &fakeBranch{tip: mergedHead, mutationError: "ref is not at the expected oid", tipAfterError: movedTip}
	kept, err := deleteMerged(t, b, "work")
	if err != nil || !strings.Contains(kept, "changed") {
		t.Fatalf("kept = %q, err = %v", kept, err)
	}
}

// A repository that deletes head branches on merge leaves nothing to do, also
// when it does so between the check and the delete.
func TestDeleteMergedBranch_MissingBranchCountsAsDeleted(t *testing.T) {
	for name, b := range map[string]*fakeBranch{
		"before the check": {},
		"after the check":  {tip: mergedHead, mutationError: "reference does not exist"},
	} {
		t.Run(name, func(t *testing.T) {
			if kept, err := deleteMerged(t, b, "work"); err != nil || kept != "" {
				t.Fatalf("kept = %q, err = %v", kept, err)
			}
		})
	}
}

func TestDeleteMergedBranch_ReportsAGitHubFailure(t *testing.T) {
	f := newFakeGH(t)
	f.on(http.MethodPost, "/graphql", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})
	if _, err := newProviderForTest(t, f).DeleteMergedBranch(ctx(), validMergeRequest().PR.Repo, "work", mergedHead); err == nil {
		t.Fatal("no error")
	}
}

// GitHub also answers its own failures as a GraphQL error.
func TestDeleteMergedBranch_ReportsAnUnknownRefusalToRetry(t *testing.T) {
	b := &fakeBranch{tip: mergedHead, mutationError: "Something went wrong while executing your query.", tipAfterError: mergedHead}
	if kept, err := deleteMerged(t, b, "work"); err == nil || kept != "" {
		t.Fatalf("kept = %q, err = %v", kept, err)
	}
}

func TestMergedPR(t *testing.T) {
	f := newFakeGH(t)
	f.on(http.MethodGet, "/repos/octocat/hello/pulls/42", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"merged": true, "head": map[string]any{"sha": mergedHead}, "base": map[string]any{"ref": "main"},
		})
	})
	got, err := newProviderForTest(t, f).MergedPR(ctx(), validMergeRequest().PR)
	if err != nil || got != (ports.SCMMergedPR{Merged: true, HeadSHA: mergedHead, BaseBranch: "main"}) {
		t.Fatalf("got = %+v, err = %v", got, err)
	}
}

func TestInspectBranch_ReportsProtectionAndThePullRequestsIntoIt(t *testing.T) {
	f := newFakeGH(t)
	f.on(http.MethodPost, "/graphql", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": map[string]any{
			"defaultBranchRef": map[string]any{"name": "main"},
			"ref":              map[string]any{"target": map[string]any{"oid": oldTip}, "branchProtectionRule": map[string]any{"id": "BPR_1"}},
			"asBase": map[string]any{"totalCount": 3, "nodes": []any{
				map[string]any{"headRefName": "feat/a", "isCrossRepository": false},
				map[string]any{"headRefName": "feat/b", "isCrossRepository": true},
			}},
		}}})
	})

	got, err := newProviderForTest(t, f).InspectBranch(ctx(), validMergeRequest().PR.Repo, "feat/x")

	// The third pull request was not listed, so it counts as someone else's.
	want := ports.SCMBranch{Tip: oldTip, Protected: true, BasePRs: []string{"feat/a", "", ""}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("InspectBranch = %+v, %v; want %+v", got, err, want)
	}
}

func TestDeleteBranchAt_DeletesOnlyAtThatCommit(t *testing.T) {
	b := &fakeBranch{tip: oldTip, asHead: 1}
	kept, err := b.serve(t).DeleteBranchAt(ctx(), validMergeRequest().PR.Repo, "feat/x", oldTip)
	if err != nil || kept != "" || b.deletedBeforeOid != oldTip || b.deletedQualifiedName != "refs/heads/feat/x" {
		t.Fatalf("kept = %q, err = %v, branch = %+v", kept, err, b)
	}

	moved := &fakeBranch{tip: movedTip}
	kept, err = moved.serve(t).DeleteBranchAt(ctx(), validMergeRequest().PR.Repo, "feat/x", oldTip)
	if err != nil || kept == "" || moved.deletes != 0 {
		t.Fatalf("a moved branch: kept = %q, err = %v, deletes = %d", kept, err, moved.deletes)
	}

	gone := &fakeBranch{}
	kept, err = gone.serve(t).DeleteBranchAt(ctx(), validMergeRequest().PR.Repo, "feat/x", oldTip)
	if err != nil || kept != "" || gone.deletes != 0 {
		t.Fatalf("a branch already gone: kept = %q, err = %v", kept, err)
	}

	refused := &fakeBranch{tip: oldTip, tipAfterError: oldTip, mutationError: "Cannot delete a protected branch"}
	kept, err = refused.serve(t).DeleteBranchAt(ctx(), validMergeRequest().PR.Repo, "feat/x", oldTip)
	if err != nil || kept == "" {
		t.Fatalf("a refused delete: kept = %q, err = %v", kept, err)
	}
}
