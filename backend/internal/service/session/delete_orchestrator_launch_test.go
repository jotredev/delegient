package session_test

import (
	"context"
	"errors"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	planningsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/planning"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
)

type launchInto struct{ id domain.SessionID }

func (launchInto) KillIfIdle(context.Context, domain.SessionID) (bool, error) {
	return false, nil
}

func (l launchInto) SpawnOrchestrator(context.Context, sessionsvc.SpawnOrchestratorInput) (domain.Session, error) {
	return domain.Session{SessionRecord: domain.SessionRecord{ID: l.id}}, nil
}

func (launchInto) ProjectTrackerRepo(context.Context, domain.ProjectID) (domain.TrackerRepo, error) {
	return domain.TrackerRepo{}, nil
}

func (launchInto) Spawn(context.Context, ports.SpawnConfig) (domain.Session, int, int, error) {
	return domain.Session{}, 0, 0, errors.New("no worker is launched here")
}

type mergedEverywhere struct{}

func (mergedEverywhere) ParseRepository(string) (ports.SCMRepo, bool) { return ports.SCMRepo{}, true }

func (mergedEverywhere) FetchPullRequests(_ context.Context, refs []ports.SCMPRRef) ([]ports.SCMObservation, error) {
	out := make([]ports.SCMObservation, len(refs))
	for i, ref := range refs {
		out[i] = ports.SCMObservation{Fetched: true, PR: ports.SCMPRObservation{URL: ref.URL, Merged: true}}
	}
	return out, nil
}

func TestDeletingAnOrchestratorBeforeTheFirstSweepKeepsItsPullRequests(t *testing.T) {
	for name, tc := range map[string]struct {
		silentWorker bool
		want         string
	}{
		"its pull requests merge later":           {want: "done"},
		"a worker had opened no pull request yet": {silentWorker: true, want: "ready"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			h := sessionsvc.NewDeletionHarness(t)
			lead := h.Lead()
			ideas := planningsvc.New(planningsvc.Deps{Store: h.Store, DataDir: h.DataDir})
			launcher := planningsvc.NewLauncher(ideas, planningsvc.LaunchDeps{
				Store: h.Store, Sessions: launchInto{lead}, PullRequests: mergedEverywhere{},
				Run: func(fn func()) { fn() },
			})
			h.Svc.SetLaunchKeeper(launcher)
			idea, err := ideas.CreateIdea(ctx, "mer", planningsvc.IdeaInput{Title: "Alpha", Body: "a", Complete: true}, planningsvc.Actor{})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := launcher.Launch(ctx, "mer", planningsvc.LaunchInput{IdeaIDs: []string{idea.ID}, RequestID: "r1"}); err != nil {
				t.Fatal(err)
			}
			h.PullRequest(h.Worker("Builder", lead), 1, false)
			h.PullRequest(lead, 2, false)
			if tc.silentWorker {
				h.Worker("Silent", lead)
			}

			// The person confirms what the warning lists.
			check, err := h.Svc.CheckOrchestratorDeletion(ctx, lead, nil)
			if err != nil {
				t.Fatal(err)
			}
			var accepted []string
			for _, item := range check.Pending {
				accepted = append(accepted, item.Key)
			}
			if err := h.Svc.DeleteOrchestrator(ctx, lead, sessionsvc.DeleteOrchestratorOptions{Acknowledged: accepted}); err != nil {
				t.Fatal(err)
			}
			launcher.Sweep(ctx)

			got, err := ideas.Idea(ctx, idea.ID)
			if err != nil || got.Status != tc.want {
				t.Fatalf("status = %s, %v; want %s", got.Status, err, tc.want)
			}
		})
	}
}
