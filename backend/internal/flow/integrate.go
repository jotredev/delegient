package flow

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	prsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/pr"
)

// integrate merges finished work into the default branch, or tells the person
// why it did not.
func (c *Coordinator) integrate(ctx context.Context, w *work, standing domain.ReviewStanding, findings []domain.ReviewFinding) error {
	settled, err := c.settledThreads(ctx, w)
	if err != nil {
		return err
	}
	// The intent is stored first: a cut after the merge still reports it.
	w.flow.MergeAttemptSHA, w.flow.ReadyNotified = w.pr.HeadSHA, false
	if err := c.save(ctx, w); err != nil {
		return err
	}
	err = c.d.PRs.AutoIntegrate(ctx, prsvc.AutoIntegrateRequest{
		PRURL: w.pr.URL, ExpectedHeadSHA: w.pr.HeadSHA, MinorFindingsOnly: standing.ChangesRequested, SettledThreadIDs: settled,
	})
	if err == nil {
		return c.integrated(ctx, w, findings)
	}
	w.flow.MergeAttemptSHA = ""
	if serr := c.save(ctx, w); serr != nil {
		return serr
	}
	var refusal *prsvc.IntegrationRefused
	switch {
	case errors.Is(err, prsvc.ErrAutoIntegrateWait):
		return nil
	case errors.As(err, &refusal):
		return c.stop(ctx, w, "integrate:"+w.pr.HeadSHA+":"+refusal.Reason, "it did not integrate the work: "+refusal.Reason)
	}
	return err
}

// settledThreads are the threads holding only comments of Delegient's own
// reviews, which the standing verdict already answers for. A thread a person
// wrote in is not one of them.
func (c *Coordinator) settledThreads(ctx context.Context, w *work) ([]string, error) {
	comments, err := c.d.Store.ListPRComments(ctx, w.pr.URL)
	if err != nil {
		return nil, err
	}
	own := map[string]bool{}
	for _, run := range w.runs {
		if run.PRURL == w.pr.URL && run.GithubReviewID != "" {
			own[run.GithubReviewID] = true
		}
	}
	settled := map[string]bool{}
	for _, comment := range comments {
		mine, seen := settled[comment.ThreadID]
		settled[comment.ThreadID] = own[comment.ReviewID] && (mine || !seen)
	}
	var out []string
	for id, mine := range settled {
		if mine && id != "" {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out, nil
}

// reportIntegration finishes the notice of a merge Delegient made, when a cut
// left it unsent.
func (c *Coordinator) reportIntegration(ctx context.Context, project domain.ProjectRecord, session domain.SessionRecord, pr domain.PullRequest) error {
	flow, found, err := c.d.Store.GetWorkFlow(ctx, pr.URL)
	if err != nil || !found || flow.MergeAttemptSHA == "" || flow.ReadyNotified {
		return err
	}
	runs, err := c.d.Store.ListReviewRunsBySession(ctx, session.ID)
	if err != nil {
		return err
	}
	w := work{project: project, session: session, pr: pr, runs: runs, flow: flow}
	return c.integrated(ctx, &w, domain.HeadFindings(runs, pr.URL, flow.MergeAttemptSHA))
}

// integrated sends the one notice of work Delegient merged.
func (c *Coordinator) integrated(ctx context.Context, w *work, findings []domain.ReviewFinding) error {
	message := "Delegient integrated the work into the default branch: " + prLink(w.pr) + "." + minorList(findings)
	told, err := c.announce(ctx, w, ports.NotificationIntent{
		Type:      domain.NotificationPRMerged,
		Title:     "Delegient integrated PR #" + strconv.Itoa(w.pr.Number),
		Body:      message,
		SourceKey: "flow-ready:" + w.pr.URL,
	}, message)
	if err != nil || !told {
		return err
	}
	w.flow.ReadyNotified = true
	return c.save(ctx, w)
}
