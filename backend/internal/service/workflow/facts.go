package workflow

import (
	"context"
	"fmt"
	"slices"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// FactsSource is the narrow read access the facts reader needs. The session
// reader returns the derived read model (status included).
type FactsSource interface {
	GetSession(ctx context.Context, id domain.SessionID) (domain.Session, bool, error)
	ListSessions(ctx context.Context, project domain.ProjectID) ([]domain.SessionRecord, error)
	ListPRFactsForSession(ctx context.Context, id domain.SessionID) ([]domain.PRFacts, error)
	ListChecks(ctx context.Context, prURL string) ([]domain.PullRequestCheck, error)
	GetReviewBySession(ctx context.Context, id domain.SessionID) (domain.Review, bool, error)
	ListReviewRunsBySession(ctx context.Context, id domain.SessionID) ([]domain.ReviewRun, error)
}

// commentSource is the optional read of a PR's review comments, used to link
// review threads to the review pass that posted them.
type commentSource interface {
	ListPRComments(ctx context.Context, prURL string) ([]domain.PullRequestComment, error)
}

// threadsByReview groups thread ids by the GitHub review id of their comments.
// Comments with no thread or no review id are skipped; ids keep first-seen
// order without repeats.
func threadsByReview(comments []domain.PullRequestComment) map[string][]string {
	out := map[string][]string{}
	for _, c := range comments {
		if c.ReviewID == "" || c.ThreadID == "" {
			continue
		}
		dup := false
		for _, id := range out[c.ReviewID] {
			if id == c.ThreadID {
				dup = true
				break
			}
		}
		if !dup {
			out[c.ReviewID] = append(out[c.ReviewID], c.ThreadID)
		}
	}
	return out
}

// reportSource is the optional read of a worker's latest state report.
type reportSource interface {
	LatestReportState(ctx context.Context, id domain.SessionID) (domain.ReportState, bool, error)
}

// SnapshotReader is the FactsReader implementation over a FactsSource.
type SnapshotReader struct{ src FactsSource }

// NewSnapshotReader returns a FactsReader reading from src.
func NewSnapshotReader(src FactsSource) *SnapshotReader { return &SnapshotReader{src: src} }

var _ FactsReader = (*SnapshotReader)(nil)

// ReviewRuns implements FinalReviewReader: the session's runs on one PR, newest
// first, and that PR's review threads by GitHub review id.
func (r *SnapshotReader) ReviewRuns(ctx context.Context, sessionID domain.SessionID, prURL string) ([]domain.ReviewRun, map[string][]string, error) {
	all, err := r.src.ListReviewRunsBySession(ctx, sessionID)
	if err != nil {
		return nil, nil, fmt.Errorf("read review runs of %s: %w", sessionID, err)
	}
	runs := slices.DeleteFunc(slices.Clone(all), func(run domain.ReviewRun) bool { return run.PRURL != prURL })
	cs, ok := r.src.(commentSource)
	if !ok || len(runs) == 0 {
		return runs, nil, nil
	}
	comments, err := cs.ListPRComments(ctx, prURL)
	if err != nil {
		return nil, nil, fmt.Errorf("read comments of %s: %w", prURL, err)
	}
	return runs, threadsByReview(comments), nil
}

var _ FinalReviewReader = (*SnapshotReader)(nil)

// reportedDone is true when the worker's latest state report is done.
func (r *SnapshotReader) reportedDone(ctx context.Context, id domain.SessionID) (bool, error) {
	src, ok := r.src.(reportSource)
	if !ok {
		return false, nil
	}
	state, _, err := src.LatestReportState(ctx, id)
	if err != nil {
		return false, fmt.Errorf("read report state of %s: %w", id, err)
	}
	return state == domain.ReportDone, nil
}

// prDetailSource is the optional read of one stored PR.
type prDetailSource interface {
	GetPR(ctx context.Context, url string) (domain.PullRequest, bool, error)
}

// FinalPRDetails implements PRDetailsReader from the stored PR row and checks.
func (r *SnapshotReader) FinalPRDetails(ctx context.Context, pr domain.PRFacts) (PRDetails, bool, error) {
	src, ok := r.src.(prDetailSource)
	if !ok {
		return PRDetails{}, false, nil
	}
	row, found, err := src.GetPR(ctx, pr.URL)
	if err != nil {
		return PRDetails{}, false, fmt.Errorf("read PR %s: %w", pr.URL, err)
	}
	if !found {
		return PRDetails{}, false, nil
	}
	checks, err := r.src.ListChecks(ctx, pr.URL)
	if err != nil {
		return PRDetails{}, false, fmt.Errorf("read checks of %s: %w", pr.URL, err)
	}
	// Checks of earlier commits stay stored; only the current one's count.
	if row.HeadSHA != "" {
		checks = slices.DeleteFunc(checks, func(c domain.PullRequestCheck) bool { return c.CommitHash != row.HeadSHA })
	}
	d := PRDetails{OpenedAt: row.CreatedAtProvider, Checks: checks, ChecksObservedAt: row.CIObservedAt}
	if row.ChangedFiles > 0 || row.Additions > 0 || row.Deletions > 0 {
		d.HasChanges, d.Files, d.Additions, d.Deletions = true, row.ChangedFiles, row.Additions, row.Deletions
	}
	return d, true, nil
}

var _ PRDetailsReader = (*SnapshotReader)(nil)

// Session implements FactsReader.
func (r *SnapshotReader) Session(ctx context.Context, id domain.SessionID) (domain.Session, bool, error) {
	return r.src.GetSession(ctx, id)
}

// FindWorkerByIssue implements FactsReader: the newest non-terminated worker of
// the project whose issue id parses to issueNumber. While the plan owner is
// live, its own workers come first, then workers with no live orchestrator;
// another live orchestrator's workers are never taken. Without a live plan
// owner every worker qualifies.
func (r *SnapshotReader) FindWorkerByIssue(ctx context.Context, projectID domain.ProjectID, planOwner domain.SessionID, issueNumber int) (domain.SessionID, bool, error) {
	recs, err := r.src.ListSessions(ctx, projectID)
	if err != nil {
		return "", false, err
	}
	live := map[domain.SessionID]bool{}
	for _, rec := range recs {
		if rec.Kind == domain.KindOrchestrator && !rec.IsTerminated {
			live[rec.ID] = true
		}
	}
	var best domain.SessionRecord
	found, bestOwned := false, false
	for _, rec := range recs {
		if rec.Kind != domain.KindWorker || rec.IsTerminated || rec.IsTaskPreparation {
			continue
		}
		n, ok := domain.ParseIssueNumber(rec.IssueID)
		if !ok || n != issueNumber {
			continue
		}
		owned := live[planOwner] && rec.OrchestratorSessionID == planOwner
		if live[planOwner] && !owned && live[rec.OrchestratorSessionID] {
			continue
		}
		if !found || (owned && !bestOwned) || (owned == bestOwned && rec.CreatedAt.After(best.CreatedAt)) {
			best, found, bestOwned = rec, true, owned
		}
	}
	return best.ID, found, nil
}

// FinalPR implements FactsReader. The final PR is the plan's issue branch into
// its default branch, recorded under the orchestrator; the one at the plan's
// registered URL is found under any session.
func (r *SnapshotReader) FinalPR(ctx context.Context, plan domain.WorkflowPlan) (domain.PRFacts, bool, error) {
	if plan.OrchestratorSessionID == "" {
		return domain.PRFacts{}, false, nil
	}
	prs, err := r.src.ListPRFactsForSession(ctx, plan.OrchestratorSessionID)
	if err != nil {
		return domain.PRFacts{}, false, err
	}
	for _, pr := range prs {
		if plan.FinalPRURL != "" && pr.URL == plan.FinalPRURL {
			return pr, true, nil
		}
	}
	for _, pr := range prs {
		if plan.FinalPRURL == "" && plan.IssueBranch != "" && pr.SourceBranch == plan.IssueBranch &&
			(plan.DefaultBranch == "" || pr.TargetBranch == plan.DefaultBranch) {
			return pr, true, nil
		}
	}
	src, ok := r.src.(prDetailSource)
	if !ok || plan.FinalPRURL == "" {
		return domain.PRFacts{}, false, nil
	}
	row, found, err := src.GetPR(ctx, plan.FinalPRURL)
	if err != nil || !found {
		return domain.PRFacts{}, false, err
	}
	return domain.PRFacts{
		URL: row.URL, Number: row.Number, Draft: row.Draft, Merged: row.Merged, Closed: row.Closed,
		CI: row.CI, Review: row.Review, Mergeability: row.Mergeability, HeadSHA: row.HeadSHA, StateChangedAt: row.StateChangedAt,
		SourceBranch: row.SourceBranch, TargetBranch: row.TargetBranch,
	}, true, nil
}

// Snapshot implements FactsReader.
func (r *SnapshotReader) Snapshot(ctx context.Context, node domain.WorkflowNode, plan domain.WorkflowPlan, workerGone bool) (Snapshot, error) {
	snap := Snapshot{Facts: domain.NodeFacts{IssueBranch: plan.IssueBranch, HasDeps: len(node.DependsOn) > 0, WorkerGone: workerGone}}
	merged, err := r.mergedDeps(ctx, node, plan)
	if err != nil {
		return Snapshot{}, err
	}
	snap.MergedDeps = merged
	snap.Facts.DepsIntegrated = !slices.ContainsFunc(node.DependsOn, func(id domain.WorkflowNodeID) bool { return !merged[id] })
	if node.WorkerSessionID == "" {
		return snap, nil
	}
	sess, found, err := r.src.GetSession(ctx, node.WorkerSessionID)
	if err != nil {
		return Snapshot{}, fmt.Errorf("read worker session %s: %w", node.WorkerSessionID, err)
	}
	if !found {
		snap.Facts.WorkerGone = true
		return snap, nil
	}
	if !sess.IsTerminated && sess.RuntimeReleased() {
		// The agent was stopped on purpose and can resume: keep the node's
		// derived state instead of reading the exit as a failure.
		snap.Stopped = true
		snap.StoppedAt = sess.Activity.LastActivityAt
		if snap.StoppedAt.IsZero() {
			snap.StoppedAt = sess.UpdatedAt
		}
		sess.Status = domain.StatusIdle
		sess.Activity.State = domain.ActivityIdle
	}
	snap.Session = &sess
	snap.Facts.Session = &sess
	prs, err := r.src.ListPRFactsForSession(ctx, sess.ID)
	if err != nil {
		return Snapshot{}, fmt.Errorf("read PRs of %s: %w", sess.ID, err)
	}
	snap.Facts.PRs = prs
	// Only a part with no PR can end «done», so only that one has its report read.
	if len(prs) == 0 {
		if snap.Facts.ReportedDone, err = r.reportedDone(ctx, sess.ID); err != nil {
			return Snapshot{}, err
		}
	}
	sub, hasSub := snap.Facts.SubPR()
	if hasSub {
		checks, err := r.src.ListChecks(ctx, sub.URL)
		if err != nil {
			return Snapshot{}, fmt.Errorf("read checks of %s: %w", sub.URL, err)
		}
		snap.Facts.ChecksRan = len(checks) > 0
	}
	if hasSub {
		if cs, ok := r.src.(commentSource); ok {
			comments, err := cs.ListPRComments(ctx, sub.URL)
			if err != nil {
				return Snapshot{}, fmt.Errorf("read comments of %s: %w", sub.URL, err)
			}
			snap.ThreadsByReview = threadsByReview(comments)
			snap.Facts.UnresolvedHumanThreads = slices.ContainsFunc(comments, func(c domain.PullRequestComment) bool { return !c.Resolved && !c.IsBot })
		}
	}
	review, hasReview, err := r.src.GetReviewBySession(ctx, sess.ID)
	if err != nil {
		return Snapshot{}, fmt.Errorf("read review of %s: %w", sess.ID, err)
	}
	if !hasReview {
		return snap, nil
	}
	snap.Review = &review
	// Every run of the session, not only the current review's: each reviewer
	// agent has its own review row, and the current one has no rounds yet right
	// after the agent changes.
	snap.Runs, err = r.src.ListReviewRunsBySession(ctx, sess.ID)
	if err != nil {
		return Snapshot{}, fmt.Errorf("read review runs of %s: %w", sess.ID, err)
	}
	// The session's runs cover all its PRs: the sub-PR's are read the way
	// merge-sub reads them. Without a sub-PR any pass in progress counts.
	if hasSub {
		standing := domain.StandingReview(snap.Runs, sub.URL, sub.HeadSHA)
		snap.Facts.ReviewRunning = standing.Running
		snap.Facts.ChangesRequested = standing.ChangesRequested
	} else {
		snap.Facts.ReviewRunning = slices.ContainsFunc(snap.Runs, func(run domain.ReviewRun) bool { return run.Status.IsActive() })
	}
	return snap, nil
}

// mergedDeps returns the node's dependencies whose worker has a sub-PR merged
// into the issue branch.
func (r *SnapshotReader) mergedDeps(ctx context.Context, node domain.WorkflowNode, plan domain.WorkflowPlan) (map[domain.WorkflowNodeID]bool, error) {
	out := map[domain.WorkflowNodeID]bool{}
	if len(node.DependsOn) == 0 {
		return out, nil
	}
	byID := make(map[domain.WorkflowNodeID]domain.WorkflowNode, len(plan.Nodes))
	for _, n := range plan.Nodes {
		byID[n.ID] = n
	}
	for _, depID := range node.DependsOn {
		dep, ok := byID[depID]
		if !ok {
			continue
		}
		merged, err := r.mergedIntoIssueBranch(ctx, dep, plan)
		if err != nil {
			return nil, err
		}
		if merged {
			out[depID] = true
		}
	}
	return out, nil
}

// mergedIntoIssueBranch reports whether a node's worker has a PR merged into
// the plan's issue branch. A node without a worker has none.
func (r *SnapshotReader) mergedIntoIssueBranch(ctx context.Context, node domain.WorkflowNode, plan domain.WorkflowPlan) (bool, error) {
	if node.WorkerSessionID == "" || plan.IssueBranch == "" {
		return false, nil
	}
	prs, err := r.src.ListPRFactsForSession(ctx, node.WorkerSessionID)
	if err != nil {
		return false, fmt.Errorf("read PRs of dependency %s: %w", node.WorkerSessionID, err)
	}
	for _, pr := range prs {
		if pr.Merged && pr.TargetBranch == plan.IssueBranch {
			return true, nil
		}
	}
	return false, nil
}

// WaitingOn finds the node of a sub-issue in the active plans and returns the
// sub-issue numbers of its dependencies not merged into the issue branch yet,
// by the same rule as the node's waiting_deps state. inPlan is false when no
// active plan has the sub-issue; finished and abandoned plans gate nothing.
func (r *SnapshotReader) WaitingOn(ctx context.Context, plans []domain.WorkflowPlan, issueNumber int) (waitingOn []int, inPlan bool, err error) {
	for _, plan := range plans {
		if plan.Status == domain.WorkflowPlanIntegrated || plan.Status == domain.WorkflowPlanAbandoned {
			continue
		}
		byID := make(map[domain.WorkflowNodeID]domain.WorkflowNode, len(plan.Nodes))
		var node domain.WorkflowNode
		found := false
		for _, n := range plan.Nodes {
			byID[n.ID] = n
			if !found && issueNumber > 0 && n.SubIssueNumber == issueNumber {
				node, found = n, true
			}
		}
		if !found {
			continue
		}
		waitingOn = []int{}
		for _, depID := range node.DependsOn {
			dep := byID[depID]
			merged, err := r.mergedIntoIssueBranch(ctx, dep, plan)
			if err != nil {
				return nil, true, err
			}
			if !merged {
				waitingOn = append(waitingOn, dep.SubIssueNumber)
			}
		}
		return waitingOn, true, nil
	}
	return nil, false, nil
}
