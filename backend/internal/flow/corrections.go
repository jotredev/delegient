package flow

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// correction is everything wrong with a final PR that one worker will fix.
type correction struct {
	errors    []string
	ci        []string
	conflicts bool
	// feedback identifies the comments and reviews among the errors.
	feedback []string
}

// ciOnly is a correction no review asked for, which no review round counts.
func (f correction) ciOnly() bool { return len(f.errors) == 0 }

// correctionFor gathers the reviewer's errors, a person's unresolved comments,
// failing checks and conflicts into one correction, or nil when none is owed.
func (c *Coordinator) correctionFor(ctx context.Context, w *work, standing domain.ReviewStanding, findings []domain.ReviewFinding, conflicting, cut bool) (*correction, error) {
	fix := &correction{conflicts: conflicting}
	if standing.ChangesRequested && !w.loop.Exhausted() {
		for _, f := range findings {
			grade := "minor"
			if f.Severe {
				grade = "severe"
			}
			fix.errors = append(fix.errors, "["+grade+"] "+f.Text)
		}
	}
	// A person's feedback goes to one correction: a changes-requested review
	// stays active until they look again. A cut relaunch carries it still.
	fresh := func(id string) bool {
		number, sent := w.flow.SentFeedback[id]
		return !sent || cut && number == w.flow.FixNumber
	}
	if w.session.AutoInjectReview {
		comments, err := c.d.Store.ListPRComments(ctx, w.pr.URL)
		if err != nil {
			return nil, err
		}
		// Delegient's own reviews are already in the findings above.
		own := map[string]bool{}
		for _, run := range w.runs {
			if run.GithubReviewID != "" {
				own[run.GithubReviewID] = true
			}
		}
		for _, comment := range comments {
			if comment.Resolved || comment.IsBot || !comment.AutoInjectReview || own[comment.ReviewID] || comment.Author == w.pr.Author || !fresh("comment:"+comment.ID) {
				continue
			}
			fix.feedback = append(fix.feedback, "comment:"+comment.ID)
			fix.errors = append(fix.errors, fmt.Sprintf("%s:%d %s (comment %s, thread %s)", comment.File, comment.Line, comment.Body, comment.URL, comment.ThreadID))
		}
		reviews, err := c.d.Store.ListPRReviews(ctx, w.pr.URL)
		if err != nil {
			return nil, err
		}
		for _, review := range reviews {
			if w.pr.Review == domain.ReviewChangesRequest && review.State == domain.ReviewChangesRequest && review.AutoInjectReview && review.Body != "" && fresh("review:"+review.ID) {
				fix.feedback = append(fix.feedback, "review:"+review.ID)
				fix.errors = append(fix.errors, review.Body+" ("+review.URL+")")
			}
		}
	}
	if w.session.AutoInjectCI && w.pr.CI == domain.CIFailing {
		checks, err := c.d.Store.ListChecks(ctx, w.pr.URL)
		if err != nil {
			return nil, err
		}
		for _, check := range checks {
			if check.Status == domain.PRCheckFailed && (check.CommitHash == "" || check.CommitHash == w.pr.HeadSHA) {
				fix.ci = append(fix.ci, check.Name+" "+check.URL)
			}
		}
		if len(fix.ci) == 0 {
			fix.ci = []string{"CI failed on the pull request"}
		}
	}
	if len(fix.errors) == 0 && len(fix.ci) == 0 && !fix.conflicts {
		return nil, nil
	}
	return fix, nil
}

func fixRequestID(plan domain.WorkflowPlanID, number int) string {
	return "delegient-fix:" + string(plan) + ":" + strconv.Itoa(number)
}

// correctionStatus is where the latest correction of a final PR stands.
type correctionStatus int

const (
	// correctionNone leaves the flow free to launch the next one.
	correctionNone correctionStatus = iota
	// correctionRunning has a worker, queued or working, or a merge to observe.
	correctionRunning
	// correctionCut was recorded but no worker was launched: launch it again
	// under the same number.
	correctionCut
)

