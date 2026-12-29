package daemon

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/review"
	reviewsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/review"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

const finalPRURL = "https://github.com/o/r/pull/9"

// finalPRProvider reports the final PR at head, as GitHub would after a merge
// the observer has not read yet.
type finalPRProvider struct {
	head string
	err  error
}

func (finalPRProvider) ParseRepository(string) (ports.SCMRepo, bool) { return ports.SCMRepo{}, false }

func (p *finalPRProvider) FetchPullRequests(context.Context, []ports.SCMPRRef) ([]ports.SCMObservation, error) {
	if p.err != nil {
		return nil, p.err
	}
	return []ports.SCMObservation{{
		Fetched: true, Provider: "github", Host: "github.com", Repo: "o/r",
		PR: ports.SCMPRObservation{URL: finalPRURL, Number: 9, Draft: true, SourceBranch: "feat/19-x", TargetBranch: "main", HeadSHA: p.head},
	}}, nil
}

func (*finalPRProvider) FetchReviewThreads(context.Context, ports.SCMPRRef) (ports.SCMReviewObservation, error) {
	return ports.SCMReviewObservation{}, nil
}

type stubReviewLauncher struct{ review.Launcher }

func (stubReviewLauncher) InterfaceMode(domain.ReviewerHarness) domain.ReviewerInterfaceMode {
	return domain.ReviewerInterfaceTUI
}

func (stubReviewLauncher) Preflight(context.Context, domain.ReviewerHarness, string, ...domain.ReviewerInterfaceMode) error {
	return nil
}

func (stubReviewLauncher) Spawn(context.Context, review.LaunchSpec) (review.LaunchResult, error) {
	return review.LaunchResult{HandleID: "reviewer"}, nil
}

func (stubReviewLauncher) Alive(context.Context, string, string) (bool, error) { return true, nil }

func finalPRReviewFixture(t *testing.T, provider *finalPRProvider) (*reviewsvc.Service, domain.SessionID) {
	t.Helper()
	ctx := context.Background()
	store, err := sqlite.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Now().UTC()
	if err := store.UpsertProject(ctx, domain.ProjectRecord{ID: "p", Path: t.TempDir(), RepoOriginURL: "https://github.com/o/r", RegisteredAt: now}); err != nil {
		t.Fatal(err)
	}
	orch, err := store.CreateSession(ctx, domain.SessionRecord{
		ProjectID: "p", Kind: domain.KindOrchestrator, Harness: domain.HarnessClaudeCode,
		Activity:  domain.Activity{State: domain.ActivityIdle, LastActivityAt: now},
		Metadata:  domain.SessionMetadata{Branch: "orchestrator/p", WorkspacePath: t.TempDir()},
		CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	stale := domain.PullRequest{
		URL: finalPRURL, Number: 9, SessionID: orch.ID, Draft: true,
		SourceBranch: "feat/19-x", TargetBranch: "main", HeadSHA: "old", UpdatedAt: now,
	}
	if err := store.WriteSCMObservation(ctx, stale, nil, nil, nil, nil, ports.ReviewWritePreserve); err != nil {
		t.Fatal(err)
	}
	sessions := sessionsvc.NewWithDeps(sessionsvc.Deps{Store: store, SCM: provider})
	engine := review.New(review.Deps{Store: store, Sessions: store, PRs: store, Projects: store, Launcher: stubReviewLauncher{}})
	return reviewsvc.New(engine, store, reviewsvc.WithPRRefresher(reviewPRRefresher{sessions: sessions})), orch.ID
}

func TestFinalPRReviewCoversTheCurrentHead(t *testing.T) {
	for name, url := range map[string]string{"named": finalPRURL, "all tracked": ""} {
		t.Run(name, func(t *testing.T) {
			service, orch := finalPRReviewFixture(t, &finalPRProvider{head: "new"})
			got, err := service.TriggerRequested(context.Background(), orch, reviewsvc.TriggerRequest{PRURL: url, Source: domain.ReviewTriggerAgent})
			if err != nil {
				t.Fatal(err)
			}
			if got.Run.TargetSHA != "new" {
				t.Fatalf("reviewed %q, want the current head", got.Run.TargetSHA)
			}
		})
	}
}

func TestFinalPRReviewDoesNotStartOnAnUnreadHead(t *testing.T) {
	for name, url := range map[string]string{"named": finalPRURL, "all tracked": ""} {
		t.Run(name, func(t *testing.T) {
			service, orch := finalPRReviewFixture(t, &finalPRProvider{err: errors.New("provider down")})
			got, err := service.TriggerRequested(context.Background(), orch, reviewsvc.TriggerRequest{PRURL: url, Source: domain.ReviewTriggerAgent})
			if !errors.Is(err, reviewsvc.ErrInvalid) {
				t.Fatalf("err = %v, result = %+v; want the trigger refused", err, got)
			}
		})
	}
}

// A final PR not linked yet is reported as such, which the orchestrator's
// instructions tell it how to handle.
func TestFinalPRReviewSaysWhenThePRIsNotLinked(t *testing.T) {
	service, orch := finalPRReviewFixture(t, &finalPRProvider{head: "new"})
	_, err := service.TriggerRequested(context.Background(), orch, reviewsvc.TriggerRequest{PRURL: "https://github.com/o/r/pull/10", Source: domain.ReviewTriggerAgent})
	if !errors.Is(err, reviewsvc.ErrInvalid) || !strings.Contains(err.Error(), "no tracked PR") {
		t.Fatalf("err = %v, want the PR reported as not tracked", err)
	}
}
