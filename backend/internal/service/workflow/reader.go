package workflow

import (
	"context"
	"errors"
	"slices"
	"sort"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	"github.com/aoagents/agent-orchestrator/backend/pkg/contract"
)

func planNotFound() error {
	return apierr.NotFound("WORKFLOW_PLAN_NOT_FOUND", "Unknown workflow plan")
}

// PlanForSession returns the plan an orchestrator session owns, or the plan of
// the node a worker session is bound to.
func (s *Service) PlanForSession(ctx context.Context, sessionID domain.SessionID) (PlanView, error) {
	plan, err := s.d.Store.GetWorkflowPlanByOrchestrator(ctx, sessionID)
	if err != nil && !isNotFound(err) {
		return PlanView{}, err
	}
	if isNotFound(err) {
		node, found, ferr := s.d.Store.FindNodeByWorker(ctx, sessionID)
		if ferr != nil {
			return PlanView{}, ferr
		}
		if !found {
			return PlanView{}, planNotFound()
		}
		plan, err = s.d.Store.GetWorkflowPlan(ctx, node.PlanID)
		if err != nil {
			return PlanView{}, mapStoreError(err)
		}
	}
	return s.buildPlan(ctx, plan)
}

// PlanByID returns one plan.
func (s *Service) PlanByID(ctx context.Context, id domain.WorkflowPlanID) (PlanView, error) {
	plan, err := s.d.Store.GetWorkflowPlan(ctx, id)
	if err != nil {
		return PlanView{}, mapStoreError(err)
	}
	return s.buildPlan(ctx, plan)
}

// ListPlans returns every plan of a project, newest first.
func (s *Service) ListPlans(ctx context.Context, projectID domain.ProjectID) ([]PlanView, error) {
	plans, err := s.d.Store.ListWorkflowPlans(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]PlanView, 0, len(plans))
	for _, plan := range plans {
		view, err := s.buildPlan(ctx, plan)
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, nil
}

// Time returns the recorded segments and the counted time per node and plan.
func (s *Service) Time(ctx context.Context, id domain.WorkflowPlanID) (TimeView, error) {
	plan, err := s.d.Store.GetWorkflowPlan(ctx, id)
	if err != nil {
		return TimeView{}, mapStoreError(err)
	}
	segs, err := s.d.Store.ListWorkflowSegments(ctx, id)
	if err != nil {
		return TimeView{}, err
	}
	now := s.d.Clock().UTC()
	view := TimeView{ServerNow: now, Segments: make([]SegmentView, 0, len(segs)), PerNode: make([]NodeTimeView, 0, len(plan.Nodes))}
	byNode := map[domain.WorkflowNodeID][]domain.WorkflowSegment{}
	for _, seg := range segs {
		byNode[seg.NodeID] = append(byNode[seg.NodeID], seg)
		view.Segments = append(view.Segments, SegmentView{
			ID: seg.ID, NodeID: string(seg.NodeID), SubjectKind: seg.SubjectKind, SubjectID: seg.SubjectID,
			State: seg.State, StartedAt: seg.StartedAt, EndedAt: seg.EndedAt,
		})
	}
	var work, nodesEstimate int64
	anyEstimate := false
	for _, n := range plan.Nodes {
		agg := domain.AggregateTime(byNode[n.ID], now)
		work += agg.WorkSeconds
		if n.EstimateSeconds != nil {
			nodesEstimate += *n.EstimateSeconds
			anyEstimate = true
		}
		view.PerNode = append(view.PerNode, NodeTimeView{
			NodeID: string(n.ID), WorkSeconds: agg.WorkSeconds, WaitSeconds: agg.WaitSeconds,
			ReworkSeconds: agg.ReworkSeconds, ElapsedSeconds: agg.ElapsedSeconds,
		})
	}
	view.Totals = totalsFrom(domain.AggregatePlanTime(segs, now), planEstimate(plan, nodesEstimate, anyEstimate), UsageView{CostKind: domain.UsageCostNone})
	return view, nil
}

func isNotFound(err error) bool { return errors.Is(err, domain.ErrWorkflowPlanNotFound) }

