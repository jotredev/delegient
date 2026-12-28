package contract_test

import (
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/pkg/contract"
)

// placed is the presentation a status must produce: its column always comes
// from KanbanColumnFor, so a test cannot pin a column the status disagrees with.
func placed(status contract.DisplayStatus) contract.KanbanPresentation {
	return contract.KanbanPresentation{Column: contract.KanbanColumnFor(status), DisplayStatus: status}
}

// shown drops the reviewer status so tests of the worker status and column
// compare only those two fields; reviewer status has its own tests.
func shown(p contract.KanbanPresentation) contract.KanbanPresentation {
	p.ReviewerStatus = ""
	return p
}

const testGrace = 90 * time.Second

func sessionAt(activity contract.ActivityState) contract.KanbanSessionFacts {
	return contract.KanbanSessionFacts{
		SessionFacts: contract.SessionFacts{Activity: activity},
	}
}

func interruptedAt(activity contract.ActivityState) contract.KanbanSessionFacts {
	session := sessionAt(activity)
	session.Interrupted = true
	return session
}

func TestDeriveKanbanPresentationInterruptedArtifactSession(t *testing.T) {
	t.Parallel()
	session := interruptedAt(contract.ActivityIdle)
	session.HasArtifactOutput = true
	got := contract.DeriveKanbanPresentation(session, nil, time.Unix(3600, 0), testGrace)
	if got.Column != contract.KanbanBuilding || got.DisplayStatus != contract.DisplayInterrupted {
		t.Fatalf("presentation = %+v, want %q/%q", got, contract.KanbanBuilding, contract.DisplayInterrupted)
	}
}

func TestDeriveKanbanPresentationBuilding(t *testing.T) {
	t.Parallel()
	silent := contract.SessionFacts{
		HasSignal:      false,
		SignalExpected: true,
		LastActivityAt: time.Unix(0, 0),
	}
	tests := []struct {
		name    string
		session contract.KanbanSessionFacts
		want    contract.DisplayStatus
	}{
		{"active worker is working", sessionAt(contract.ActivityActive), contract.DisplayWorking},
		{"blocked worker is blocked", sessionAt(contract.ActivityBlocked), contract.DisplayBlocked},
		{"a worker waiting on input needs input", sessionAt(contract.ActivityWaitingInput), contract.DisplayNeedsInput},
		{"exited worker has exited", sessionAt(contract.ActivityExited), contract.DisplayExited},
		{
			name:    "a silent worker past the grace period has no signal",
			session: contract.KanbanSessionFacts{SessionFacts: silent},
			want:    contract.DisplayNoSignal,
		},
		{"an idle worker is idle", sessionAt(contract.ActivityIdle), contract.DisplayIdle},
		{"an idle worker the person stopped is interrupted", interruptedAt(contract.ActivityIdle), contract.DisplayInterrupted},
		{"a new turn after an interrupt is working", interruptedAt(contract.ActivityActive), contract.DisplayWorking},
		{"an interrupted worker that exited has exited", interruptedAt(contract.ActivityExited), contract.DisplayExited},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := contract.DeriveKanbanPresentation(tc.session, nil, time.Unix(3600, 0), testGrace)
			if got.Column != contract.KanbanBuilding {
				t.Fatalf("column = %q, want %q", got.Column, contract.KanbanBuilding)
			}
			if got.DisplayStatus != tc.want {
				t.Fatalf("display status = %q, want %q", got.DisplayStatus, tc.want)
			}
		})
	}
}

// An AO changes request with auto-inject on reads "Addressing comments" only
// while the worker is busy; once it is idle the card shows the outcome it is
// sitting on, even though AO already delivered the feedback.
func TestDeriveKanbanPresentationAOChangesRequestedNeedsActiveWorker(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	for _, tc := range []struct {
		name     string
		activity contract.ActivityState
		autoFix  bool
		running  bool
		ci       contract.CIState
		noSignal bool
		want     contract.DisplayStatus
	}{
		{name: "idle worker after delivered feedback requests changes", activity: contract.ActivityIdle, autoFix: true, want: contract.DisplayChangesRequested},
		{name: "idle worker without auto fix requests changes", activity: contract.ActivityIdle, want: contract.DisplayChangesRequested},
		{name: "active worker with auto fix addresses comments", activity: contract.ActivityActive, autoFix: true, want: contract.DisplayAddressingComments},
		{name: "active worker without auto fix addresses comments", activity: contract.ActivityActive, want: contract.DisplayAddressingComments},
		{name: "a second pass still running reads as reviewing, like the reviewer", activity: contract.ActivityIdle, autoFix: true, running: true, want: contract.DisplayReviewing},
		{name: "changes requested outranks failing CI", activity: contract.ActivityIdle, autoFix: true, ci: contract.CIFailing, want: contract.DisplayChangesRequested},
		{name: "blocked worker still needs attention", activity: contract.ActivityBlocked, autoFix: true, want: contract.DisplayBlocked},
		{name: "waiting worker still needs input", activity: contract.ActivityWaitingInput, autoFix: true, want: contract.DisplayNeedsInput},
		{name: "exited worker is still exited", activity: contract.ActivityExited, autoFix: true, want: contract.DisplayExited},
		{name: "silent worker still has no signal", activity: contract.ActivityIdle, autoFix: true, noSignal: true, want: contract.DisplayNoSignal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := contract.DeriveKanbanPresentation(contract.KanbanSessionFacts{
				SessionFacts: contract.SessionFacts{
					Activity: tc.activity, HasSignal: !tc.noSignal, SignalExpected: tc.noSignal,
					LastActivityAt: now.Add(-time.Hour),
				},
				AutoInjectReview: tc.autoFix,
			}, []contract.KanbanPRFacts{{
				URL: "pr/1", CI: tc.ci,
				ReviewRun: contract.KanbanReviewRunFacts{
					Present: true, ChangesRequested: true, Outcome: true, Running: tc.running,
				},
			}}, now, time.Minute)
			if got.Column != contract.KanbanColumnFor(tc.want) || got.DisplayStatus != tc.want {
				t.Fatalf("presentation = %+v, want %s/%s", got, contract.KanbanColumnFor(tc.want), tc.want)
			}
		})
	}
}

