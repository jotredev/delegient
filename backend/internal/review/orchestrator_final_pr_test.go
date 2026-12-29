package review_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/lifecycle"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/review"
	reviewsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/review"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

// stubLauncher stands in for the reviewer process.
type stubLauncher struct{ review.Launcher }

func (stubLauncher) InterfaceMode(domain.ReviewerHarness) domain.ReviewerInterfaceMode {
	return domain.ReviewerInterfaceTUI
}

func (stubLauncher) Preflight(context.Context, domain.ReviewerHarness, string, ...domain.ReviewerInterfaceMode) error {
	return nil
}

func (stubLauncher) Spawn(context.Context, review.LaunchSpec) (review.LaunchResult, error) {
	return review.LaunchResult{HandleID: "reviewer"}, nil
}

func (stubLauncher) Alive(context.Context, string, string) (bool, error) { return true, nil }

type recorder struct{ sent map[domain.SessionID][]string }

func (r recorder) Send(_ context.Context, id domain.SessionID, message string) error {
	r.sent[id] = append(r.sent[id], message)
	return nil
}

func TestOrchestratorReviewsItsDraftFinalPRAndHearsTheResult(t *testing.T) {
	ctx := context.Background()
	store, err := sqlite.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Now().UTC()
	if err := store.UpsertProject(ctx, domain.ProjectRecord{ID: "p", Path: t.TempDir(), RegisteredAt: now}); err != nil {
		t.Fatal(err)
	}
	orch, err := store.CreateSession(ctx, domain.SessionRecord{
		ProjectID: "p", Kind: domain.KindOrchestrator, Harness: domain.HarnessClaudeCode, AutoInjectReview: true,
		Activity:  domain.Activity{State: domain.ActivityIdle, LastActivityAt: now},
		Metadata:  domain.SessionMetadata{Branch: "orchestrator/p", WorkspacePath: t.TempDir()},
		CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	final := domain.PullRequest{
		URL: "https://github.com/o/r/pull/9", Number: 9, SessionID: orch.ID, Draft: true,
		SourceBranch: "feat/19-x", TargetBranch: "main", HeadSHA: "sha9", UpdatedAt: now,
	}
	if err := store.WriteSCMObservation(ctx, final, nil, nil, nil, nil, ports.ReviewWritePreserve); err != nil {
		t.Fatal(err)
	}

	messages := recorder{sent: map[domain.SessionID][]string{}}
	engine := review.New(review.Deps{Store: store, Sessions: store, PRs: store, Projects: store, Launcher: stubLauncher{}})
	service := reviewsvc.New(engine, store, reviewsvc.WithReviewDoneNotifier(lifecycle.New(store, messages)))

	result, err := engine.TriggerWithOptions(ctx, orch.ID, review.TriggerOptions{Source: domain.ReviewTriggerAgent, RequesterSessionID: orch.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Created || result.Run.PRURL != final.URL {
		t.Fatalf("result = %+v", result)
	}
	if _, err := service.SubmitMany(ctx, orch.ID, []reviewsvc.SubmittedReview{{
		RunID: result.Run.ID, Verdict: domain.VerdictChangesRequested, Body: "Fix the handler",
		RuleResults: []domain.ReviewRuleResult{{RuleID: domain.BuiltinTestsRuleID, Status: domain.ReviewRuleStatusPassed}},
	}}); err != nil {
		t.Fatal(err)
	}
	got := messages.sent[orch.ID]
	if len(got) != 1 || !strings.Contains(got[0], "Delegient review done: changes requested") || !strings.Contains(got[0], final.URL) {
		t.Fatalf("messages = %v", messages.sent)
	}
}