func planEstimate(plan domain.WorkflowPlan, nodesSum int64, anyNode bool) *int64 {
	if plan.EstimateSeconds != nil {
		return plan.EstimateSeconds
	}
	if anyNode {
		v := nodesSum
		return &v
	}
	return nil
}

func totalsFrom(agg domain.TimeAggregate, estimate *int64, usage UsageView) TotalsView {
	t := TotalsView{
		IssueElapsedSeconds: agg.ElapsedSeconds,
		AgentWorkSeconds:    agg.WorkSeconds,
		WaitSeconds:         agg.WaitSeconds,
		ReworkSeconds:       agg.ReworkSeconds,
		EstimateSeconds:     estimate,
		Overrun:             domain.Overrun(agg.ElapsedSeconds, estimate),
		Usage:               usage,
	}
	if agg.ElapsedSeconds > 0 {
		t.ParallelFactor = float64(agg.WorkSeconds) / float64(agg.ElapsedSeconds)
	}
	return t
}

func prStateName(pr domain.PRFacts) string {
	switch {
	case pr.Merged:
		return "merged"
	case pr.Closed:
		return "closed"
	case pr.Draft:
		return "draft"
	default:
		return "open"
	}
}

func usageView(t domain.SessionUsageTotals, available bool) UsageView {
	v := UsageView{
		Requests:            t.Requests,
		Available:           available,
		UncachedInputTokens: t.UncachedInputTokens,
		CacheReadTokens:     t.CacheReadTokens,
		CacheWriteTokens:    t.CacheWriteTokens,
		OutputTokens:        t.OutputTokens,
		CostNanos:           t.CostNanos,
		CostKind:            t.CostKind,
	}
	if v.CostKind == "" {
		v.CostKind = domain.UsageCostNone
	}
	if denom := t.CacheReadTokens + t.UncachedInputTokens + t.CacheWriteTokens; denom > 0 {
		v.CacheHitRatio = float64(t.CacheReadTokens) / float64(denom)
	}
	return v
}

func sumUsage(nodes []NodeView) UsageView {
	var total domain.SessionUsageTotals
	available := false
	reported, calculated := false, false
	for _, n := range nodes {
		if !n.Usage.Available {
			continue
		}
		available = true
		total.Requests += n.Usage.Requests
		total.UncachedInputTokens += n.Usage.UncachedInputTokens
		total.CacheReadTokens += n.Usage.CacheReadTokens
		total.CacheWriteTokens += n.Usage.CacheWriteTokens
		total.OutputTokens += n.Usage.OutputTokens
		total.CostNanos += n.Usage.CostNanos
		switch n.Usage.CostKind {
		case domain.UsageCostReported:
			reported = true
		case domain.UsageCostCalculated:
			calculated = true
		}
	}
	switch {
	case calculated:
		total.CostKind = domain.UsageCostCalculated
	case reported:
		total.CostKind = domain.UsageCostReported
	default:
		total.CostKind = domain.UsageCostNone
	}
	return usageView(total, available)
}

