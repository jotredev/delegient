package planning

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	workflowsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/workflow"
)

// PullRequests reads a pull request from its provider, for the ones no live
// session watches any more.
type PullRequests interface {
	ParseRepository(remote string) (ports.SCMRepo, bool)
	FetchPullRequests(ctx context.Context, refs []ports.SCMPRRef) ([]ports.SCMObservation, error)
}

// planByID finds a plan whose orchestrator is gone or was replaced.
type planByID interface {
	PlanByID(ctx context.Context, id domain.WorkflowPlanID) (workflowsvc.PlanView, error)
}

const (
	// remoteCheckEvery spaces the provider reads of one orchestrator's pull
	// requests and of one project's issues.
	remoteCheckEvery = 3 * time.Minute
	// SweepEvery is how often the daemon looks at what launched ideas produced.
	SweepEvery = 30 * time.Second
)

// launchWork is what a launch's orchestrator or worker produced. It is stored
// with the launch because deleting a session deletes its pull request records.
type launchWork struct {
	planID string
	prs    map[string]*workPR
	// pending holds the workers last seen with no pull request yet.
	pending map[domain.SessionID]bool
}

type workPR struct {
	domain.PlanningLaunchPR
	// watched is set while a live session's observer keeps the record current.
	watched bool
}

// Sweep follows every unfinished launch: it notes what its orchestrator
// produced, ties the plan's issue to its ideas and marks the merged ones.
func (l *Launcher) Sweep(ctx context.Context) {
	l.sweepMu.Lock()
	defer l.sweepMu.Unlock()
	projects, err := l.store.ListProjects(ctx)
	if err != nil {
		l.log.Warn("planning: sweep launches", "error", err)
		return
	}
	for _, project := range projects {
		if err := l.sweepProject(ctx, domain.ProjectID(project.ID)); err != nil {
			l.log.Warn("planning: sweep launches", "project", project.ID, "error", err)
		}
		// Also what a restart, or an answer still running, left to close.
		l.SettleChats(ctx, domain.ProjectID(project.ID))
	}
}

func (l *Launcher) sweepProject(ctx context.Context, project domain.ProjectID) error {
	launches, err := l.store.ListPlanningProjectLaunches(ctx, project)
	if err != nil {
		return err
	}
	if launches, err = l.resolveLaunches(ctx, project, launches); err != nil {
		return err
	}
	open := map[domain.SessionID][]domain.PlanningLaunch{}
	for _, launch := range launches {
		// A queued or still starting worker has produced nothing yet.
		if launch.IntegratedAt == nil && launch.SessionID != "" && !launch.Starting {
			open[launch.SessionID] = append(open[launch.SessionID], launch)
		}
	}
	if len(open) == 0 {
		return nil
	}
	sessions, err := l.store.ListSessions(ctx, project)
	if err != nil {
		return err
	}
	var errs []error
	for orchestrator, group := range open {
		if err := l.follow(ctx, project, orchestrator, group, sessions, true); err != nil {
			errs = append(errs, fmt.Errorf("orchestrator %s: %w", orchestrator, err))
		}
	}
	return errors.Join(errs...)
}

// KeepLaunchWork records what a launch's orchestrator has produced, without
// asking the provider. Deleting an orchestrator calls it while the records it
// reads still exist, so that a launch no sweep reached yet keeps them.
func (l *Launcher) KeepLaunchWork(ctx context.Context, orchestrator domain.SessionID) error {
	l.sweepMu.Lock()
	defer l.sweepMu.Unlock()
	rec, found, err := l.store.GetSession(ctx, orchestrator)
	if err != nil || !found {
		return err
	}
	launches, err := l.store.ListPlanningProjectLaunches(ctx, rec.ProjectID)
	if err != nil {
		return err
	}
	var group []domain.PlanningLaunch
	for _, launch := range launches {
		if launch.SessionID == orchestrator && launch.IntegratedAt == nil {
			group = append(group, launch)
		}
	}
	if len(group) == 0 {
		return nil
	}
	sessions, err := l.store.ListSessions(ctx, rec.ProjectID)
	if err != nil {
		return err
	}
	return l.follow(ctx, rec.ProjectID, orchestrator, group, sessions, false)
}