func TestDeriveKanbanPresentationSinglePR(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		session contract.KanbanSessionFacts
		pr      contract.KanbanPRFacts
		want    contract.DisplayStatus
	}{
		// Validating: the AO-driven loop.
		{
			name: "a draft with nothing else to say is a draft",
			pr:   contract.KanbanPRFacts{URL: "pr/1", Draft: true},
			want: contract.DisplayDraft,
		},
		{
			name: "a blocked worker outranks the loop it was running",
			session: contract.KanbanSessionFacts{
				SessionFacts: contract.SessionFacts{Activity: contract.ActivityBlocked},
				AutoInjectCI: true,
			},
			pr:   contract.KanbanPRFacts{URL: "pr/1", CI: contract.CIFailing},
			want: contract.DisplayBlocked,
		},
		{
			name: "an exited worker outranks the loop it was running",
			session: contract.KanbanSessionFacts{
				SessionFacts: contract.SessionFacts{Activity: contract.ActivityExited},
				AutoInjectCI: true,
			},
			pr:   contract.KanbanPRFacts{URL: "pr/1", CI: contract.CIFailing},
			want: contract.DisplayExited,
		},
		{
			name: "failing ci with auto-fix on and worker active is being fixed",
			session: contract.KanbanSessionFacts{
				SessionFacts: contract.SessionFacts{Activity: contract.ActivityActive},
				AutoInjectCI: true,
			},
			pr:   contract.KanbanPRFacts{URL: "pr/1", CI: contract.CIFailing},
			want: contract.DisplayFixingCI,
		},
		{
			name:    "failing ci with auto-fix on but worker idle says ci failing",
			session: contract.KanbanSessionFacts{AutoInjectCI: true},
			pr:      contract.KanbanPRFacts{URL: "pr/1", CI: contract.CIFailing},
			want:    contract.DisplayCIFailing,
		},
		{
			name: "failing ci on a draft with auto-fix off still says draft",
			pr:   contract.KanbanPRFacts{URL: "pr/1", Draft: true, CI: contract.CIFailing},
			want: contract.DisplayDraft,
		},
		{
			name: "an ao changes request with auto-inject on and worker active is being addressed",
			session: contract.KanbanSessionFacts{
				SessionFacts:     contract.SessionFacts{Activity: contract.ActivityActive},
				AutoInjectReview: true,
			},
			pr: contract.KanbanPRFacts{
				URL:       "pr/1",
				ReviewRun: contract.KanbanReviewRunFacts{Present: true, ChangesRequested: true},
			},
			want: contract.DisplayAddressingComments,
		},
		{
			name:    "an ao changes request with auto-inject on but worker idle requests changes",
			session: contract.KanbanSessionFacts{AutoInjectReview: true},
			pr: contract.KanbanPRFacts{
				URL:       "pr/1",
				ReviewRun: contract.KanbanReviewRunFacts{Present: true, ChangesRequested: true},
			},
			want: contract.DisplayChangesRequested,
		},
		{
			name: "a silent worker past grace has no signal",
			session: contract.KanbanSessionFacts{
				SessionFacts: contract.SessionFacts{
					HasSignal:      false,
					SignalExpected: true,
					LastActivityAt: time.Unix(0, 0),
				},
				AutoInjectCI: true,
			},
			pr:   contract.KanbanPRFacts{URL: "pr/1", CI: contract.CIFailing},
			want: contract.DisplayNoSignal,
		},
		{
			name: "a draft stays a draft even with an ao changes request",
			pr: contract.KanbanPRFacts{
				URL:       "pr/1",
				Draft:     true,
				ReviewRun: contract.KanbanReviewRunFacts{Present: true, ChangesRequested: true},
			},
			want: contract.DisplayDraft,
		},
		{
			name:    "auto review never reviews a draft, so a draft says draft",
			session: contract.KanbanSessionFacts{AutoReview: true},
			pr:      contract.KanbanPRFacts{URL: "pr/1", Draft: true},
			want:    contract.DisplayDraft,
		},
		{
			name: "a working worker outranks a scheduled review",
			session: contract.KanbanSessionFacts{
				SessionFacts: contract.SessionFacts{Activity: contract.ActivityActive},
				AutoReview:   true,
			},
			pr:   contract.KanbanPRFacts{URL: "pr/1"},
			want: contract.DisplayWorking,
		},
		{
			name:    "auto review with no pass on this head has one scheduled",
			session: contract.KanbanSessionFacts{AutoReview: true},
			pr:      contract.KanbanPRFacts{URL: "pr/1"},
			want:    contract.DisplayAwaitingReview,
		},
		{
			name: "a pass in flight is reviewing",
			pr: contract.KanbanPRFacts{
				URL:       "pr/1",
				ReviewRun: contract.KanbanReviewRunFacts{Present: true, Running: true},
			},
			want: contract.DisplayReviewing,
		},
		{
			name:    "a failed pass with retries left is retrying",
			session: contract.KanbanSessionFacts{AutoReview: true},
			pr: contract.KanbanPRFacts{
				URL:       "pr/1",
				ReviewRun: contract.KanbanReviewRunFacts{Present: true, Failed: true},
			},
			want: contract.DisplayRetryingReview,
		},
		{
			name:    "a failed pass with no retries left is validating and failed",
			session: contract.KanbanSessionFacts{AutoReview: true},
			pr: contract.KanbanPRFacts{
				URL:       "pr/1",
				ReviewRun: contract.KanbanReviewRunFacts{Present: true, Failed: true, RetryExhausted: true},
			},
			want: contract.DisplayReviewFailed,
		},
		{
			name: "a cancelled pass without auto review is the person's review",
			pr: contract.KanbanPRFacts{
				URL:       "pr/1",
				ReviewRun: contract.KanbanReviewRunFacts{Present: true, Cancelled: true},
			},
			want: contract.DisplayYourReview,
		},
		{
			name:    "a cancelled pass under auto review is validating and cancelled",
			session: contract.KanbanSessionFacts{AutoReview: true},
			pr: contract.KanbanPRFacts{
				URL:       "pr/1",
				ReviewRun: contract.KanbanReviewRunFacts{Present: true, Cancelled: true},
			},
			want: contract.DisplayReviewCancelled,
		},

		// In review: the loop seen from the person's side.
		{
			name: "an open pr nobody is handling is the person's review when auto review is off",
			pr:   contract.KanbanPRFacts{URL: "pr/1"},
			want: contract.DisplayYourReview,
		},
		{
			name:    "an open pr with auto review on and nothing run yet is awaiting review",
			session: contract.KanbanSessionFacts{AutoReview: true},
			pr:      contract.KanbanPRFacts{URL: "pr/1"},
			want:    contract.DisplayAwaitingReview,
		},
		{
			name: "auto review off and ci still pending is checking, not the person's review",
			pr:   contract.KanbanPRFacts{URL: "pr/1", CI: contract.CIPending},
			want: contract.DisplayChecking,
		},
		{
			name:    "a working worker outranks an open review",
			session: sessionAt(contract.ActivityActive),
			pr:      contract.KanbanPRFacts{URL: "pr/1"},
			want:    contract.DisplayWorking,
		},
		{
			name:    "a worker waiting on input needs input while in review",
			session: sessionAt(contract.ActivityWaitingInput),
			pr:      contract.KanbanPRFacts{URL: "pr/1"},
			want:    contract.DisplayNeedsInput,
		},
		{
			name: "merge conflicts are reported while awaiting review",
			pr:   contract.KanbanPRFacts{URL: "pr/1", Mergeability: contract.MergeConflicting},
			want: contract.DisplayMergeConflicts,
		},
		{
			name: "an approved pr with merge conflicts is in review with merge conflicts",
			pr: contract.KanbanPRFacts{
				URL:            "pr/1",
				Review:         contract.ReviewApproved,
				Mergeability:   contract.MergeConflicting,
				ExternalReview: contract.KanbanExternalReviewFacts{Approved: true},
			},
			want: contract.DisplayMergeConflicts,
		},
		{
			name: "an ao changes request with no ao loop is validating",
			pr: contract.KanbanPRFacts{
				URL:       "pr/1",
				ReviewRun: contract.KanbanReviewRunFacts{Present: true, Outcome: true, ChangesRequested: true},
			},
			want: contract.DisplayChangesRequested,
		},
		{
			name:    "an auto review changes request without auto-inject is validating",
			session: contract.KanbanSessionFacts{AutoReview: true},
			pr: contract.KanbanPRFacts{
				URL:       "pr/1",
				ReviewRun: contract.KanbanReviewRunFacts{Present: true, Outcome: true, ChangesRequested: true},
			},
			want: contract.DisplayChangesRequested,
		},
		{
			name: "a blocked worker outranks an open review",
			session: contract.KanbanSessionFacts{
				SessionFacts: contract.SessionFacts{Activity: contract.ActivityBlocked},
			},
			pr:   contract.KanbanPRFacts{URL: "pr/1"},
			want: contract.DisplayBlocked,
		},
		{
			name: "an exited worker outranks an open review",
			session: contract.KanbanSessionFacts{
				SessionFacts: contract.SessionFacts{Activity: contract.ActivityExited},
			},
			pr:   contract.KanbanPRFacts{URL: "pr/1"},
			want: contract.DisplayExited,
		},
		{
			name: "a silent worker past grace has no signal while in review",
			session: contract.KanbanSessionFacts{
				SessionFacts: contract.SessionFacts{
					HasSignal:      false,
					SignalExpected: true,
					LastActivityAt: time.Unix(0, 0),
				},
			},
			pr:   contract.KanbanPRFacts{URL: "pr/1"},
			want: contract.DisplayNoSignal,
		},
		{
			name: "failing ci nobody is fixing says ci failing",
			pr:   contract.KanbanPRFacts{URL: "pr/1", CI: contract.CIFailing},
			want: contract.DisplayCIFailing,
		},
		{
			name: "external comments with auto-inject off are commented",
			pr: contract.KanbanPRFacts{
				URL:            "pr/1",
				ExternalReview: contract.KanbanExternalReviewFacts{Comments: true},
			},
			want: contract.DisplayCommented,
		},
		{
			name: "external comments with auto-inject on and worker active are being addressed",
			session: contract.KanbanSessionFacts{
				SessionFacts:     contract.SessionFacts{Activity: contract.ActivityActive},
				AutoInjectReview: true,
			},
			pr: contract.KanbanPRFacts{
				URL:            "pr/1",
				ExternalReview: contract.KanbanExternalReviewFacts{Comments: true},
			},
			want: contract.DisplayAddressingComments,
		},
		{
			name:    "external comments with auto-inject on but worker idle are commented",
			session: contract.KanbanSessionFacts{AutoInjectReview: true},
			pr: contract.KanbanPRFacts{
				URL:            "pr/1",
				ExternalReview: contract.KanbanExternalReviewFacts{Comments: true},
			},
			want: contract.DisplayCommented,
		},
		{
			name: "an external changes request nobody is addressing requests changes",
			pr: contract.KanbanPRFacts{
				URL:            "pr/1",
				Review:         contract.ReviewChangesRequest,
				ExternalReview: contract.KanbanExternalReviewFacts{ChangesRequested: true},
			},
			want: contract.DisplayChangesRequested,
		},
		{
			name:    "external changes request stays in review despite auto review",
			session: contract.KanbanSessionFacts{AutoReview: true},
			pr: contract.KanbanPRFacts{
				URL: "pr/1", Review: contract.ReviewChangesRequest,
				ExternalReview: contract.KanbanExternalReviewFacts{ChangesRequested: true},
			},
			want: contract.DisplayChangesRequested,
		},
		{
			name: "external changes request stays in review despite mergeable snapshot",
			pr: contract.KanbanPRFacts{
				URL: "pr/1", Review: contract.ReviewChangesRequest, Mergeability: contract.MergeMergeable,
				ExternalReview: contract.KanbanExternalReviewFacts{ChangesRequested: true},
			},
			want: contract.DisplayChangesRequested,
		},
		{
			name: "an external changes request with auto-inject on and worker active stays in review while being addressed",
			session: contract.KanbanSessionFacts{
				SessionFacts:     contract.SessionFacts{Activity: contract.ActivityActive},
				AutoInjectReview: true,
			},
			pr: contract.KanbanPRFacts{
				URL:            "pr/1",
				Review:         contract.ReviewChangesRequest,
				ExternalReview: contract.KanbanExternalReviewFacts{ChangesRequested: true},
			},
			want: contract.DisplayAddressingComments,
		},
		{
			name:    "an external changes request with auto-inject on but worker idle requests changes",
			session: contract.KanbanSessionFacts{AutoInjectReview: true},
			pr: contract.KanbanPRFacts{
				URL:            "pr/1",
				Review:         contract.ReviewChangesRequest,
				ExternalReview: contract.KanbanExternalReviewFacts{ChangesRequested: true},
			},
			want: contract.DisplayChangesRequested,
		},

		// Ready: how the pr landed, or what stands between it and the button.
		{
			name: "an approved mergeable pr is mergeable",
			pr: contract.KanbanPRFacts{
				URL: "pr/1", Review: contract.ReviewApproved, Mergeability: contract.MergeMergeable,
				ExternalReview: contract.KanbanExternalReviewFacts{Approved: true},
			},
			want: contract.DisplayMergeable,
		},
		{
			name: "an approved pr that is not mergeable is approved",
			pr: contract.KanbanPRFacts{
				URL:            "pr/1",
				Review:         contract.ReviewApproved,
				Mergeability:   contract.MergeBlocked,
				ExternalReview: contract.KanbanExternalReviewFacts{Approved: true},
			},
			want: contract.DisplayApproved,
		},
		{
			name: "an approved pr blocked by checks is in review with ci failing",
			pr: contract.KanbanPRFacts{
				URL:            "pr/1",
				Review:         contract.ReviewApproved,
				Mergeability:   contract.MergeBlocked,
				CI:             contract.CIFailing,
				ExternalReview: contract.KanbanExternalReviewFacts{Approved: true},
			},
			want: contract.DisplayCIFailing,
		},
		{
			name:    "a working worker outranks a mergeable pr",
			session: sessionAt(contract.ActivityActive),
			pr:      contract.KanbanPRFacts{URL: "pr/1", Mergeability: contract.MergeMergeable},
			want:    contract.DisplayWorking,
		},
		{
			name:    "an exited worker outranks a mergeable pr",
			session: sessionAt(contract.ActivityExited),
			pr:      contract.KanbanPRFacts{URL: "pr/1", Mergeability: contract.MergeMergeable},
			want:    contract.DisplayExited,
		},
		{
			name:    "an exited worker outranks an approved pr",
			session: sessionAt(contract.ActivityExited),
			pr: contract.KanbanPRFacts{
				URL:            "pr/1",
				Review:         contract.ReviewApproved,
				Mergeability:   contract.MergeBlocked,
				ExternalReview: contract.KanbanExternalReviewFacts{Approved: true},
			},
			want: contract.DisplayExited,
		},
		{
			name: "a silent worker outranks a mergeable pr",
			session: contract.KanbanSessionFacts{
				SessionFacts: contract.SessionFacts{
					Activity:       contract.ActivityIdle,
					SignalExpected: true,
					LastActivityAt: time.Unix(0, 0),
				},
			},
			pr:   contract.KanbanPRFacts{URL: "pr/1", Mergeability: contract.MergeMergeable},
			want: contract.DisplayNoSignal,
		},
		{
			name:    "a merged pr reports the merge after the worker exits",
			session: sessionAt(contract.ActivityExited),
			pr:      contract.KanbanPRFacts{URL: "pr/1", Merged: true},
			want:    contract.DisplayMerged,
		},
		{
			name:    "a merged pr reports the merge while the worker is still working",
			session: sessionAt(contract.ActivityActive),
			pr:      contract.KanbanPRFacts{URL: "pr/1", Merged: true},
			want:    contract.DisplayMerged,
		},
		{
			name: "a merged pr is merged",
			pr:   contract.KanbanPRFacts{URL: "pr/1", Merged: true},
			want: contract.DisplayMerged,
		},
		{
			name: "a closed pr closed without merging",
			pr:   contract.KanbanPRFacts{URL: "pr/1", Closed: true},
			want: contract.DisplayClosed,
		},
		{
			name: "a merged pr reports the merge, not its stale merge readiness",
			pr:   contract.KanbanPRFacts{URL: "pr/1", Merged: true, Mergeability: contract.MergeMergeable},
			want: contract.DisplayMerged,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := contract.DeriveKanbanPresentation(
				tc.session, []contract.KanbanPRFacts{tc.pr}, time.Unix(3600, 0), testGrace,
			)
			if got.Column != contract.KanbanColumnFor(tc.want) {
				t.Fatalf("column = %q, want %q", got.Column, contract.KanbanColumnFor(tc.want))
			}
			if got.DisplayStatus != tc.want {
				t.Fatalf("display status = %q, want %q", got.DisplayStatus, tc.want)
			}
		})
	}
}