// buildPlan assembles the read model. Node state is derived here from durable
// facts; nothing derived is stored.
func (s *Service) buildPlan(ctx context.Context, plan domain.WorkflowPlan) (PlanView, error) {
	segs, err := s.d.Store.ListWorkflowSegments(ctx, plan.ID)
	if err != nil {
		return PlanView{}, err
	}
	now := s.d.Clock().UTC()
	byNode := map[domain.WorkflowNodeID][]domain.WorkflowSegment{}
	for _, seg := range segs {
		byNode[seg.NodeID] = append(byNode[seg.NodeID], seg)
	}

	snaps := make(map[domain.WorkflowNodeID]Snapshot, len(plan.Nodes))
	states := make(map[domain.WorkflowNodeID]domain.WorkflowNodeState, len(plan.Nodes))
	var workerIDs []domain.SessionID
	for _, n := range plan.Nodes {
		gone := n.WorkerSessionID == "" && workerEverRan(byNode[n.ID])
		snap, err := s.d.Facts.Snapshot(ctx, n, plan, gone)
		if err != nil {
			return PlanView{}, err
		}
		snaps[n.ID] = snap
		states[n.ID] = snap.State()
		if n.WorkerSessionID != "" {
			workerIDs = append(workerIDs, n.WorkerSessionID)
		}
	}
	var usage map[domain.SessionID]domain.SessionUsageTotals
	if s.d.Usage != nil && len(workerIDs) > 0 {
		usage, err = s.d.Usage.SessionUsageTotals(ctx, workerIDs)
		if err != nil {
			return PlanView{}, err
		}
	}

	view := PlanView{
		ID: string(plan.ID), ProjectID: string(plan.ProjectID), OrchestratorSessionID: string(plan.OrchestratorSessionID),
		Status:        string(plan.Status),
		Issue:         IssueView{Number: plan.IssueNumber, URL: plan.IssueURL, Title: plan.IssueTitle, Branch: plan.IssueBranch},
		DefaultBranch: plan.DefaultBranch, EstimateSeconds: plan.EstimateSeconds,
		StartedAt: plan.StartedAt, FinishedAt: plan.FinishedAt, ServerNow: now, UpdatedAt: plan.UpdatedAt,
		Nodes: make([]NodeView, 0, len(plan.Nodes)),
	}
	finalPR, finalFacts, err := s.finalPR(ctx, plan)
	if err != nil {
		return PlanView{}, err
	}
	view.FinalPR = finalPR
	// Nothing marks the plan integrated when only its final PR lands, so the
	// read model says it.
	if finalPR != nil && finalPR.State == "merged" && plan.Status != domain.WorkflowPlanAbandoned {
		view.Status = string(domain.WorkflowPlanIntegrated)
		if view.FinishedAt == nil && !finalFacts.StateChangedAt.IsZero() {
			view.FinishedAt = &finalFacts.StateChangedAt
		}
	}
	if view.FinalReview, err = s.finalReview(ctx, plan, finalPR, finalFacts.HeadSHA); err != nil {
		return PlanView{}, err
	}
	view.Issue.Sync = s.issueSync(ctx, plan)
	view.OrchestratorWaiting = s.orchestratorWaiting(ctx, plan)

	cfg, hasCfg := s.projectConfig(ctx, plan.ProjectID)
	if hasCfg {
		view.AutoReview, view.AutoMerge = cfg.AutoReview, cfg.AutoMerge
		if finalPR != nil {
			setCorrectionRound(view.FinalReview, finalPR.URL, cfg.ReviewRoundLimit())
		}
	}
	var nodesEstimate int64
	anyEstimate := false
	for _, n := range plan.Nodes {
		nv := s.buildNode(n, snaps[n.ID], states, byNode[n.ID], usage, now)
		nv.Git = s.nodeGit(ctx, snaps[n.ID])
		if hasCfg && nv.Reviewer != nil {
			if nv.PR != nil {
				setCorrectionRound(nv.Reviewer, nv.PR.URL, cfg.ReviewRoundLimit())
			}
			nv.Reviewer.PlannedAgent = plannedReviewer(cfg, plan, snaps[n.ID])
		}
		if n.EstimateSeconds != nil {
			nodesEstimate += *n.EstimateSeconds
			anyEstimate = true
		}
		view.Nodes = append(view.Nodes, nv)
	}
	view.Totals = totalsFrom(domain.AggregatePlanTime(segs, now), planEstimate(plan, nodesEstimate, anyEstimate), sumUsage(view.Nodes))
	return view, nil
}

func workerEverRan(segs []domain.WorkflowSegment) bool {
	for _, seg := range segs {
		if seg.SubjectKind == domain.SegmentSubjectWorker && seg.State != string(domain.NodeQueued) && seg.State != string(domain.NodeWaitingDeps) {
			return true
		}
	}
	return false
}