// follow updates what one orchestrator produced and settles its launches.
func (l *Launcher) follow(ctx context.Context, project domain.ProjectID, orchestrator domain.SessionID, group []domain.PlanningLaunch, sessions []domain.SessionRecord, askProvider bool) error {
	stored, work, err := l.loadWork(ctx, group)
	if err != nil {
		return err
	}
	// A live worker that has not opened a pull request is still working. Once the
	// orchestrator stops, as deleting it does before its workers, they are
	// remembered so that their removal does not pass for finished work.
	live := slices.ContainsFunc(sessions, func(rec domain.SessionRecord) bool {
		return rec.ID == orchestrator && !rec.IsTerminated
	})
	if live {
		work.pending = map[domain.SessionID]bool{}
	}
	for _, rec := range sessions {
		if rec.ID != orchestrator && rec.OrchestratorSessionID != orchestrator {
			continue
		}
		facts, err := l.store.ListPRFactsForSession(ctx, rec.ID)
		if err != nil {
			return err
		}
		for _, fact := range facts {
			pr := work.pr(fact.URL, fact.Number)
			pr.Merged = pr.Merged || fact.Merged
			pr.Closed = fact.Closed && !pr.Merged
			pr.watched = !rec.IsTerminated
		}
		switch {
		case rec.Kind != domain.KindWorker:
		case len(facts) > 0:
			delete(work.pending, rec.ID)
		case !rec.IsTerminated:
			work.pending[rec.ID] = true
		}
	}

	worker := group[0].Target == domain.PlanningTargetWorker
	var plan workflowsvc.PlanView
	var planned bool
	if !worker {
		plan, planned = l.launchPlan(ctx, orchestrator, work.planID)
	}
	if planned {
		work.planID = plan.ID
		if plan.FinalPR != nil && plan.FinalPR.URL != "" {
			for _, pr := range work.prs {
				pr.Final = false
			}
			final := work.pr(plan.FinalPR.URL, plan.FinalPR.Number)
			final.Final = true
			final.Merged = final.Merged || plan.FinalPR.State == "merged"
		}
		if err := l.tiePlanIssue(ctx, project, group, plan); err != nil {
			return err
		}
	}

	if askProvider {
		l.refresh(ctx, project, orchestrator, &work)
	}

	var integrated bool
	if worker {
		integrated = work.delivered()
	} else if work.planID != "" {
		final := work.final()
		integrated = (planned && plan.Status == string(domain.WorkflowPlanIntegrated)) ||
			(final != nil && final.Merged)
	} else {
		integrated = len(work.pending) == 0 && len(work.prs) > 0
		for _, pr := range work.prs {
			integrated = integrated && pr.Merged
		}
	}
	next := work.stored()
	for _, launch := range group {
		if !reflect.DeepEqual(stored[launch.ID], next) {
			if err := l.store.SavePlanningLaunchWork(ctx, launch.ID, next); err != nil {
				return err
			}
		}
		if integrated {
			if err := l.store.MarkPlanningLaunchIntegrated(ctx, launch.ID, l.now()); err != nil {
				return err
			}
		}
	}
	return nil
}

// loadWork reads what each launch stored and joins it.
func (l *Launcher) loadWork(ctx context.Context, group []domain.PlanningLaunch) (map[string]domain.PlanningLaunchWork, launchWork, error) {
	stored := map[string]domain.PlanningLaunchWork{}
	work := launchWork{prs: map[string]*workPR{}, pending: map[domain.SessionID]bool{}}
	for _, launch := range group {
		saved, err := l.store.GetPlanningLaunchWork(ctx, launch.ID)
		if err != nil {
			return nil, work, err
		}
		stored[launch.ID] = saved
		if saved.PlanID != "" {
			work.planID = saved.PlanID
		}
		for _, id := range saved.PendingWorkers {
			work.pending[id] = true
		}
		for _, seen := range saved.PRs {
			pr := work.pr(seen.URL, seen.Number)
			pr.Merged = pr.Merged || seen.Merged
			pr.Closed = seen.Closed && !pr.Merged
			pr.Final = pr.Final || seen.Final
		}
	}
	return stored, work, nil
}