func TestDeriveKanbanPresentationTerminatedArchives(t *testing.T) {
	t.Parallel()
	got := contract.DeriveKanbanPresentation(
		contract.KanbanSessionFacts{
			SessionFacts: contract.SessionFacts{IsTerminated: true, Activity: contract.ActivityActive},
		},
		[]contract.KanbanPRFacts{{URL: "pr/1", Merged: true}},
		time.Unix(3600, 0), testGrace,
	)
	want := placed(contract.DisplayTerminated)
	if shown(got) != want {
		t.Fatalf("presentation = %+v, want %+v", got, want)
	}
}

// A pass recorded for an earlier commit is filtered out before the reducer
// sees it, so the head it left behind reads as unreviewed rather than as a
// finished review.
func TestDeriveKanbanPresentationIgnoresAPassForAnEarlierHead(t *testing.T) {
	t.Parallel()
	got := contract.DeriveKanbanPresentation(
		contract.KanbanSessionFacts{AutoReview: true},
		[]contract.KanbanPRFacts{{URL: "pr/1"}},
		time.Unix(3600, 0), testGrace,
	)
	if got.DisplayStatus != contract.DisplayAwaitingReview {
		t.Fatalf("display status = %q, want %q", got.DisplayStatus, contract.DisplayAwaitingReview)
	}
}

