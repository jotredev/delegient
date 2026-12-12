package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestListOpenPRsTargetingReturnsOnlyOpenPRsOfThatBase(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	seedProject(t, s, "repo")
	session, err := s.CreateSession(ctx, sampleRecord("repo"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	write := func(number int, target string, mutate func(*domain.PullRequest)) {
		t.Helper()
		pr := domain.PullRequest{
			URL: "https://github.com/o/r/pull/" + string(rune('0'+number)), SessionID: session.ID, Number: number,
			Provider: "github", Host: "github.com", Repo: "o/r", TargetBranch: target, UpdatedAt: now,
		}
		if mutate != nil {
			mutate(&pr)
		}
		if err := s.WriteSCMObservation(ctx, pr, nil, nil, nil, nil, ports.ReviewWritePreserve); err != nil {
			t.Fatal(err)
		}
	}
	write(1, "feat/19-x", nil)
	write(2, "feat/19-x", func(p *domain.PullRequest) { p.Draft = true })
	write(3, "feat/19-x", func(p *domain.PullRequest) { p.Merged = true })
	write(4, "main", nil)

	got, err := s.ListOpenPRsTargeting(ctx, "feat/19-x")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Number != 1 || got[1].Number != 2 || !got[1].Draft {
		t.Fatalf("open PRs targeting the issue branch = %+v", got)
	}
}
