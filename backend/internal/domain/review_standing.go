package domain

import "slices"

// ReviewStanding is what AO's review passes say about one pull request at one
// head. merge-sub and the workflow node state both read it.
type ReviewStanding struct {
	// Running is true while a pass of the PR is queued, launching or running.
	Running bool
	// ChangesRequested is true while the latest verdict of any reviewer on the
	// head asks for changes: one reviewer's approval does not lift another's.
	ChangesRequested bool
	// RunningOnHead is true when one of them is reading this head.
	RunningOnHead bool
	// Approved is true when some reviewer reached a verdict on the head and
	// none of them asks for changes.
	Approved bool
}

// StandingReview reads the standing of prURL at headSHA from a session's runs,
// in any order. A session's runs cover every PR it owns, so both the URL and
// the head scope them; an unknown head matches any.
func StandingReview(runs []ReviewRun, prURL, headSHA string) ReviewStanding {
	var out ReviewStanding
	latest := map[ReviewerHarness]ReviewRun{}
	for _, run := range runs {
		if run.PRURL != prURL {
			continue
		}
		if run.Status.IsActive() {
			out.Running = true
			out.RunningOnHead = out.RunningOnHead || headSHA == "" || run.TargetSHA == headSHA
		}
		if run.Verdict != VerdictApproved && run.Verdict != VerdictChangesRequested {
			continue
		}
		if headSHA != "" && run.TargetSHA != headSHA {
			continue
		}
		cur, seen := latest[run.Harness]
		if seen && (cur.CreatedAt.After(run.CreatedAt) || cur.CreatedAt.Equal(run.CreatedAt) && cur.ID > run.ID) {
			continue
		}
		latest[run.Harness] = run
	}
	for _, run := range latest {
		if run.Verdict == VerdictChangesRequested {
			out.ChangesRequested = true
		}
	}
	out.Approved = len(latest) > 0 && !out.ChangesRequested
	return out
}

// IsIssueBranch is the one rule for "part of an issue": the base branch is the
// issue branch of one of the project's plans. Callers pass the active plans. A
// part is reviewed once, on the issue's final PR; any other base keeps the
// ordinary review rules. Names are literal: a branch may really be called
// origin/x, so callers holding a git ref turn it into a branch name first.
func IsIssueBranch(plans []WorkflowPlan, projectID ProjectID, branch string) bool {
	return branch != "" && slices.ContainsFunc(plans, func(p WorkflowPlan) bool {
		return p.ProjectID == projectID && p.IssueBranch == branch
	})
}