// The display status must describe the PR the column was chosen from, so a
// landed PR cannot speak for a session whose other PR still needs work.
func TestDeriveKanbanPresentationSpeaksForTheChosenPR(t *testing.T) {
	t.Parallel()
	older := time.Unix(100, 0)
	newer := time.Unix(200, 0)

	t.Run("a merged pr does not hide live work", func(t *testing.T) {
		t.Parallel()
		got := contract.DeriveKanbanPresentation(
			contract.KanbanSessionFacts{
				SessionFacts: contract.SessionFacts{Activity: contract.ActivityActive},
				AutoInjectCI: true,
			},
			[]contract.KanbanPRFacts{
				{URL: "pr/1", Merged: true, UpdatedAt: newer},
				{URL: "pr/2", CI: contract.CIFailing, UpdatedAt: older},
			},
			time.Unix(3600, 0), testGrace,
		)
		want := placed(contract.DisplayFixingCI)
		if shown(got) != want {
			t.Fatalf("presentation = %+v, want %+v", got, want)
		}
	})

	t.Run("only terminal prs report the best landing", func(t *testing.T) {
		t.Parallel()
		got := contract.DeriveKanbanPresentation(
			contract.KanbanSessionFacts{},
			[]contract.KanbanPRFacts{
				{URL: "pr/1", Closed: true, UpdatedAt: older},
				{URL: "pr/2", Merged: true, UpdatedAt: newer},
			},
			time.Unix(3600, 0), testGrace,
		)
		want := placed(contract.DisplayMerged)
		if shown(got) != want {
			t.Fatalf("presentation = %+v, want %+v", got, want)
		}
	})
}