func (w *launchWork) pr(address string, number int) *workPR {
	pr, ok := w.prs[address]
	if !ok {
		pr = &workPR{PlanningLaunchPR: domain.PlanningLaunchPR{URL: address, Number: number}}
		w.prs[address] = pr
	}
	return pr
}

// delivered says whether a lone worker's work is merged: a pull request it
// closed to open another does not count against it.
func (w *launchWork) delivered() bool {
	merged := false
	for _, pr := range w.prs {
		if !pr.Merged && !pr.Closed {
			return false
		}
		merged = merged || pr.Merged
	}
	return merged
}

func (w *launchWork) final() *workPR {
	for _, pr := range w.prs {
		if pr.Final {
			return pr
		}
	}
	return nil
}

// stored is the work in the order the store reads it back.
func (w *launchWork) stored() domain.PlanningLaunchWork {
	out := domain.PlanningLaunchWork{PlanID: w.planID}
	out.PendingWorkers = append(out.PendingWorkers, slices.Sorted(maps.Keys(w.pending))...)
	for _, address := range slices.Sorted(maps.Keys(w.prs)) {
		out.PRs = append(out.PRs, w.prs[address].PlanningLaunchPR)
	}
	return out
}

// launchPlan reads the orchestrator's plan, or the one seen before it was
// deleted or replaced.
func (l *Launcher) launchPlan(ctx context.Context, orchestrator domain.SessionID, known string) (workflowsvc.PlanView, bool) {
	if plan, ok := l.plan(ctx, orchestrator); ok {
		return plan, true
	}
	byID, ok := l.plans.(planByID)
	if !ok || known == "" {
		return workflowsvc.PlanView{}, false
	}
	plan, err := byID.PlanByID(ctx, domain.WorkflowPlanID(known))
	if err != nil {
		return workflowsvc.PlanView{}, false
	}
	return plan, true
}

// tiePlanIssue ties the issue the plan was registered with to the launched
// ideas that have none.
func (l *Launcher) tiePlanIssue(ctx context.Context, project domain.ProjectID, group []domain.PlanningLaunch, plan workflowsvc.PlanView) error {
	if plan.Issue.Number <= 0 {
		return nil
	}
	var repo domain.TrackerRepo
	for _, launch := range group {
		idea, err := l.store.GetPlanningIdea(ctx, launch.IdeaID)
		if err != nil {
			return err
		}
		if idea.Issue != nil {
			continue
		}
		// The issue may live outside the tracker the project is configured with,
		// so its own address decides.
		if repo.Native == "" {
			var ok bool
			if repo, ok = issueRepo(plan.Issue.URL); !ok {
				if repo, err = l.sessions.ProjectTrackerRepo(ctx, project); err != nil {
					return err
				}
			}
		}
		if err := l.store.SetPlanningIdeaIssue(ctx, idea.ID, domain.PlanningIssue{
			Provider: string(repo.Provider), Repo: repo.Native, Number: plan.Issue.Number, URL: plan.Issue.URL,
		}, l.now()); err != nil {
			return err
		}
	}
	return nil
}

// issueRepo reads the repository an issue belongs to from its address.
func issueRepo(address string) (domain.TrackerRepo, bool) {
	u, err := url.Parse(address)
	if err != nil {
		return domain.TrackerRepo{}, false
	}
	path := strings.Trim(u.Path, "/")
	// GitLab nests projects in any number of subgroups.
	for _, marker := range []string{"/-/issues/", "/-/work_items/"} {
		if repo, _, ok := strings.Cut(path, marker); ok {
			return domain.TrackerRepo{Provider: domain.TrackerProviderGitLab, Native: repo}, true
		}
	}
	parts := strings.Split(path, "/")
	if u.Host == "github.com" && len(parts) == 4 && parts[2] == "issues" {
		return domain.TrackerRepo{Provider: domain.TrackerProviderGitHub, Native: parts[0] + "/" + parts[1]}, true
	}
	return domain.TrackerRepo{}, false
}