func (s *Service) finalPR(ctx context.Context, plan domain.WorkflowPlan) (*FinalPRView, domain.PRFacts, error) {
	pr, ok, err := s.d.Facts.FinalPR(ctx, plan)
	if err != nil {
		return nil, domain.PRFacts{}, err
	}
	if !ok {
		if plan.FinalPRURL == "" {
			return nil, pr, nil
		}
		return &FinalPRView{URL: plan.FinalPRURL, CI: string(domain.CIUnknown)}, pr, nil
	}
	view := &FinalPRView{
		URL: pr.URL, Number: pr.Number, State: prStateName(pr), CI: string(pr.CI),
		Mergeability: string(pr.Mergeability), ReviewDecision: string(pr.Review),
	}
	if dr, ok := s.d.Facts.(PRDetailsReader); ok {
		d, found, err := dr.FinalPRDetails(ctx, pr)
		if err != nil {
			return nil, domain.PRFacts{}, err
		}
		if found {
			if !d.OpenedAt.IsZero() {
				t := d.OpenedAt.UTC()
				view.OpenedAt = &t
			}
			if !d.ChecksObservedAt.IsZero() {
				t := d.ChecksObservedAt.UTC()
				view.ChecksObservedAt = &t
			}
			if d.HasChanges {
				view.Changes = &ChangesView{Files: d.Files, Additions: d.Additions, Deletions: d.Deletions}
			}
			for _, c := range d.Checks {
				view.Checks = append(view.Checks, CheckView{
					Name: c.Name, Status: string(c.Status), Conclusion: c.Conclusion, URL: c.URL, Commit: c.CommitHash,
				})
			}
		}
	}
	return view, pr, nil
}

// finalReview reads the reviews the orchestrator asked for on the final PR.
// The status follows the standing of its current commit, as merging does.
func (s *Service) finalReview(ctx context.Context, plan domain.WorkflowPlan, pr *FinalPRView, headSHA string) (*ReviewerView, error) {
	var snap Snapshot
	src, ok := s.d.Facts.(FinalReviewReader)
	if ok && pr != nil && plan.OrchestratorSessionID != "" {
		var err error
		snap.Runs, snap.ThreadsByReview, err = src.ReviewRuns(ctx, plan.OrchestratorSessionID, pr.URL)
		if err != nil {
			return nil, err
		}
	}
	if len(snap.Runs) == 0 {
		rv := s.buildReviewer(snap)
		return &rv, nil
	}
	// The card speaks of the current commit: a pass still running on an older one,
	// or its failures, stay in the history only.
	current := snap.Runs
	if headSHA != "" {
		current = slices.DeleteFunc(slices.Clone(snap.Runs), func(run domain.ReviewRun) bool { return run.TargetSHA != headSHA })
	}
	standing := domain.StandingReview(current, pr.URL, headSHA)
	// The agent a retry names is the one of this commit's latest pass: after a force
	// push back, the newest pass overall belongs to another commit.
	latest := snap.Runs[0]
	if len(current) > 0 {
		latest = current[0]
	}
	snap.Review = &domain.Review{ID: latest.ReviewID, Harness: latest.Harness}
	rv := s.buildReviewer(snap)
	snap.Runs, snap.Facts.ReviewRunning = current, standing.Running
	now := s.buildReviewer(snap)
	rv.State, rv.FailedAttempts, rv.LastFailure = now.State, now.FailedAttempts, now.LastFailure
	rv.Status = string(standingStatus(standing, current))
	return &rv, nil
}

// standingStatus words a PR's standing review. runs are those of its current
// commit, newest first.
func standingStatus(standing domain.ReviewStanding, runs []domain.ReviewRun) domain.ReviewerStatus {
	switch {
	case standing.Running:
		return contract.ReviewerReviewing
	case standing.ChangesRequested:
		return contract.ReviewerChangesRequested
	case standing.Approved:
		return contract.ReviewerApproved
	}
	if len(runs) > 0 {
		switch runs[0].Status {
		case domain.ReviewRunFailed:
			return contract.ReviewerFailed
		case domain.ReviewRunCancelled:
			return contract.ReviewerCancelled
		}
	}
	return contract.ReviewerNoPR
}

func (s *Service) projectConfig(ctx context.Context, id domain.ProjectID) (domain.ProjectConfig, bool) {
	if s.d.Projects == nil {
		return domain.ProjectConfig{}, false
	}
	cfg, ok, err := s.d.Projects.ProjectConfig(ctx, id)
	if err != nil || !ok {
		return domain.ProjectConfig{}, false
	}
	return cfg, true
}