// A session is only as far along as its least ready live PR, and a PR stacked
// on another open PR is mergeable only into that PR's branch, never ready.
func TestDeriveKanbanPresentationLeastReadyPRSpeaks(t *testing.T) {
	t.Parallel()
	older := time.Unix(100, 0)
	newer := time.Unix(200, 0)
	present := func(prs ...contract.KanbanPRFacts) contract.KanbanPresentation {
		return contract.DeriveKanbanPresentation(contract.KanbanSessionFacts{}, prs, time.Unix(3600, 0), testGrace)
	}
	awaiting := func(url string, at time.Time) contract.KanbanPRFacts {
		return contract.KanbanPRFacts{URL: url, Review: contract.ReviewRequired, Mergeability: contract.MergeBlocked, CI: contract.CIPassing, UpdatedAt: at}
	}
	mergeable := func(url string, at time.Time) contract.KanbanPRFacts {
		return contract.KanbanPRFacts{
			URL: url, Review: contract.ReviewApproved, Mergeability: contract.MergeMergeable, CI: contract.CIPassing, UpdatedAt: at,
			ExternalReview: contract.KanbanExternalReviewFacts{Approved: true},
		}
	}
	stacked := func(pr contract.KanbanPRFacts, parent int) contract.KanbanPRFacts {
		pr.StackParent = parent
		return pr
	}
	approved := func(pr contract.KanbanPRFacts) contract.KanbanPRFacts {
		pr.Review = contract.ReviewApproved
		pr.ExternalReview.Approved = true
		return pr
	}
	numbered := func(pr contract.KanbanPRFacts, number int) contract.KanbanPRFacts {
		pr.Number = number
		return pr
	}
	inRepo := func(pr contract.KanbanPRFacts, repo string) contract.KanbanPRFacts {
		pr.Host, pr.Repo = "github.com", repo
		return pr
	}

	for _, tt := range []struct {
		name string
		prs  []contract.KanbanPRFacts
		want contract.KanbanPresentation
	}{
		{
			name: "two prs awaiting review and one clean pr stacked on another session's pr",
			prs: []contract.KanbanPRFacts{
				awaiting("pr/8484", older),
				awaiting("pr/8485", older),
				stacked(mergeable("pr/8487", newer), 8277),
			},
			want: placed(contract.DisplayYourReview),
		},
		{
			name: "a mergeable pr does not speak for one awaiting review",
			prs:  []contract.KanbanPRFacts{mergeable("pr/ready", newer), awaiting("pr/review", older)},
			want: placed(contract.DisplayYourReview),
		},
		{
			name: "a draft holds back a mergeable pr",
			prs:  []contract.KanbanPRFacts{mergeable("pr/ready", newer), {URL: "pr/draft", Draft: true, UpdatedAt: older}},
			want: placed(contract.DisplayDraft),
		},
		{
			name: "every live pr mergeable is ready",
			prs:  []contract.KanbanPRFacts{mergeable("pr/a", newer), mergeable("pr/b", older)},
			want: placed(contract.DisplayMergeable),
		},
		{
			name: "a lone mergeable pr stacked on an open pr waits on it",
			prs:  []contract.KanbanPRFacts{stacked(mergeable("pr/child", newer), 8530)},
			want: placed(contract.DisplayWaitingOnBasePR),
		},
		{
			name: "an approved pr stacked on an open pr waits on it",
			prs:  []contract.KanbanPRFacts{stacked(approved(mergeable("pr/child", newer)), 8530)},
			want: placed(contract.DisplayWaitingOnBasePR),
		},
		{
			name: "a stacked pr with its own failing ci reports the failure",
			prs:  []contract.KanbanPRFacts{stacked(contract.KanbanPRFacts{URL: "pr/child", CI: contract.CIFailing, UpdatedAt: newer}, 8530)},
			want: placed(contract.DisplayCIFailing),
		},
		{
			name: "a pr whose stack parent landed is ready",
			prs:  []contract.KanbanPRFacts{mergeable("pr/child", newer)},
			want: placed(contract.DisplayMergeable),
		},
		{
			name: "within review a pr that needs fixing speaks before a newer one awaiting review",
			prs:  []contract.KanbanPRFacts{awaiting("pr/review", newer), {URL: "pr/ci", CI: contract.CIFailing, UpdatedAt: older}},
			want: placed(contract.DisplayCIFailing),
		},
		{
			name: "within review a pr waiting on its parent speaks after one awaiting review",
			prs:  []contract.KanbanPRFacts{stacked(mergeable("pr/child", newer), 8277), awaiting("pr/review", older)},
			want: placed(contract.DisplayYourReview),
		},
		{
			name: "a stack the session owns is ready when its parent is mergeable",
			prs: []contract.KanbanPRFacts{
				numbered(mergeable("pr/a", older), 10),
				numbered(stacked(mergeable("pr/b", newer), 10), 11),
			},
			want: placed(contract.DisplayMergeable),
		},
		{
			name: "a stack the session owns follows its parent into review",
			prs: []contract.KanbanPRFacts{
				numbered(awaiting("pr/a", older), 10),
				numbered(stacked(mergeable("pr/b", newer), 10), 11),
			},
			want: placed(contract.DisplayYourReview),
		},
		{
			name: "a child in a stack the session owns still reports its own failing ci",
			prs: []contract.KanbanPRFacts{
				numbered(mergeable("pr/a", newer), 10),
				numbered(stacked(contract.KanbanPRFacts{URL: "pr/b", CI: contract.CIFailing, UpdatedAt: older}, 10), 11),
			},
			want: placed(contract.DisplayCIFailing),
		},
		{
			name: "a parent number the session owns in another repository is not the child's parent",
			prs: []contract.KanbanPRFacts{
				inRepo(numbered(mergeable("repo-a/12", older), 12), "acme/repo-a"),
				inRepo(numbered(stacked(mergeable("repo-b/13", newer), 12), 13), "acme/repo-b"),
			},
			want: placed(contract.DisplayWaitingOnBasePR),
		},
		{
			name: "a parent the session owns is matched regardless of repository name case",
			prs: []contract.KanbanPRFacts{
				inRepo(numbered(mergeable("pr/a", older), 10), "Acme/App"),
				inRepo(numbered(stacked(mergeable("pr/b", newer), 10), 11), "acme/app"),
			},
			want: placed(contract.DisplayMergeable),
		},
		{
			name: "a merged pr with a stack parent recorded is still merged",
			prs:  []contract.KanbanPRFacts{stacked(contract.KanbanPRFacts{URL: "pr/old", Merged: true, UpdatedAt: newer}, 8277)},
			want: placed(contract.DisplayMerged),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := present(tt.prs...); shown(got) != tt.want {
				t.Fatalf("presentation = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDeriveKanbanPresentationResumedAfterPRsSettled(t *testing.T) {
	t.Parallel()
	merged := time.Unix(1000, 0)
	before, after := merged.Add(-time.Minute), merged.Add(time.Minute)
	prompted := func(activity contract.ActivityState, at time.Time) contract.KanbanSessionFacts {
		session := sessionAt(activity)
		session.HumanPromptAt = at
		return session
	}
	done := placed(contract.DisplayMerged)
	building := func(status contract.DisplayStatus) contract.KanbanPresentation {
		return placed(status)
	}
	tests := []struct {
		name    string
		session contract.KanbanSessionFacts
		prs     []contract.KanbanPRFacts
		want    contract.KanbanPresentation
	}{
		{
			name:    "merged and untouched stays done",
			session: prompted(contract.ActivityIdle, before),
			prs:     []contract.KanbanPRFacts{{URL: "pr/1", Merged: true, SettledAt: merged}},
			want:    done,
		},
		{
			name:    "never prompted stays done",
			session: sessionAt(contract.ActivityIdle),
			prs:     []contract.KanbanPRFacts{{URL: "pr/1", Merged: true, SettledAt: merged}},
			want:    done,
		},
		{
			name:    "a prompt after the merge is building again once idle",
			session: prompted(contract.ActivityIdle, after),
			prs:     []contract.KanbanPRFacts{{URL: "pr/1", Merged: true, SettledAt: merged}},
			want:    building(contract.DisplayIdle),
		},
		{
			name:    "a resumed worker reads as working",
			session: prompted(contract.ActivityActive, after),
			prs:     []contract.KanbanPRFacts{{URL: "pr/1", Merged: true, SettledAt: merged}},
			want:    building(contract.DisplayWorking),
		},
		{
			name:    "a resumed worker waiting on input needs input",
			session: prompted(contract.ActivityWaitingInput, after),
			prs:     []contract.KanbanPRFacts{{URL: "pr/1", Merged: true, SettledAt: merged}},
			want:    building(contract.DisplayNeedsInput),
		},
		{
			name:    "a closed pr resumes the same way",
			session: prompted(contract.ActivityIdle, after),
			prs:     []contract.KanbanPRFacts{{URL: "pr/1", Closed: true, SettledAt: merged}},
			want:    building(contract.DisplayIdle),
		},
		{
			name:    "an unknown settle time keeps the session done",
			session: prompted(contract.ActivityIdle, after),
			prs:     []contract.KanbanPRFacts{{URL: "pr/1", Merged: true}},
			want:    done,
		},
		{
			name:    "a pr that merged after the prompt keeps the session done",
			session: prompted(contract.ActivityIdle, after),
			prs: []contract.KanbanPRFacts{
				{URL: "pr/1", Merged: true, SettledAt: merged},
				{URL: "pr/2", Merged: true, SettledAt: after.Add(time.Minute)},
			},
			want: done,
		},
		{
			name:    "a prompt after every pr settled resumes",
			session: prompted(contract.ActivityIdle, after.Add(2*time.Minute)),
			prs: []contract.KanbanPRFacts{
				{URL: "pr/1", Merged: true, SettledAt: merged},
				{URL: "pr/2", Closed: true, SettledAt: after.Add(time.Minute)},
			},
			want: building(contract.DisplayIdle),
		},
		{
			name: "earlier artifact output does not hold a resumed session in validating",
			session: func() contract.KanbanSessionFacts {
				session := prompted(contract.ActivityIdle, after)
				session.HasArtifactOutput = true
				return session
			}(),
			prs:  []contract.KanbanPRFacts{{URL: "pr/1", Merged: true, SettledAt: merged}},
			want: building(contract.DisplayIdle),
		},
		{
			name:    "a live pr still speaks for a resumed session",
			session: prompted(contract.ActivityIdle, after),
			prs: []contract.KanbanPRFacts{
				{URL: "pr/1", Merged: true, SettledAt: merged},
				{
					URL: "pr/2", Review: contract.ReviewApproved, Mergeability: contract.MergeMergeable,
					ExternalReview: contract.KanbanExternalReviewFacts{Approved: true},
				},
			},
			want: placed(contract.DisplayMergeable),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := contract.DeriveKanbanPresentation(tc.session, tc.prs, time.Unix(3600, 0), testGrace)
			if shown(got) != tc.want {
				t.Fatalf("presentation = %+v, want %+v", got, tc.want)
			}
		})
	}
}

type unifiedCase struct {
	name         string
	session      contract.KanbanSessionFacts
	prs          []contract.KanbanPRFacts
	wantStatus   contract.DisplayStatus
	wantReviewer contract.ReviewerStatus
}

func unifiedCases() []unifiedCase {
	older, newer := time.Unix(100, 0), time.Unix(200, 0)
	run := func(f func(*contract.KanbanReviewRunFacts)) contract.KanbanReviewRunFacts {
		r := contract.KanbanReviewRunFacts{Present: true}
		f(&r)
		return r
	}
	open := func(mod func(*contract.KanbanPRFacts)) []contract.KanbanPRFacts {
		pr := contract.KanbanPRFacts{URL: "pr/1", CI: contract.CIPassing}
		mod(&pr)
		return []contract.KanbanPRFacts{pr}
	}
	auto := contract.KanbanSessionFacts{AutoReview: true}
	active := func(s contract.KanbanSessionFacts) contract.KanbanSessionFacts {
		s.Activity = contract.ActivityActive
		return s
	}
	return []unifiedCase{
		{name: "terminated", session: contract.KanbanSessionFacts{SessionFacts: contract.SessionFacts{IsTerminated: true}}, wantStatus: contract.DisplayTerminated, wantReviewer: contract.ReviewerNoPR},
		{name: "merged", prs: []contract.KanbanPRFacts{{URL: "pr/1", Merged: true}}, wantStatus: contract.DisplayMerged, wantReviewer: contract.ReviewerNoPR},
		{name: "closed", prs: []contract.KanbanPRFacts{{URL: "pr/1", Closed: true}}, wantStatus: contract.DisplayClosed, wantReviewer: contract.ReviewerNoPR},
		{name: "blocked", session: contract.KanbanSessionFacts{SessionFacts: contract.SessionFacts{Activity: contract.ActivityBlocked}}, prs: open(func(*contract.KanbanPRFacts) {}), wantStatus: contract.DisplayBlocked, wantReviewer: contract.ReviewerScheduled},
		{name: "needs input", session: contract.KanbanSessionFacts{SessionFacts: contract.SessionFacts{Activity: contract.ActivityWaitingInput}}, wantStatus: contract.DisplayNeedsInput, wantReviewer: contract.ReviewerNoPR},
		{name: "active with failing ci and auto fix", session: contract.KanbanSessionFacts{SessionFacts: contract.SessionFacts{Activity: contract.ActivityActive}, AutoInjectCI: true}, prs: open(func(p *contract.KanbanPRFacts) { p.CI = contract.CIFailing }), wantStatus: contract.DisplayFixingCI, wantReviewer: contract.ReviewerScheduled},
		{name: "active with changes requested", session: active(contract.KanbanSessionFacts{}), prs: open(func(p *contract.KanbanPRFacts) {
			p.ReviewRun = run(func(r *contract.KanbanReviewRunFacts) { r.ChangesRequested, r.Outcome = true, true })
		}), wantStatus: contract.DisplayAddressingComments, wantReviewer: contract.ReviewerChangesRequested},
		{name: "active", session: active(auto), prs: open(func(*contract.KanbanPRFacts) {}), wantStatus: contract.DisplayWorking, wantReviewer: contract.ReviewerScheduled},
		{name: "no pr idle", wantStatus: contract.DisplayIdle, wantReviewer: contract.ReviewerNoPR},
		{name: "no pr interrupted", session: interruptedAt(contract.ActivityIdle), wantStatus: contract.DisplayInterrupted, wantReviewer: contract.ReviewerNoPR},
		{name: "no pr exited", session: sessionAt(contract.ActivityExited), wantStatus: contract.DisplayExited, wantReviewer: contract.ReviewerNoPR},
		{name: "draft", session: auto, prs: open(func(p *contract.KanbanPRFacts) { p.Draft = true }), wantStatus: contract.DisplayDraft, wantReviewer: contract.ReviewerScheduled},
		{name: "changes requested by a person", session: auto, prs: open(func(p *contract.KanbanPRFacts) { p.ExternalReview.ChangesRequested = true }), wantStatus: contract.DisplayChangesRequested, wantReviewer: contract.ReviewerScheduled},
		{name: "ci failing", session: auto, prs: open(func(p *contract.KanbanPRFacts) { p.CI = contract.CIFailing }), wantStatus: contract.DisplayCIFailing, wantReviewer: contract.ReviewerScheduled},
		{name: "merge conflicts", session: auto, prs: open(func(p *contract.KanbanPRFacts) { p.Mergeability = contract.MergeConflicting }), wantStatus: contract.DisplayMergeConflicts, wantReviewer: contract.ReviewerScheduled},
		{name: "review failed with retries used up", session: auto, prs: open(func(p *contract.KanbanPRFacts) {
			p.ReviewRun = run(func(r *contract.KanbanReviewRunFacts) { r.Failed, r.RetryExhausted = true, true })
		}), wantStatus: contract.DisplayReviewFailed, wantReviewer: contract.ReviewerFailed},
		{name: "commented", session: auto, prs: open(func(p *contract.KanbanPRFacts) { p.ExternalReview.Comments = true }), wantStatus: contract.DisplayCommented, wantReviewer: contract.ReviewerScheduled},
		{name: "your review", prs: open(func(*contract.KanbanPRFacts) {}), wantStatus: contract.DisplayYourReview, wantReviewer: contract.ReviewerScheduled},
		{name: "auto review off but ci pending is checking", prs: open(func(p *contract.KanbanPRFacts) { p.CI = contract.CIPending }), wantStatus: contract.DisplayChecking, wantReviewer: contract.ReviewerScheduled},
		{name: "reviewing", session: auto, prs: open(func(p *contract.KanbanPRFacts) {
			p.ReviewRun = run(func(r *contract.KanbanReviewRunFacts) { r.Running = true })
		}), wantStatus: contract.DisplayReviewing, wantReviewer: contract.ReviewerReviewing},
		{name: "review cancelled by hand", session: auto, prs: open(func(p *contract.KanbanPRFacts) {
			p.ReviewRun = run(func(r *contract.KanbanReviewRunFacts) { r.Cancelled = true })
		}), wantStatus: contract.DisplayReviewCancelled, wantReviewer: contract.ReviewerCancelled},
		{name: "review failed with retries left", session: auto, prs: open(func(p *contract.KanbanPRFacts) {
			p.ReviewRun = run(func(r *contract.KanbanReviewRunFacts) { r.Failed = true })
		}), wantStatus: contract.DisplayRetryingReview, wantReviewer: contract.ReviewerRetrying},
		{name: "waiting on base pr", session: auto, prs: open(func(p *contract.KanbanPRFacts) { p.StackParent = 7 }), wantStatus: contract.DisplayWaitingOnBasePR, wantReviewer: contract.ReviewerScheduled},
		{name: "checking", session: auto, prs: open(func(p *contract.KanbanPRFacts) { p.CI = contract.CIPending }), wantStatus: contract.DisplayChecking, wantReviewer: contract.ReviewerScheduled},
		{name: "mergeable after the reviewer approved", session: auto, prs: open(func(p *contract.KanbanPRFacts) {
			p.Mergeability = contract.MergeMergeable
			p.ReviewRun = run(func(r *contract.KanbanReviewRunFacts) { r.Approved, r.Outcome = true, true })
		}), wantStatus: contract.DisplayMergeable, wantReviewer: contract.ReviewerApproved},
		{name: "approved but not mergeable", session: auto, prs: open(func(p *contract.KanbanPRFacts) {
			p.Mergeability = contract.MergeBlocked
			p.ReviewRun = run(func(r *contract.KanbanReviewRunFacts) { r.Approved, r.Outcome = true, true })
		}), wantStatus: contract.DisplayApproved, wantReviewer: contract.ReviewerApproved},
		{name: "awaiting review", session: auto, prs: open(func(*contract.KanbanPRFacts) {}), wantStatus: contract.DisplayAwaitingReview, wantReviewer: contract.ReviewerScheduled},
		// An approved verdict with a later cancelled run on the same head: the
		// reviewer reads approved, so the worker must not read cancelled.
		{name: "approved then cancelled on the same head", session: auto, prs: open(func(p *contract.KanbanPRFacts) {
			p.Mergeability = contract.MergeMergeable
			p.ReviewRun = run(func(r *contract.KanbanReviewRunFacts) { r.Approved, r.Outcome, r.Cancelled = true, true, true })
		}), wantStatus: contract.DisplayMergeable, wantReviewer: contract.ReviewerApproved},
		// Review Focus 1: two live PRs, both lines come from the same governing PR.
		{name: "two live prs speak from the same one", session: auto, prs: []contract.KanbanPRFacts{
			{URL: "pr/ok", CI: contract.CIPassing, Mergeability: contract.MergeMergeable, UpdatedAt: newer, ReviewRun: run(func(r *contract.KanbanReviewRunFacts) { r.Approved, r.Outcome = true, true })},
			{URL: "pr/broken", CI: contract.CIFailing, UpdatedAt: older, ReviewRun: run(func(r *contract.KanbanReviewRunFacts) { r.ChangesRequested, r.Outcome = true, true })},
		}, wantStatus: contract.DisplayChangesRequested, wantReviewer: contract.ReviewerChangesRequested},
		// Review Focus 2: worker active while its reviewer runs.
		{name: "worker active while the reviewer runs", session: active(auto), prs: open(func(p *contract.KanbanPRFacts) {
			p.ReviewRun = run(func(r *contract.KanbanReviewRunFacts) { r.Running = true })
		}), wantStatus: contract.DisplayWorking, wantReviewer: contract.ReviewerReviewing},
		// Review Focus 3: auto review off, CI pending.
		{name: "auto review off and ci pending", prs: open(func(p *contract.KanbanPRFacts) { p.CI = contract.CIPending }), wantStatus: contract.DisplayChecking, wantReviewer: contract.ReviewerScheduled},
		// Review Focus 5: a review that just asked for changes while idle.
		{name: "changes requested just arrived", session: auto, prs: open(func(p *contract.KanbanPRFacts) {
			p.ReviewRun = run(func(r *contract.KanbanReviewRunFacts) { r.ChangesRequested, r.Outcome = true, true })
		}), wantStatus: contract.DisplayChangesRequested, wantReviewer: contract.ReviewerChangesRequested},
	}
}

func TestUnifiedPrecedence(t *testing.T) {
	t.Parallel()
	for _, tc := range unifiedCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := contract.DeriveKanbanPresentation(tc.session, tc.prs, time.Unix(3600, 0), testGrace)
			if got.DisplayStatus != tc.wantStatus || got.ReviewerStatus != tc.wantReviewer || got.Column != contract.KanbanColumnFor(tc.wantStatus) {
				t.Fatalf("presentation = %+v, want %s/%s (column %s)", got, tc.wantStatus, tc.wantReviewer, contract.KanbanColumnFor(tc.wantStatus))
			}
		})
	}
}

