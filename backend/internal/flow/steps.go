package flow

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	prsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/pr"
)

// stepPart joins a worker's part into the issue branch. The part has no review
// of its own: the issue is reviewed once, on its final PR.
func (c *Coordinator) stepPart(ctx context.Context, w work) error {
	pr := w.pr
	if c.d.PRs == nil || !w.project.Config.AutoMergeSubPRsEnabled() || pr.Draft ||
		pr.Mergeability != domain.MergeMergeable || pr.CI != domain.CIPassing && pr.CI != domain.CIUnknown {
		return nil
	}
	_, err := c.d.PRs.MergeIssuePart(ctx, prsvc.SubPRMergeRequest{PRID: strconv.Itoa(pr.Number), PRURL: pr.URL, ExpectedHeadSHA: pr.HeadSHA})
	if !errors.Is(err, prsvc.ErrSubPRNoChecks) {
		// Not ready yet, or the head moved: the next pass looks again.
		if err != nil {
			c.d.Logger.Debug("work flow: part not joined", "pr", pr.URL, "err", err)
		}
		return nil
	}
	flow, found, err := c.d.Store.GetWorkFlow(ctx, pr.URL)
	if err != nil {
		return err
	}
	if !found {
		flow = domain.WorkFlow{PRURL: pr.URL, ProjectID: w.session.ProjectID, SessionID: w.session.ID}
	}
	w.flow = flow
	return c.stop(ctx, &w, "nochecks", "no check ran on this part, so Delegient did not join it. Review it and merge it yourself.")
}

// stepDirect follows the one pull request of an issue with one worker. The
// worker receives the review and CI feedback itself.
func (c *Coordinator) stepDirect(ctx context.Context, w *work) error {
	standing := domain.StandingReview(w.runs, w.pr.URL, w.pr.HeadSHA)
	if standing.Running {
		return nil
	}
	findings := domain.HeadFindings(w.runs, w.pr.URL, w.pr.HeadSHA)
	if standing.ChangesRequested {
		if !w.loop.Exhausted() {
			return c.checkStuck(ctx, w)
		}
		if domain.HasSevereFinding(findings) {
			return c.stopAtLimit(ctx, w, findings)
		}
	}
	return c.finish(ctx, w, standing, findings)
}

// stepFinal drives the final pull request of a split issue.
func (c *Coordinator) stepFinal(ctx context.Context, w *work) error {
	correction, err := c.correctionState(ctx, w)
	if err != nil || correction == correctionRunning {
		return err
	}
	// Reviews, corrections and notices wait until every part is in the branch.
	pending, err := c.pendingParts(ctx, w)
	if err != nil || pending {
		return err
	}
	conflicting := w.pr.Mergeability == domain.MergeConflicting
	if conflicting && c.d.PRs != nil {
		err := c.d.PRs.SyncIssueBranch(ctx, prsvc.SyncBranchRequest{PRID: strconv.Itoa(w.pr.Number), PRURL: w.pr.URL, ExpectedHeadSHA: w.pr.HeadSHA})
		switch {
		case err == nil:
			return nil
		case !errors.Is(err, prsvc.ErrSyncConflicts):
			return fmt.Errorf("sync the issue branch: %w", err)
		}
	}
	standing := domain.StandingReview(w.runs, w.pr.URL, w.pr.HeadSHA)
	if standing.Running {
		return nil
	}
	reviewed := standing.Approved || standing.ChangesRequested
	if !reviewed && !conflicting && w.project.Config.AutoReview {
		return c.requestReview(ctx, w)
	}
	findings := domain.HeadFindings(w.runs, w.pr.URL, w.pr.HeadSHA)
	if standing.ChangesRequested && w.loop.Exhausted() && domain.HasSevereFinding(findings) {
		return c.stopAtLimit(ctx, w, findings)
	}
	fix, err := c.correctionFor(ctx, w, standing, findings, conflicting)
	if err != nil {
		return err
	}
	if fix != nil {
		return c.correct(ctx, w, *fix, correction == correctionCut)
	}
	return c.finish(ctx, w, standing, findings)
}

