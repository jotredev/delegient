package review

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

type fakeRuleLoader struct {
	rules        []domain.ReviewRuleCheck
	err          error
	calls        int
	gotWorkspace string
	gotBaseRef   string
	gotHeadRef   string
}

func (f *fakeRuleLoader) Load(_ context.Context, workspacePath, baseRef, headRef string) ([]domain.ReviewRuleCheck, error) {
	f.calls++
	f.gotWorkspace, f.gotBaseRef, f.gotHeadRef = workspacePath, baseRef, headRef
	return f.rules, f.err
}

func prWithBase() fakePRs {
	return fakePRs{prs: []domain.PullRequest{{
		URL: "https://github.com/o/r/pull/1", Number: 1, HeadSHA: "headsha", BaseSHA: "basesha", TargetBranch: "main",
	}}}
}

func engineWithRules(store Store, prs PRs, launcher Launcher, loader RuleLoader) *Engine {
	ids := 0
	return New(Deps{
		Store: store, Sessions: fakeSessions{rec: liveWorker(), ok: true}, PRs: prs, Projects: fakeProjects{}, Launcher: launcher,
		Rules: loader,
		Clock: func() time.Time { return time.Unix(0, 0).UTC() },
		NewID: func() string { ids++; return "id-" + string(rune('0'+ids)) },
	})
}

func TestTriggerPersistsProjectRulesOnTheNewRun(t *testing.T) {
	store := &fakeStore{}
	launcher := &fakeLauncher{handle: "review-mer-1"}
	rules := []domain.ReviewRuleCheck{
		{ID: "AGENTS.md:3", Kind: domain.ReviewRuleKindProject, Source: "AGENTS.md", SourceLine: 3, Text: "r", Status: domain.ReviewRuleStatusPending},
		{ID: domain.BuiltinTestsRuleID, Kind: domain.ReviewRuleKindBuiltin, Source: "delegient", Text: "t", Status: domain.ReviewRuleStatusPending},
	}
	loader := &fakeRuleLoader{rules: rules}
	eng := engineWithRules(store, prWithBase(), launcher, loader)

	res, err := trigger(context.Background(), eng, "mer-1", "", domain.AgentConfig{})
	if err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	if len(store.runs) != 1 || len(store.runs[0].RuleChecks) != 2 || store.runs[0].RuleChecks[0].ID != "AGENTS.md:3" {
		t.Fatalf("stored run rules = %+v", store.runs)
	}
	if len(res.Run.RuleChecks) != 2 {
		t.Fatalf("result run rules = %+v", res.Run.RuleChecks)
	}
	if loader.gotBaseRef != "basesha" || loader.gotHeadRef != "headsha" || loader.gotWorkspace != "/ws/mer-1" {
		t.Fatalf("loader got workspace=%q base=%q head=%q, want the PR base commit", loader.gotWorkspace, loader.gotBaseRef, loader.gotHeadRef)
	}
}

func TestTriggerWithoutLoaderStillRecordsBuiltinTestsRule(t *testing.T) {
	store := &fakeStore{}
	eng := engineWithRules(store, prWithBase(), &fakeLauncher{handle: "h"}, nil)
	if _, err := trigger(context.Background(), eng, "mer-1", "", domain.AgentConfig{}); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	if len(store.runs) != 1 || len(store.runs[0].RuleChecks) != 1 || store.runs[0].RuleChecks[0].ID != domain.BuiltinTestsRuleID {
		t.Fatalf("rules = %+v", store.runs)
	}
}

func TestTriggerFallsBackToTargetBranchWhenBaseShaIsEmpty(t *testing.T) {
	store := &fakeStore{}
	prs := fakePRs{prs: []domain.PullRequest{{URL: "https://github.com/o/r/pull/1", Number: 1, HeadSHA: "headsha", TargetBranch: "main"}}}
	loader := &fakeRuleLoader{}
	eng := engineWithRules(store, prs, &fakeLauncher{handle: "h"}, loader)
	if _, err := trigger(context.Background(), eng, "mer-1", "", domain.AgentConfig{}); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	if loader.gotBaseRef != "origin/main" {
		t.Fatalf("base ref = %q, want origin/main", loader.gotBaseRef)
	}
}

func TestTriggerFailsWithoutBaseRef(t *testing.T) {
	store := &fakeStore{}
	launcher := &fakeLauncher{handle: "h"}
	prs := fakePRs{prs: []domain.PullRequest{{URL: "https://github.com/o/r/pull/1", Number: 1, HeadSHA: "headsha"}}}
	eng := engineWithRules(store, prs, launcher, &fakeRuleLoader{})
	_, err := trigger(context.Background(), eng, "mer-1", "", domain.AgentConfig{})
	if err == nil || !strings.Contains(err.Error(), "load project rules") {
		t.Fatalf("err = %v, want load project rules error", err)
	}
	if launcher.spawned || len(store.runs) != 0 {
		t.Fatalf("nothing may start: spawned=%v runs=%d", launcher.spawned, len(store.runs))
	}
}

func TestTriggerFailsWithoutLaunchingWhenRulesCannotBeLoaded(t *testing.T) {
	store := &fakeStore{}
	launcher := &fakeLauncher{handle: "h"}
	boom := errors.New("git exploded")
	eng := engineWithRules(store, prWithBase(), launcher, &fakeRuleLoader{err: boom})
	_, err := trigger(context.Background(), eng, "mer-1", "", domain.AgentConfig{})
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "load project rules") {
		t.Fatalf("err = %v", err)
	}
	if launcher.spawned || launcher.notified || len(store.runs) != 0 {
		t.Fatalf("launcher or store touched: %+v runs=%d", launcher, len(store.runs))
	}
}

func TestReviewQueueCarriesRulesToTasks(t *testing.T) {
	rules := []domain.ReviewRuleCheck{{ID: "AGENTS.md:3", Text: "r"}}
	queue := reviewQueue([]domain.ReviewRun{{ID: "run-1", PRURL: "u", TargetSHA: "s", RuleChecks: rules}})
	if len(queue) != 1 || len(queue[0].Rules) != 1 || queue[0].Rules[0].ID != "AGENTS.md:3" {
		t.Fatalf("queue = %+v", queue)
	}
	spec := reviewLaunchSpec(liveWorker(), domain.ReviewerClaudeCode, domain.AgentConfig{}, domain.ReviewRun{ID: "run-1", RuleChecks: rules}, queue, 0, "", "")
	if len(spec.Rules) != 1 {
		t.Fatalf("spec rules = %+v", spec.Rules)
	}
}