func TestColumnComesFromStatus(t *testing.T) {
	t.Parallel()
	want := map[contract.DisplayStatus]contract.KanbanColumn{
		contract.DisplayWorking: contract.KanbanBuilding, contract.DisplayBlocked: contract.KanbanBuilding,
		contract.DisplayNeedsInput: contract.KanbanBuilding, contract.DisplayFixingCI: contract.KanbanBuilding,
		contract.DisplayAddressingComments: contract.KanbanBuilding, contract.DisplayDraft: contract.KanbanBuilding,
		contract.DisplayIdle: contract.KanbanBuilding, contract.DisplayInterrupted: contract.KanbanBuilding,
		contract.DisplayNoSignal: contract.KanbanBuilding, contract.DisplayExited: contract.KanbanBuilding,
		contract.DisplayChecking: contract.KanbanValidating, contract.DisplayAwaitingReview: contract.KanbanValidating,
		contract.DisplayReviewing: contract.KanbanValidating, contract.DisplayChangesRequested: contract.KanbanValidating,
		contract.DisplayCIFailing: contract.KanbanValidating, contract.DisplayMergeConflicts: contract.KanbanValidating,
		contract.DisplayReviewCancelled: contract.KanbanValidating, contract.DisplayRetryingReview: contract.KanbanValidating,
		contract.DisplayWaitingOnBasePR: contract.KanbanValidating,
		contract.DisplayYourReview:      contract.KanbanNeedsReview, contract.DisplayReviewFailed: contract.KanbanNeedsReview,
		contract.DisplayCommented: contract.KanbanNeedsReview,
		contract.DisplayMergeable: contract.KanbanReady, contract.DisplayApproved: contract.KanbanReady,
		contract.DisplayMerged: contract.KanbanReady, contract.DisplayClosed: contract.KanbanReady,
		contract.DisplayTerminated: contract.KanbanArchive,
	}
	if len(want) != 27 {
		t.Fatalf("pinned table has %d rows, want 27", len(want))
	}
	for status, column := range want {
		if got := contract.KanbanColumnFor(status); got != column {
			t.Errorf("KanbanColumnFor(%q) = %q, want %q", status, got, column)
		}
	}
}

