package planning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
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

// launchLedger is what a launch's orchestrator produced, kept in the data
// folder because deleting an orchestrator deletes its pull request records.
type launchLedger struct {
	PlanID  string               `json:"planId,omitempty"`
	FinalPR *ledgerPR            `json:"finalPr,omitempty"`
	PRs     map[string]*ledgerPR `json:"prs,omitempty"`
	// Working holds the workers last seen with no pull request yet.
	Working map[domain.SessionID]bool `json:"working,omitempty"`
}

type ledgerPR struct {
	URL    string `json:"url"`
	Number int    `json:"number"`
	Merged bool   `json:"merged,omitempty"`
	Closed bool   `json:"closed,omitempty"`
	// Watched is set while a live session's observer keeps the record current.
	Watched bool `json:"-"`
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
	}
}

func (l *Launcher) sweepProject(ctx context.Context, project domain.ProjectID) error {
	launches, err := l.store.ListPlanningProjectLaunches(ctx, project)
	if err != nil {
		return err
	}
	open := map[domain.SessionID][]domain.PlanningLaunch{}
	for _, launch := range launches {
		if launch.IntegratedAt == nil {
			open[launch.OrchestratorSessionID] = append(open[launch.OrchestratorSessionID], launch)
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
		if err := l.follow(ctx, project, orchestrator, group, sessions); err != nil {
			errs = append(errs, fmt.Errorf("orchestrator %s: %w", orchestrator, err))
		}
	}
	return errors.Join(errs...)
}

// follow updates one orchestrator's ledger and settles its launches.
func (l *Launcher) follow(ctx context.Context, project domain.ProjectID, orchestrator domain.SessionID, group []domain.PlanningLaunch, sessions []domain.SessionRecord) error {
	path := l.ledgerPath(project, orchestrator)
	ledger, err := readLedger(path)
	if err != nil {
		return err
	}
	// A live worker that has not opened a pull request is still working. Once the
	// orchestrator stops, as deleting it does before its workers, they are
	// remembered so that their removal does not pass for finished work.
	live := slices.ContainsFunc(sessions, func(rec domain.SessionRecord) bool {
		return rec.ID == orchestrator && !rec.IsTerminated
	})
	if live || ledger.Working == nil {
		ledger.Working = map[domain.SessionID]bool{}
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
			pr := ledger.pr(fact.URL, fact.Number)
			pr.Merged = pr.Merged || fact.Merged
			pr.Closed = fact.Closed && !pr.Merged
			pr.Watched = !rec.IsTerminated
		}
		switch {
		case rec.Kind != domain.KindWorker:
		case len(facts) > 0:
			delete(ledger.Working, rec.ID)
		case !rec.IsTerminated:
			ledger.Working[rec.ID] = true
		}
	}

	plan, planned := l.launchPlan(ctx, orchestrator, ledger.PlanID)
	if planned {
		ledger.PlanID = plan.ID
		if plan.FinalPR != nil && plan.FinalPR.URL != "" {
			if ledger.FinalPR == nil || ledger.FinalPR.URL != plan.FinalPR.URL {
				ledger.FinalPR = &ledgerPR{URL: plan.FinalPR.URL, Number: plan.FinalPR.Number}
			}
			ledger.FinalPR.Merged = ledger.FinalPR.Merged || plan.FinalPR.State == "merged"
			if known, ok := ledger.PRs[plan.FinalPR.URL]; ok {
				ledger.FinalPR.Watched = known.Watched
				ledger.FinalPR.Merged = ledger.FinalPR.Merged || known.Merged
			}
		}
		if err := l.tiePlanIssue(ctx, project, group, plan); err != nil {
			return err
		}
	}

	l.refresh(ctx, project, orchestrator, &ledger)

	var integrated bool
	if ledger.PlanID != "" {
		integrated = (planned && plan.Status == string(domain.WorkflowPlanIntegrated)) ||
			(ledger.FinalPR != nil && ledger.FinalPR.Merged)
	} else {
		integrated = len(ledger.Working) == 0 && len(ledger.PRs) > 0
		for _, pr := range ledger.PRs {
			integrated = integrated && pr.Merged
		}
	}
	if !integrated {
		return writeLedger(path, ledger)
	}
	for _, launch := range group {
		if err := l.store.MarkPlanningLaunchIntegrated(ctx, launch.ID, l.now()); err != nil {
			return err
		}
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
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
		if repo.Native == "" {
			if repo, err = l.sessions.ProjectTrackerRepo(ctx, project); err != nil {
				return err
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

// refresh reads from the provider the pull requests no live session watches.
func (l *Launcher) refresh(ctx context.Context, project domain.ProjectID, orchestrator domain.SessionID, ledger *launchLedger) {
	if l.prs == nil {
		return
	}
	var stale []*ledgerPR
	if ledger.PlanID != "" {
		// With a plan only the final pull request decides.
		if pr := ledger.FinalPR; pr != nil && !pr.Merged && !pr.Watched {
			stale = append(stale, pr)
		}
	} else {
		for _, pr := range ledger.PRs {
			if !pr.Merged && !pr.Watched {
				stale = append(stale, pr)
			}
		}
	}
	var refs []ports.SCMPRRef
	var asked []*ledgerPR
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
			}
		}
	}
}

func (l *Launcher) ledgerPath(project domain.ProjectID, orchestrator domain.SessionID) string {
	return filepath.Join(l.dataDir, "planning", "launches", filepath.Base(string(project)), filepath.Base(string(orchestrator))+".json")
}

func (ledger *launchLedger) pr(address string, number int) *ledgerPR {
	if ledger.PRs == nil {
		ledger.PRs = map[string]*ledgerPR{}
	}
	pr, ok := ledger.PRs[address]
	if !ok {
		pr = &ledgerPR{URL: address, Number: number}
		ledger.PRs[address] = pr
	}
	return pr
}

func readLedger(path string) (launchLedger, error) {
	var ledger launchLedger
	raw, err := os.ReadFile(filepath.Clean(path))
	if os.IsNotExist(err) {
		return ledger, nil
	}
	if err != nil {
		return ledger, err
	}
	err = json.Unmarshal(raw, &ledger)
	return ledger, err
}

func writeLedger(path string, ledger launchLedger) error {
	if ledger.PlanID == "" && len(ledger.PRs) == 0 && len(ledger.Working) == 0 && ledger.FinalPR == nil {
		return nil
	}
	raw, err := json.Marshal(ledger)
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(filepath.Clean(path)); err == nil && slices.Equal(old, raw) {
		return nil
	}
	return atomicWrite(path, string(raw))
}
