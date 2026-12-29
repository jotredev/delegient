package session

import (
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/pkg/contract"
)

func deriveKanbanPresentation(
	rec domain.SessionRecord,
	pendingReport bool,
	prs []domain.PRFacts,
	runs []domain.CurrentHeadReviewRun,
	interrupted bool,
	now time.Time,
	signalCapable bool,
) contract.KanbanPresentation {
	facts := toContractKanbanSessionFacts(rec, interrupted, signalCapable, pendingReport)
	facts.BackgroundTask = rec.WaitingOnBackgroundTask(now)
	return contract.DeriveKanbanPresentation(
		facts,
		toContractKanbanPRFacts(prs, runs),
		now,
		noSignalGrace,
	)
}

// toContractKanbanSessionFacts reads rec.OutputType, the persisted column
// lifecycle.Manager.ReconcileSessionOutputType maintains, as the source of
// truth for artifact-output placement rather than re-scanning the artifact
// directory on every Kanban derivation.
func toContractKanbanSessionFacts(rec domain.SessionRecord, interrupted, signalCapable, pendingReport bool) contract.KanbanSessionFacts {
	return contract.KanbanSessionFacts{
		SessionFacts:      toContractSessionFacts(rec, signalCapable),
		Interrupted:       interrupted,
		PendingReport:     pendingReport,
		HasArtifactOutput: rec.OutputType.HasArtifact(),
		AutoReview:        rec.AutoReviewEnabled,
		AutoInjectReview:  rec.AutoInjectReview,
		AutoInjectCI:      rec.AutoInjectCI,
		// Only a person's prompt resumes a done session. LatestInteractionAt
		// also counts messages from other sessions, such as an orchestrator's
		// note after the merge, which must leave the session done.
		HumanPromptAt: rec.Metadata.LatestUserPromptAt,
	}
}

// prSettledAt is when a merged or closed PR reached that state; zero while it
// is open.
func prSettledAt(pr domain.PRFacts) time.Time {
	if !pr.Merged && !pr.Closed {
		return time.Time{}
	}
	return pr.StateChangedAt
}

func toContractKanbanPRFacts(prs []domain.PRFacts, runs []domain.CurrentHeadReviewRun) []contract.KanbanPRFacts {
	byPR := make(map[string]contract.KanbanReviewRunFacts, len(runs))
	latestVerdict := make(map[string]domain.CurrentHeadReviewRun, len(runs))
	for _, run := range runs {
		facts := byPR[run.PRURL]
		facts.Present = true
		facts.Running = facts.Running || run.Status.IsActive()
		facts.Outcome = facts.Outcome || run.Verdict.Valid()
		facts.Failed = facts.Failed || run.Status == domain.ReviewRunFailed
		facts.Cancelled = facts.Cancelled || run.Status == domain.ReviewRunCancelled
		facts.RetryExhausted = facts.RetryExhausted ||
			(run.Status == domain.ReviewRunFailed && (run.AutoRetryBlocked || run.FailedAutoRuns >= domain.AutoReviewFailedRetryLimit))
		byPR[run.PRURL] = facts
		// The verdict is the latest one on the head, so worker and reviewer
		// status never disagree when passes returned different verdicts.
		if run.Verdict.Valid() {
			prior, ok := latestVerdict[run.PRURL]
			if !ok || run.CreatedAt.After(prior.CreatedAt) || (run.CreatedAt.Equal(prior.CreatedAt) && run.ID > prior.ID) {
				latestVerdict[run.PRURL] = run
			}
		}
	}
	for url, run := range latestVerdict {
		facts := byPR[url]
		facts.ChangesRequested = run.Verdict == domain.VerdictChangesRequested
		facts.Approved = run.Verdict == domain.VerdictApproved
		byPR[url] = facts
	}

	out := make([]contract.KanbanPRFacts, len(prs))
	for i, pr := range prs {
		out[i] = contract.KanbanPRFacts{
			URL:          pr.URL,
			Host:         pr.Host,
			Repo:         pr.Repo,
			Number:       pr.Number,
			Draft:        pr.Draft,
			Merged:       pr.Merged,
			Closed:       pr.Closed,
			CI:           pr.CI,
			Review:       pr.Review,
			Mergeability: pr.Mergeability,
			UpdatedAt:    pr.UpdatedAt,
			SettledAt:    prSettledAt(pr),
			ReviewRun:    byPR[pr.URL],
			ExternalReview: contract.KanbanExternalReviewFacts{
				Approved:         pr.ExternalApproved,
				ChangesRequested: pr.ExternalChangesRequested,
				Comments:         pr.ExternalComments,
			},
			StackParent: pr.StackParent,
		}
	}
	return out
}