func TestReviewingInvariant(t *testing.T) {
	t.Parallel()
	for _, tc := range unifiedCases() {
		got := contract.DeriveKanbanPresentation(tc.session, tc.prs, time.Unix(3600, 0), testGrace)
		if got.DisplayStatus == contract.DisplayReviewing && got.ReviewerStatus != contract.ReviewerReviewing {
			t.Errorf("%s: status Reviewing with reviewer %q", tc.name, got.ReviewerStatus)
		}
		live := false
		for _, pr := range tc.prs {
			live = live || (!pr.Merged && !pr.Closed)
		}
		if (got.ReviewerStatus == contract.ReviewerNoPR) == live {
			t.Errorf("%s: reviewer %q but live pr = %v", tc.name, got.ReviewerStatus, live)
		}
	}
}

// TestWorkerReviewStatusesFollowTheReviewer pins the iff pairs between the
// worker's review-related statuses and the reviewer status of the same PR.
// The reverse direction only holds when nothing higher in the worker
// precedence (a draft, a failing CI, an active worker...) speaks first.
func TestWorkerReviewStatusesFollowTheReviewer(t *testing.T) {
	t.Parallel()
	pairs := []struct {
		status   contract.DisplayStatus
		reviewer contract.ReviewerStatus
	}{
		{contract.DisplayReviewing, contract.ReviewerReviewing},
		{contract.DisplayReviewCancelled, contract.ReviewerCancelled},
		{contract.DisplayRetryingReview, contract.ReviewerRetrying},
		{contract.DisplayReviewFailed, contract.ReviewerFailed},
		{contract.DisplayChangesRequested, contract.ReviewerChangesRequested},
	}
	outranks := map[contract.DisplayStatus]bool{
		contract.DisplayTerminated: true, contract.DisplayMerged: true, contract.DisplayClosed: true,
		contract.DisplayBlocked: true, contract.DisplayNeedsInput: true, contract.DisplayExited: true,
		contract.DisplayNoSignal: true, contract.DisplayWorking: true, contract.DisplayFixingCI: true,
		contract.DisplayAddressingComments: true, contract.DisplayDraft: true, contract.DisplayCIFailing: true,
		contract.DisplayMergeConflicts: true, contract.DisplayChangesRequested: true, contract.DisplayReviewFailed: true,
		contract.DisplayCommented: true, contract.DisplayYourReview: true,
	}
	for _, tc := range unifiedCases() {
		got := contract.DeriveKanbanPresentation(tc.session, tc.prs, time.Unix(3600, 0), testGrace)
		external := false
		for _, pr := range tc.prs {
			external = external || pr.ExternalReview.ChangesRequested
		}
		for _, pair := range pairs {
			if got.DisplayStatus == pair.status && got.ReviewerStatus != pair.reviewer && (pair.status != contract.DisplayChangesRequested || !external) {
				t.Errorf("%s: worker %q with reviewer %q, want reviewer %q", tc.name, got.DisplayStatus, got.ReviewerStatus, pair.reviewer)
			}
			// pair.reviewer speaks for the worker unless a higher rule
			// (excluding the pair's own status) did.
			if got.ReviewerStatus == pair.reviewer && got.DisplayStatus != pair.status && !outranks[got.DisplayStatus] && got.DisplayStatus != contract.DisplayWaitingOnBasePR && pair.status != contract.DisplayChangesRequested && pair.status != contract.DisplayReviewFailed {
				t.Errorf("%s: reviewer %q but worker %q, want %q", tc.name, got.ReviewerStatus, got.DisplayStatus, pair.status)
			}
		}
	}
}