// requestReview asks for the final review, giving up after repeated failures.
func (c *Coordinator) requestReview(ctx context.Context, w *work) error {
	if c.d.Reviews == nil {
		return nil
	}
	failed := 0
	for _, run := range w.runs {
		if run.PRURL != w.pr.URL || run.TargetSHA != w.pr.HeadSHA {
			continue
		}
		if run.Status == domain.ReviewRunCancelled {
			return nil
		}
		if run.Status == domain.ReviewRunFailed {
			failed++
			if !run.FailureReason.AutoRetryable() {
				failed = domain.AutoReviewFailedRetryLimit
			}
		}
	}
	if failed >= domain.AutoReviewFailedRetryLimit {
		return c.stop(ctx, w, "review-failed:"+w.pr.HeadSHA, "the review could not run. Request it again once the reviewer works.")
	}
	err := c.d.Reviews.RequestFinalReview(ctx, w.session.ID, w.pr.URL)
	key := w.pr.URL + "@" + w.pr.HeadSHA
	if err == nil {
		delete(c.unstarted, key)
		return nil
	}
	// A request that fails this early leaves no run behind, so the limit above
	// never sees it. Keep trying, but say so once.
	c.unstarted[key]++
	if c.unstarted[key] >= domain.AutoReviewFailedRetryLimit {
		if serr := c.stop(ctx, w, "review-unstarted:"+w.pr.HeadSHA, "the review could not start. Delegient keeps trying; check that the repository can be reached."); serr != nil {
			return serr
		}
	}
	return err
}

// pendingParts reports whether some part of the issue is not in the issue
// branch yet, telling the person about a part whose worker ended without it.
func (c *Coordinator) pendingParts(ctx context.Context, w *work) (bool, error) {
	queued, err := c.d.Store.ListQueuedSpawns(ctx, w.session.ProjectID)
	if err != nil {
		return false, err
	}
	sessions, err := c.d.Store.ListAllSessions(ctx)
	if err != nil {
		return false, err
	}
	pending := false
	// Open parts of any session: a correction or a hand-made one counts too.
	for _, s := range sessions {
		if s.ProjectID != w.session.ProjectID || s.ID == w.session.ID {
			continue
		}
		prs, err := c.d.Store.ListPRsBySession(ctx, s.ID)
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(prs, func(pr domain.PullRequest) bool {
			return !pr.Merged && !pr.Closed && w.plan.IssueBranch != "" && pr.TargetBranch == w.plan.IssueBranch
		}) {
			pending = true
		}
	}
	for _, node := range w.plan.Nodes {
		// A correction is followed by correctionState, which can also recover it.
		if !node.Kind.RunsWorker() || node.AddedByDelegient {
			continue
		}
		if slices.ContainsFunc(queued, func(q domain.QueuedSpawn) bool { return q.IssueNumber == node.SubIssueNumber }) {
			return true, nil
		}
		if node.WorkerSessionID == "" {
			return true, nil
		}
		prs, err := c.d.Store.ListPRsBySession(ctx, node.WorkerSessionID)
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(prs, func(pr domain.PullRequest) bool { return pr.Merged && pr.TargetBranch == w.plan.IssueBranch }) {
			continue
		}
		pending = true
		worker, found, err := c.d.Store.GetSession(ctx, node.WorkerSessionID)
		if err != nil {
			return false, err
		}
		stuck, why, err := c.workerStuck(ctx, worker, found)
		if err != nil {
			return false, err
		}
		if stuck && len(prs) == 0 {
			if err := c.stop(ctx, w, "part:"+string(node.WorkerSessionID), fmt.Sprintf("the worker of sub-issue #%d %s.", node.SubIssueNumber, why)); err != nil {
				return false, err
			}
		}
	}
	return pending, nil
}

// workerStuck says whether a worker will not deliver on its own.
func (c *Coordinator) workerStuck(ctx context.Context, worker domain.SessionRecord, found bool) (bool, string, error) {
	if !found || worker.IsTerminated || worker.Activity.State == domain.ActivityExited {
		return true, "ended without delivering it", nil
	}
	reports, err := c.d.Store.LatestReportsForSessions(ctx, []domain.SessionID{worker.ID})
	if err != nil {
		return false, "", err
	}
	if report, ok := reports[worker.ID]; ok && report.State == domain.ReportStuck {
		return true, "reported it is stuck", nil
	}
	return false, "", nil
}