// refresh reads from the provider the pull requests no live session watches.
func (l *Launcher) refresh(ctx context.Context, project domain.ProjectID, orchestrator domain.SessionID, work *launchWork) {
	if l.prs == nil {
		return
	}
	var stale []*workPR
	for _, pr := range work.prs {
		// With a plan only the final pull request decides.
		if !pr.Merged && !pr.watched && (work.planID == "" || pr.Final) {
			stale = append(stale, pr)
		}
	}
	var refs []ports.SCMPRRef
	var asked []*workPR
	for _, pr := range stale {
		repo, ok := l.prs.ParseRepository(repositoryOf(pr.URL))
		if ok {
			refs = append(refs, ports.SCMPRRef{Repo: repo, Number: pr.Number, URL: pr.URL})
			asked = append(asked, pr)
		}
	}
	if len(refs) == 0 || !l.due("prs/"+string(project)+"/"+string(orchestrator)) {
		return
	}
	observed, err := l.prs.FetchPullRequests(ctx, refs)
	if err != nil {
		l.log.Warn("planning: read pull requests", "orchestrator", orchestrator, "error", err)
	}
	for i, obs := range observed {
		if i < len(asked) && obs.Fetched {
			asked[i].Merged = obs.PR.Merged
			asked[i].Closed = obs.PR.Closed
		}
	}
}

// repositoryOf is the repository address of a pull request's address.
func repositoryOf(prURL string) string {
	u, err := url.Parse(prURL)
	if err != nil {
		return ""
	}
	path := u.Path
	for _, marker := range []string{"/-/merge_requests/", "/pull/"} {
		if at := strings.LastIndex(path, marker); at >= 0 {
			path = path[:at]
		}
	}
	return u.Scheme + "://" + u.Host + path
}

// due reports whether key was not checked in the last interval, and notes it.
func (l *Launcher) due(key string) bool {
	l.checkedMu.Lock()
	defer l.checkedMu.Unlock()
	now := l.now()
	if at, ok := l.checked[key]; ok && now.Sub(at) < remoteCheckEvery {
		return false
	}
	l.checked[key] = now
	return true
}

// Ideas lists a project's ideas and, every few minutes while they are being
// looked at, checks whether their issues were closed. A change arrives as a
// planning event.
func (l *Launcher) Ideas(ctx context.Context, project domain.ProjectID) ([]IdeaView, error) {
	views, err := l.Service.Ideas(ctx, project)
	if err != nil || l.tracker == nil {
		return views, err
	}
	var open []string
	for _, view := range views {
		if view.Issue != nil && view.Issue.ClosedAt == nil {
			open = append(open, view.ID)
		}
	}
	if len(open) == 0 || !l.due("issues/"+string(project)) {
		return views, nil
	}
	background := context.WithoutCancel(ctx)
	l.run(func() {
		ctx, cancel := context.WithTimeout(background, time.Minute)
		defer cancel()
		l.checkIssues(ctx, open)
	})
	return views, nil
}

func (l *Launcher) checkIssues(ctx context.Context, ideaIDs []string) {
	for _, id := range ideaIDs {
		idea, err := l.store.GetPlanningIdea(ctx, id)
		if err != nil || idea.Issue == nil {
			continue
		}
		issue, err := l.tracker.Get(ctx, domain.TrackerID{
			Provider: domain.TrackerProvider(idea.Issue.Provider),
			Native:   idea.Issue.Repo + "#" + strconv.Itoa(idea.Issue.Number),
			Host:     issueHost(*idea.Issue),
		})
		if err != nil {
			l.log.Warn("planning: check issue", "idea", id, "error", err)
			continue
		}
		if issue.State == domain.IssueDone {
			now := l.now()
			if err := l.store.SetPlanningIdeaIssueClosed(ctx, id, &now); err != nil {
				l.log.Warn("planning: record closed issue", "idea", id, "error", err)
				continue
			}
			l.settleAfterWrite(ctx, idea.ChatSessionID)
		}
	}
}