func pendingAt(activity contract.ActivityState) contract.KanbanSessionFacts {
	session := sessionAt(activity)
	session.PendingReport = true
	return session
}

func TestDeriveKanbanPresentationPendingReportNoPR(t *testing.T) {
	t.Parallel()
	now := time.Unix(3600, 0)
	tests := []struct {
		name    string
		session contract.KanbanSessionFacts
		want    contract.DisplayStatus
	}{
		{"idle worker with a pending report needs the orchestrator", pendingAt(contract.ActivityIdle), contract.DisplayNeedsOrchestrator},
		{"active worker keeps working", pendingAt(contract.ActivityActive), contract.DisplayWorking},
		{"worker waiting on the person needs input", pendingAt(contract.ActivityWaitingInput), contract.DisplayNeedsInput},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := contract.DeriveKanbanPresentation(tc.session, nil, now, testGrace)
			if got.Column != contract.KanbanBuilding || got.DisplayStatus != tc.want {
				t.Fatalf("presentation = %+v, want building/%q", got, tc.want)
			}
		})
	}
	artifact := pendingAt(contract.ActivityIdle)
	artifact.HasArtifactOutput = true
	if got := contract.DeriveKanbanPresentation(artifact, nil, now, testGrace); got.DisplayStatus != contract.DisplayNeedsOrchestrator {
		t.Fatalf("artifact session status = %q, want Needs orchestrator", got.DisplayStatus)
	}
}

func TestDeriveKanbanPresentationPendingReportWithPR(t *testing.T) {
	t.Parallel()
	now := time.Unix(3600, 0)
	open := contract.KanbanPRFacts{URL: "u", Number: 1, CI: contract.CIPassing}
	failing := open
	failing.CI = contract.CIFailing
	changes := open
	changes.ReviewRun = contract.KanbanReviewRunFacts{Present: true, Outcome: true, ChangesRequested: true}
	merged := open
	merged.Merged = true
	tests := []struct {
		name    string
		session contract.KanbanSessionFacts
		pr      contract.KanbanPRFacts
		want    contract.DisplayStatus
	}{
		{"open PR with passing CI", pendingAt(contract.ActivityIdle), open, contract.DisplayNeedsOrchestrator},
		{"beats CI failing", pendingAt(contract.ActivityIdle), failing, contract.DisplayNeedsOrchestrator},
		{"beats changes requested", pendingAt(contract.ActivityIdle), changes, contract.DisplayNeedsOrchestrator},
		{"active worker keeps working", pendingAt(contract.ActivityActive), open, contract.DisplayWorking},
		{"waiting on the person needs input", pendingAt(contract.ActivityWaitingInput), open, contract.DisplayNeedsInput},
		{"merged stays merged", pendingAt(contract.ActivityIdle), merged, contract.DisplayMerged},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := contract.DeriveKanbanPresentation(tc.session, []contract.KanbanPRFacts{tc.pr}, now, testGrace)
			if got.DisplayStatus != tc.want {
				t.Fatalf("status = %q, want %q", got.DisplayStatus, tc.want)
			}
		})
	}
	if got := contract.KanbanColumnFor(contract.DisplayNeedsOrchestrator); got != contract.KanbanBuilding {
		t.Fatalf("column = %q, want building", got)
	}
}

// A PR keeps its review after it lands: the reviewer line must not fall back to
// «no PR» once the last PR is merged (issue #107).
func TestSettledPRKeepsItsReview(t *testing.T) {
	t.Parallel()
	approved := contract.KanbanReviewRunFacts{Present: true, Outcome: true, Approved: true}
	for _, tc := range []struct {
		name    string
		session contract.KanbanSessionFacts
		run     contract.KanbanReviewRunFacts
		want    contract.ReviewerStatus
	}{
		{name: "merged", run: approved, want: contract.ReviewerApproved},
		{name: "merged, worker still active", session: contract.KanbanSessionFacts{SessionFacts: contract.SessionFacts{Activity: contract.ActivityActive}}, run: approved, want: contract.ReviewerApproved},
		{name: "merged, session terminated", session: contract.KanbanSessionFacts{SessionFacts: contract.SessionFacts{IsTerminated: true}}, run: approved, want: contract.ReviewerApproved},
		{name: "merged without a review", want: contract.ReviewerNoPR},
	} {
		prs := []contract.KanbanPRFacts{{URL: "pr/1", Merged: true, ReviewRun: tc.run}}
		got := contract.DeriveKanbanPresentation(tc.session, prs, time.Unix(3600, 0), testGrace)
		if got.ReviewerStatus != tc.want {
			t.Errorf("%s: reviewer = %q, want %q", tc.name, got.ReviewerStatus, tc.want)
		}
	}
}