// checkStuck tells the person when the worker that owes the corrections will
// not make them: it ended, says it is stuck, or sits idle with the same head.
func (c *Coordinator) checkStuck(ctx context.Context, w *work) error {
	var asked domain.ReviewRun
	for _, run := range w.runs {
		if run.PRURL == w.pr.URL && run.TargetSHA == w.pr.HeadSHA && run.Verdict == domain.VerdictChangesRequested && run.CreatedAt.After(asked.CreatedAt) {
			asked = run
		}
	}
	if asked.ID == "" || asked.EndedAt == nil {
		return nil
	}
	stuck, why, err := c.workerStuck(ctx, w.session, true)
	if err != nil {
		return err
	}
	now := c.d.Clock()
	if !stuck && w.session.Activity.State == domain.ActivityIdle && !w.session.WaitingOnBackgroundTask(now) {
		since := w.session.IdleSince(now)
		if asked.EndedAt.After(since) {
			since = *asked.EndedAt
		}
		if now.Sub(since) >= stuckAfter {
			stuck, why = true, "stopped without correcting it"
		}
	}
	if !stuck {
		return nil
	}
	return c.stop(ctx, w, "stuck:"+w.pr.HeadSHA, "the worker "+why+".")
}

func (c *Coordinator) stopAtLimit(ctx context.Context, w *work, findings []domain.ReviewFinding) error {
	severe := 0
	for _, f := range findings {
		if f.Severe {
			severe++
		}
	}
	return c.stop(ctx, w, "limit:"+w.pr.HeadSHA, fmt.Sprintf("after %d correction rounds the review still finds %d severe error(s). Read the review on the pull request and decide how to continue.", w.loop.Limit, severe))
}

// finish tells the person once that the work is ready, and integrates it when
// the project says so.
func (c *Coordinator) finish(ctx context.Context, w *work, standing domain.ReviewStanding, findings []domain.ReviewFinding) error {
	if !domain.FlowNotifiesReady(w.session, w.project.Config) {
		return nil
	}
	// Changes still requested here are only minor ones past the last round.
	passed := standing.Approved || standing.ChangesRequested
	// Without automatic review the person asks for one when they want it.
	autoReview := w.session.AutoReviewEnabled || w.session.Kind == domain.KindOrchestrator && w.project.Config.AutoReview
	if !passed && autoReview {
		return nil
	}
	pr := w.pr
	noCI := false
	switch pr.CI {
	case domain.CIPassing:
	case domain.CIUnknown:
		if c.d.PRs == nil {
			return nil
		}
		none, err := c.d.PRs.HeadHasNoChecks(ctx, pr.URL)
		if err != nil || !none {
			return err
		}
		noCI = true
	default:
		return nil
	}
	if pr.Draft {
		// Only Delegient's own final PR leaves draft: a worker's draft is its
		// way of saying it is not done.
		if w.session.Kind != domain.KindOrchestrator || c.d.PRs == nil {
			return nil
		}
		_, err := c.d.PRs.ChangeState(ctx, prsvc.StateRequest{PRID: strconv.Itoa(pr.Number), PRURL: pr.URL, Action: "ready"})
		return err
	}
	if w.project.Config.AutoMerge && c.d.PRs != nil {
		return c.integrate(ctx, w, standing, findings)
	}
	if pr.Mergeability != domain.MergeMergeable && pr.Mergeability != domain.MergeBlocked && pr.Mergeability != domain.MergeUnstable {
		return nil
	}
	return c.ready(ctx, w, readyMessage(pr, findings, noCI))
}

func readyMessage(pr domain.PullRequest, findings []domain.ReviewFinding, noCI bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The work is ready to integrate: %s. You integrate it.", prLink(pr))
	if noCI {
		b.WriteString(" No CI ran on it.")
	}
	b.WriteString(minorList(findings))
	return b.String()
}

func minorList(findings []domain.ReviewFinding) string {
	if len(findings) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nMinor errors left, which do not block:")
	for _, f := range findings {
		b.WriteString("\n- " + domain.SanitizeControlChars(f.Text))
	}
	return b.String()
}

func prLink(pr domain.PullRequest) string {
	if pr.HTMLURL != "" {
		return pr.HTMLURL
	}
	return pr.URL
}