// setCorrectionRound reads the correction round of prURL from the passes the
// card lists, as the flow counts them.
func setCorrectionRound(rv *ReviewerView, prURL string, limit int) {
	if rv == nil {
		return
	}
	runs := make([]domain.ReviewRun, 0, len(rv.Rounds))
	for _, round := range rv.Rounds {
		runs = append(runs, domain.ReviewRun{
			PRURL: prURL, TargetSHA: round.Commit,
			Verdict: domain.ReviewVerdict(round.Verdict), TriggerSource: domain.ReviewTriggerSource(round.TriggerSource),
		})
	}
	loop := domain.LoopFor(runs, prURL, limit)
	rv.CorrectionRound, rv.CorrectionLimit = loop.Round, loop.Limit
	if limit > 0 {
		rv.CorrectionRound = min(loop.Round, limit)
	}
}

// plannedReviewer is the reviewer agent the project resolves for a node that
// has no review yet. It is empty once a reviewer exists, when automatic review
// is not required for a sub-PR, and when the agent cannot be known: no
// configured reviewer and no worker agent yet.
func plannedReviewer(cfg domain.ProjectConfig, plan domain.WorkflowPlan, snap Snapshot) string {
	if snap.Review != nil || plan.IssueBranch != "" || !cfg.AutoReviewRequiredFor(false) {
		return ""
	}
	if len(cfg.Reviewers) > 0 {
		return string(cfg.Reviewers[0].Harness)
	}
	if snap.Session == nil || snap.Session.Harness == "" {
		return ""
	}
	return string(cfg.ResolveReviewerHarness(snap.Session.Harness))
}

// issueSync reads the issue branch against the default branch from the
// orchestrator's workspace. Absent when no git reader is wired or git cannot
// answer.
func (s *Service) issueSync(ctx context.Context, plan domain.WorkflowPlan) *IssueSyncView {
	if s.d.Git == nil || plan.OrchestratorSessionID == "" || plan.IssueBranch == "" || plan.DefaultBranch == "" {
		return nil
	}
	orch, found, err := s.d.Facts.Session(ctx, plan.OrchestratorSessionID)
	if err != nil || !found || orch.Metadata.WorkspacePath == "" {
		return nil
	}
	res, ok := s.d.Git.IssueSync(ctx, orch.Metadata.WorkspacePath, plan.IssueBranch, plan.DefaultBranch)
	if !ok {
		return nil
	}
	return &IssueSyncView{BehindDefault: res.BehindDefault, LastSyncedAt: res.LastSyncedAt}
}

// nodeGit turns the worker's observed branch state into the node's git facts.
// Absent until the daemon has observed the branch.
func (s *Service) nodeGit(ctx context.Context, snap Snapshot) *NodeGitView {
	if snap.Session == nil || snap.Session.BranchState == nil {
		return nil
	}
	b := snap.Session.BranchState
	v := &NodeGitView{
		Branch: b.Branch, RemoteBranch: b.RemoteBranch, Commits: b.Commits, UnpushedCommits: b.Unpushed,
		Base: b.Base, BehindBase: b.Behind,
	}
	if s.d.Git != nil && b.RemoteBranch != "" && b.Branch != "" && snap.Session.Metadata.WorkspacePath != "" {
		if at, ok := s.d.Git.LastPush(ctx, snap.Session.Metadata.WorkspacePath, b.Branch, b.RemoteHead); ok {
			v.LastPushedAt = &at
		}
	}
	return v
}

