package review

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// deniedRetryFixture is a worker whose reviewer is alive and whose earlier
// passes are runs.
func deniedRetryFixture(mode domain.ReviewerInterfaceMode, runs ...domain.ReviewRun) (*fakeStore, *fakeLauncher, *Engine) {
	row := domain.Review{ID: "rev-1", SessionID: "mer-1", Harness: domain.ReviewerClaudeCode, ReviewerHandleID: "review-mer-1", AgentSessionID: "old-conversation", InterfaceMode: mode}
	if mode == domain.ReviewerInterfaceChat {
		row.ReviewerHandleID, row.ProviderConversationID = "review-chat:rev-1", "old-conversation"
	}
	for i := range runs {
		started := time.Unix(int64(i), 0).UTC()
		run := &runs[i]
		run.ID, run.ReviewID, run.SessionID, run.Harness = "old-"+string(rune('a'+i)), "rev-1", "mer-1", domain.ReviewerClaudeCode
		run.PRURL, run.TargetSHA, run.CreatedAt = "https://github.com/o/r/pull/1", "sha0", started
		if run.FailureReason != domain.ReviewFailureLaunchFailed {
			run.StartedAt = &started
			if run.BatchID == "" {
				run.BatchID = "batch-" + run.ID
			}
		}
	}
	store := &fakeStore{review: &row, reviews: map[domain.ReviewerHarness]domain.Review{row.Harness: row}, runs: runs}
	launcher := &fakeLauncher{interfaceMode: mode, alive: true, handle: row.ReviewerHandleID}
	return store, launcher, newEngineForTest(store, fakeSessions{rec: liveWorker(), ok: true}, prAt("sha1"), fakeProjects{}, launcher)
}

// inBatch puts run in a named batch.
func inBatch(batch string, run domain.ReviewRun) domain.ReviewRun {
	run.BatchID = batch
	return run
}

func deniedFailure() domain.ReviewRun {
	return domain.ReviewRun{Status: domain.ReviewRunFailed, FailureReason: domain.ReviewFailureTurnEndedWithoutSubmit, DeniedCommandCount: 2, DeniedCommands: []string{"git push"}}
}

var approved = domain.ReviewRun{Status: domain.ReviewRunCompleted, Verdict: domain.VerdictApproved}

var bothReviewerModes = []domain.ReviewerInterfaceMode{domain.ReviewerInterfaceTUI, domain.ReviewerInterfaceChat}

func TestTriggerStartsFreshConversationAfterFailedPassWithDenials(t *testing.T) {
	for _, mode := range bothReviewerModes {
		for name, runs := range map[string][]domain.ReviewRun{
			"latest pass":              {deniedFailure()},
			"the retry never launched": {deniedFailure(), {Status: domain.ReviewRunFailed, FailureReason: domain.ReviewFailureLaunchFailed}},
			"sibling listed first":     {inBatch("b", deniedFailure()), inBatch("b", approved)},
			"sibling listed last":      {inBatch("b", approved), inBatch("b", deniedFailure())},
		} {
			t.Run(string(mode)+"/"+name, func(t *testing.T) {
				_, launcher, eng := deniedRetryFixture(mode, runs...)
				launcher.onSpawn = func(spec LaunchSpec) {
					if spec.AgentSessionID != "" || spec.ProviderConversationID != "" {
						t.Errorf("fresh retry resumed a conversation: %+v", spec)
					}
					if mode == domain.ReviewerInterfaceChat && launcher.destroyedHandle != "review-chat:rev-1" {
						t.Error("the live Chat was not stopped before its replacement")
					}
				}
				if _, err := trigger(context.Background(), eng, "mer-1", "", domain.AgentConfig{}); err != nil {
					t.Fatal(err)
				}
				if !launcher.spawned || launcher.notified {
					t.Fatalf("spawned=%v notified=%v, want a new reviewer", launcher.spawned, launcher.notified)
				}
			})
		}
	}
}

func TestTriggerKeepsConversationAfterAnyOtherResult(t *testing.T) {
	for _, mode := range bothReviewerModes {
		for name, runs := range map[string][]domain.ReviewRun{
			"verdict despite denials": {{Status: domain.ReviewRunCompleted, Verdict: domain.VerdictApproved, DeniedCommandCount: 3}},
			"failure without denials": {{Status: domain.ReviewRunFailed, FailureReason: domain.ReviewFailureTurnEndedWithoutSubmit}},
			"cancelled with denials":  {{Status: domain.ReviewRunCancelled, DeniedCommandCount: 1}},
			"newer successful batch":  {inBatch("a", deniedFailure()), inBatch("b", approved)},
		} {
			t.Run(string(mode)+"/"+name, func(t *testing.T) {
				_, launcher, eng := deniedRetryFixture(mode, runs...)
				if _, err := trigger(context.Background(), eng, "mer-1", "", domain.AgentConfig{}); err != nil {
					t.Fatal(err)
				}
				if launcher.spawned || !launcher.notified || launcher.destroyed {
					t.Fatalf("spawned=%v notified=%v destroyed=%v, want the live reviewer", launcher.spawned, launcher.notified, launcher.destroyed)
				}
			})
		}
	}
}

func TestTriggerForgetsNothingWhenTheFreshReviewerFailsToStart(t *testing.T) {
	for _, mode := range bothReviewerModes {
		t.Run(string(mode), func(t *testing.T) {
			store, launcher, eng := deniedRetryFixture(mode, deniedFailure())
			launcher.spawnErr = errors.New("no reviewer")
			if _, err := trigger(context.Background(), eng, "mer-1", "", domain.AgentConfig{}); err == nil {
				t.Fatal("want launch error")
			}
			if store.review.AgentSessionID != "old-conversation" {
				t.Fatalf("saved conversation = %q", store.review.AgentSessionID)
			}
		})
	}
}