// correctionState reads the latest correction from stored facts, telling the
// person when its worker will not deliver it.
func (c *Coordinator) correctionState(ctx context.Context, w *work) (correctionStatus, error) {
	if w.plan == nil || w.flow.FixNumber == 0 {
		return correctionNone, nil
	}
	sameHead := w.flow.FixHeadSHA == w.pr.HeadSHA
	id := fixRequestID(w.plan.ID, w.flow.FixNumber)
	worker, started, err := c.d.Store.GetSessionByClientRequestID(ctx, id)
	if err != nil {
		return correctionNone, err
	}
	if !started {
		queued, err := c.d.Store.ListQueuedSpawns(ctx, w.session.ProjectID)
		if err != nil {
			return correctionNone, err
		}
		if slices.ContainsFunc(queued, func(q domain.QueuedSpawn) bool { return q.Request.ClientRequestID == id }) {
			return correctionRunning, nil
		}
		if sameHead {
			return correctionCut, nil
		}
		return correctionNone, nil
	}
	prs, err := c.d.Store.ListPRsBySession(ctx, worker.ID)
	if err != nil {
		return correctionNone, err
	}
	if slices.ContainsFunc(prs, func(pr domain.PullRequest) bool { return pr.Merged }) {
		// Its merge has not moved the final PR's head yet.
		if sameHead {
			return correctionRunning, nil
		}
		return correctionNone, nil
	}
	stuck, why, err := c.workerStuck(ctx, worker, true)
	if err != nil {
		return correctionNone, err
	}
	now := c.d.Clock()
	open := slices.ContainsFunc(prs, func(pr domain.PullRequest) bool { return !pr.Closed })
	if !stuck && !open && worker.Activity.State == domain.ActivityIdle && !worker.WaitingOnBackgroundTask(now) && now.Sub(worker.IdleSince(now)) >= stuckAfter {
		stuck, why = true, "stopped without correcting it"
	}
	if !stuck {
		return correctionRunning, nil
	}
	// Someone else moved the PR on: the abandoned worker no longer holds it.
	if !sameHead {
		return correctionNone, nil
	}
	return correctionRunning, c.stop(ctx, w, "fix:"+string(worker.ID), "the correction worker "+why+".")
}

// correct launches one worker for the correction. correctionState has already
// ruled out one still at it; each step here is safe to repeat after a cut.
func (c *Coordinator) correct(ctx context.Context, w *work, fix correction, cut bool) error {
	if c.d.Workers == nil || c.d.Issues == nil {
		return nil
	}
	number := w.flow.FixNumber
	if !cut {
		if fix.ciOnly() {
			if w.loop.Limit > 0 && w.flow.CIFixes >= w.loop.Limit {
				return c.stop(ctx, w, "ci-limit:"+w.pr.HeadSHA, fmt.Sprintf("CI or conflicts still fail after %d corrections.", w.flow.CIFixes))
			}
			w.flow.CIFixes++
		}
		number++
		w.flow.FixNumber, w.flow.FixIssue = number, 0
	}
	if len(fix.feedback) > 0 && w.flow.SentFeedback == nil {
		w.flow.SentFeedback = map[string]int{}
	}
	for _, id := range fix.feedback {
		w.flow.SentFeedback[id] = number
	}
	w.flow.FixHeadSHA = w.pr.HeadSHA
	w.flow.FixRequestedAt = c.d.Clock()
	if err := c.save(ctx, w); err != nil {
		return err
	}
	title := fmt.Sprintf("Corrections %d for #%d", number, w.plan.IssueNumber)
	issue, url, err := c.d.Issues.EnsureSubIssue(ctx, w.session.ProjectID, w.plan.IssueNumber,
		fmt.Sprintf("<!-- delegient-fix:%s:%d -->", w.plan.ID, number), title, fixBody(w, fix))
	if err != nil {
		return fmt.Errorf("open the correction sub-issue: %w", err)
	}
	if err := c.d.Store.AddDelegientWorkflowNode(ctx, w.plan.ID, issue, url, title); err != nil {
		return err
	}
	w.flow.FixIssue = issue
	if err := c.save(ctx, w); err != nil {
		return err
	}
	id := fixRequestID(w.plan.ID, number)
	return c.d.Workers.Launch(ctx, ports.SpawnConfig{
		ProjectID: w.session.ProjectID, Kind: domain.KindWorker, IssueID: domain.IssueID(strconv.Itoa(issue)),
		ParentSessionID: w.session.ID, BaseBranch: w.plan.IssueBranch, Prompt: fixPrompt(w, fix, issue),
		DisplayName: title, DisplayNameExplicit: true, TaskType: domain.TaskTypeFix,
		ClientRequestID: id, ClientRequestHash: id, Async: true,
	}, issue)
}

func fixBody(w *work, fix correction) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Goal\nCorrect the final pull request of #%d: %s\n", w.plan.IssueNumber, prLink(w.pr))
	section := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		b.WriteString("\n## " + title + "\n")
		for _, line := range lines {
			b.WriteString("- " + domain.SanitizeControlChars(strings.ReplaceAll(line, "\n", " ")) + "\n")
		}
	}
	section("Errors to correct", fix.errors)
	section("Failing checks", fix.ci)
	if fix.conflicts {
		section("Conflicts", []string{fmt.Sprintf("The issue branch `%s` conflicts with `%s`.", w.plan.IssueBranch, w.pr.TargetBranch)})
	}
	return b.String()
}

func fixPrompt(w *work, fix correction, issue int) string {
	merge := ""
	if fix.conflicts {
		merge = fmt.Sprintf(" To solve the conflicts, merge `%s` into your branch; never rebase.", w.pr.TargetBranch)
	}
	return fmt.Sprintf("%s\nCorrect everything above in this one task. Your branch starts from `%s`: open one pull request against `%s`, never against the default branch, and don't merge it. Include the tests of what you correct.%s Link your sub-issue with `Refs #%d` and add the line `Closes #%d` to the body of the final pull request. Do not request a review: Delegient asks for it.",
		fixBody(w, fix), w.plan.IssueBranch, w.plan.IssueBranch, merge, issue, issue)
}