func (s *Service) buildNode(n domain.WorkflowNode, snap Snapshot,
	states map[domain.WorkflowNodeID]domain.WorkflowNodeState, segs []domain.WorkflowSegment,
	usage map[domain.SessionID]domain.SessionUsageTotals, now time.Time) NodeView {
	state := states[n.ID]
	nv := NodeView{
		ID: string(n.ID), Kind: string(n.Kind), Position: n.Position,
		SubIssue: SubIssueView{Number: n.SubIssueNumber, URL: n.SubIssueURL, Title: n.SubIssueTitle},
		Branch:   n.Branch, State: string(state), StateSince: stateSince(n, segs),
		DependsOn: make([]string, 0, len(n.DependsOn)), Dependencies: make([]DependencyView, 0, len(n.DependsOn)),
		EstimateSeconds: n.EstimateSeconds,
	}
	if n.WorkerSessionID != "" {
		id := string(n.WorkerSessionID)
		nv.WorkerSessionID = &id
	}
	if snap.Session != nil {
		nv.DisplayStatus = string(snap.Session.DisplayStatus)
		nv.ActiveAfterIntegration = snap.ActiveAfterIntegration()
		nv.PendingReport = snap.Session.PendingReport
		nv.Agent = string(snap.Session.Harness)
		nv.Model = snap.Session.Metadata.Model
		nv.Effort = snap.Session.Metadata.Effort
	} else if n.WorkerSessionID == "" {
		nv.Agent, nv.Model, nv.Effort = n.PlannedAgent, n.PlannedModel, n.PlannedEffort
	}
	for _, dep := range n.DependsOn {
		nv.DependsOn = append(nv.DependsOn, string(dep))
		ds := states[dep]
		nv.Dependencies = append(nv.Dependencies, DependencyView{NodeID: string(dep), State: string(ds), Integrated: ds == domain.NodeIntegrated || snap.MergedDeps[dep]})
	}
	if pr, ok := snap.Facts.SubPR(); ok {
		nv.PR = &NodePRView{
			URL: pr.URL, Number: pr.Number, State: prStateName(pr), CI: string(pr.CI), Mergeability: string(pr.Mergeability),
			ReviewDecision: string(pr.Review), TargetBranch: pr.TargetBranch,
			Integrable: IntegrableView{
				CI: pr.CI == domain.CIPassing, Approved: pr.Review == domain.ReviewApproved,
				NoConflicts: pr.Mergeability != domain.MergeConflicting, ChecksRan: snap.Facts.ChecksRan,
			},
		}
	}
	if n.Kind.RunsWorker() {
		rv := s.buildReviewer(snap)
		nv.Reviewer = &rv
	}
	nv.Brief = briefView(n.Brief)
	agg := domain.AggregateTime(segs, now)
	nv.Timing = TimingView{
		WorkSeconds: agg.WorkSeconds, WaitSeconds: agg.WaitSeconds, ReworkSeconds: agg.ReworkSeconds,
		ElapsedSeconds: agg.ElapsedSeconds, Overrun: domain.Overrun(agg.WorkSeconds, n.EstimateSeconds),
	}
	if t, ok := usage[n.WorkerSessionID]; ok && n.WorkerSessionID != "" {
		nv.Usage = usageView(t, true)
	} else {
		nv.Usage = usageView(domain.SessionUsageTotals{}, false)
	}
	return nv
}

func stateSince(n domain.WorkflowNode, segs []domain.WorkflowSegment) time.Time {
	var open *domain.WorkflowSegment
	var workers []domain.WorkflowSegment
	for i := range segs {
		if segs[i].SubjectKind != domain.SegmentSubjectWorker {
			continue
		}
		if segs[i].EndedAt == nil {
			open = &segs[i]
		}
		workers = append(workers, segs[i])
	}
	sort.SliceStable(workers, func(i, j int) bool { return workers[i].StartedAt.Before(workers[j].StartedAt) })
	// A final node gains a closed segment each time its facts change again, so
	// it entered its state with the first of the trailing segments that name it.
	first := len(workers) - 1
	for first > 0 && workers[first-1].State == workers[first].State {
		first--
	}
	switch {
	case open != nil:
		return open.StartedAt
	case len(workers) > 0 && workers[first].EndedAt != nil:
		return *workers[first].EndedAt
	default:
		return n.CreatedAt
	}
}

func (s *Service) buildReviewer(snap Snapshot) ReviewerView {
	rv := ReviewerView{Rounds: []RoundView{}, State: domain.ReviewerWaitingPR, Status: "no_pr", Usage: &UsageView{CostKind: domain.UsageCostNone}}
	if snap.Session != nil && snap.Session.ReviewerStatus != "" {
		rv.Status = string(snap.Session.ReviewerStatus)
	}
	if snap.Review == nil {
		return rv
	}
	rv.ReviewID = snap.Review.ID
	rv.Agent = string(snap.Review.Harness)
	ordered := domain.OrderReviewRounds(snap.Runs)
	for i, run := range ordered {
		round := RoundView{
			RunID: run.ID, Round: i + 1, Commit: run.TargetSHA, Status: string(run.Status), Verdict: string(run.Verdict),
			Body: run.Body, CreatedAt: run.CreatedAt, RuleChecks: make([]RuleCheckView, 0, len(run.RuleChecks)),
			ReviewerHarness: string(run.Harness), ReviewerModel: run.ReviewerModel, TriggerSource: string(run.TriggerSource),
			GithubReviewID:     run.GithubReviewID,
			DeniedCommandCount: run.DeniedCommandCount,
			DeniedCommands:     append([]string(nil), run.DeniedCommands...),
		}
		if run.GithubReviewID != "" {
			round.ThreadIDs = append([]string(nil), snap.ThreadsByReview[run.GithubReviewID]...)
		}
		for _, c := range run.RuleChecks {
			round.RuleChecks = append(round.RuleChecks, RuleCheckView{
				ID: c.ID, Kind: string(c.Kind), Source: c.Source, SourceLine: c.SourceLine, Text: c.Text, Status: string(c.Status),
			})
		}
		rv.Rounds = append(rv.Rounds, round)
	}
	// A run created before rule checks existed carries none: it reports them
	// unavailable and is never read as a failed review. The latest run decides.
	if n := len(ordered); n > 0 {
		rv.RuleChecksAvailable = len(ordered[n-1].RuleChecks) > 0
	}
	// snap.Runs is newest first: the failing streak ends at the first verdict.
	verdict := domain.VerdictNone
	for _, run := range snap.Runs {
		if run.Verdict != domain.VerdictNone {
			verdict = run.Verdict
			break
		}
		if run.Status != domain.ReviewRunFailed {
			continue
		}
		rv.FailedAttempts++
		if rv.LastFailure == nil {
			at := run.CreatedAt
			if run.EndedAt != nil {
				at = *run.EndedAt
			}
			rv.LastFailure = &ReviewerFailureView{Reason: string(run.FailureReason), At: at,
				DeniedCommandCount: run.DeniedCommandCount, DeniedCommands: append([]string(nil), run.DeniedCommands...)}
		}
	}
	rv.State = domain.DeriveReviewerState(snap.Facts.ReviewRunning, verdict)
	return rv
}

func briefView(b *domain.WorkflowNodeBrief) *BriefView {
	if b == nil {
		return nil
	}
	sec := parseBriefSections(b.Body)
	v := &BriefView{
		Body: b.Body, Criteria: make([]CriterionView, 0, len(b.Criteria)), PlannedFiles: append([]string{}, b.PlannedFiles...),
		Goal: sec.Goal, Context: sec.Context, MayTouch: sec.MayTouch, MustNotTouch: sec.MustNotTouch, Delivery: sec.Delivery,
	}
	for _, c := range b.Criteria {
		v.Criteria = append(v.Criteria, CriterionView{Text: c.Text, HowChecked: c.HowChecked, Status: string(c.Status)})
	}
	// Criteria and planned files the orchestrator sent explicitly win over the
	// ones read from the body.
	if len(v.Criteria) == 0 {
		for _, c := range sec.Criteria {
			v.Criteria = append(v.Criteria, CriterionView{Text: c.Text, HowChecked: c.HowChecked})
		}
	}
	if len(v.PlannedFiles) == 0 {
		v.PlannedFiles = append(v.PlannedFiles, sec.MayTouch...)
	}
	return v
}

// orchestratorWaiting reports whether the orchestrator session has an open
// question or permission request. False when it cannot be loaded.
func (s *Service) orchestratorWaiting(ctx context.Context, plan domain.WorkflowPlan) bool {
	if plan.OrchestratorSessionID == "" {
		return false
	}
	orch, found, err := s.d.Facts.Session(ctx, plan.OrchestratorSessionID)
	// A terminated orchestrator can keep a stale waiting_input; nothing can answer it.
	return err == nil && found && !orch.IsTerminated && orch.Activity.State == domain.ActivityWaitingInput
}
