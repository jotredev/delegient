package pr

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// providerTimeout bounds each question to the provider, so a connection that
// stops answering does not hold up the deletion.
const providerTimeout = 20 * time.Second

// BranchDiscardStore is what deleting an orchestrator's branches reads.
type BranchDiscardStore interface {
	ListProjects(ctx context.Context) ([]domain.ProjectRecord, error)
	ListWorkspaceRepos(ctx context.Context, projectID string) ([]domain.WorkspaceRepoRecord, error)
	ListAllSessions(ctx context.Context) ([]domain.SessionRecord, error)
	ListPRsBySession(ctx context.Context, id domain.SessionID) ([]domain.PullRequest, error)
	ListWorkflowPlans(ctx context.Context, projectID domain.ProjectID) ([]domain.WorkflowPlan, error)
	ListReportedPRURLs(ctx context.Context, id domain.SessionID) ([]string, error)
	GetSessionCreatedBranch(ctx context.Context, id domain.SessionID) (string, error)
	GetSessionRenamedBranch(ctx context.Context, id domain.SessionID) (string, error)
}

// BranchDiscard deletes, when an orchestrator is deleted, the branches that it
// and its workers created, merged or not. Which branch is theirs follows the
// same rule as BranchCleanup.
type BranchDiscard struct {
	Store BranchDiscardStore
	Git   ports.DiscardBranchWorkspace
	// SCM is nil when no provider is connected.
	SCM           ports.SCMBranchDiscarder
	DefaultBranch func(context.Context, domain.ProjectRecord) (string, error)
	// SessionBranches are the branches this installation generates for a session.
	SessionBranches func(domain.ProjectRecord, domain.SessionRecord) []string
	Logger          *slog.Logger
}

// discardRepo is one repository of the project.
type discardRepo struct {
	name, path, origin, defaultBranch string
	// label is the name the alert gives it: that of the unmerged-work check.
	label string
	only  bool // the project's only repository
}

// discardTarget is one branch as it was when the deletion was confirmed.
type discardTarget struct {
	repo     discardRepo
	scm      ports.SCMRepo
	hasSCM   bool
	branch   string
	localTip string
	owner    domain.SessionID
	// listed are its unmerged commits, which the person is told about.
	listed []string
	// merged and base are commits that hold nothing of its own.
	merged    []string
	base      string
	onRemote  bool
	localOnly bool // a local copy under another name; the provider is left alone
	blocked   string
	blockedBy string
	// keptRemote is a copy at the provider that nothing shows the session
	// pushed: it stays and is named.
	keptRemote bool
}

// PlanDiscard settles which branches go, and which unmerged commits go with
// them, while the records that prove it still exist. merged are the last commits
// of their pull requests already in the default branch. It reads this computer
// only; run the plan once their folders are released.
func (d *BranchDiscard) PlanDiscard(ctx context.Context, orchestrator domain.SessionRecord, workers []domain.SessionRecord, merged []string) (domain.BranchDiscardPlan, error) {
	none := domain.BranchDiscardPlan{Run: func(context.Context) []domain.KeptBranch { return nil }}
	projects, err := d.Store.ListProjects(ctx)
	if err != nil {
		return none, err
	}
	i := slices.IndexFunc(projects, func(p domain.ProjectRecord) bool { return p.ID == string(orchestrator.ProjectID) })
	if i < 0 || projects[i].Kind.WithDefault() == domain.ProjectKindScratch {
		return none, nil
	}
	project := projects[i]
	all, err := d.Store.ListAllSessions(ctx)
	if err != nil {
		return none, err
	}
	state := cleanupState{project: project, sessions: map[domain.SessionID]domain.SessionRecord{}, prs: map[domain.SessionID][]domain.PullRequest{}}
	for _, rec := range all {
		if rec.ProjectID != orchestrator.ProjectID {
			continue
		}
		state.sessions[rec.ID] = rec
		if state.prs[rec.ID], err = d.Store.ListPRsBySession(ctx, rec.ID); err != nil {
			return none, err
		}
	}
	if state.plans, err = d.Store.ListWorkflowPlans(ctx, orchestrator.ProjectID); err != nil {
		return none, err
	}
	family := append([]domain.SessionRecord{orchestrator}, workers...)
	reported, created := map[domain.SessionID][]string{}, map[domain.SessionID]string{}
	renamed := map[domain.SessionID]string{}
	for _, rec := range family {
		if reported[rec.ID], err = d.Store.ListReportedPRURLs(ctx, rec.ID); err != nil {
			return none, err
		}
		if created[rec.ID], err = d.Store.GetSessionCreatedBranch(ctx, rec.ID); err != nil {
			return none, err
		}
		if renamed[rec.ID], err = d.Store.GetSessionRenamedBranch(ctx, rec.ID); err != nil {
			return none, err
		}
	}
	repos, err := d.repos(ctx, project)
	if err != nil {
		return none, err
	}

	var targets []discardTarget
	var unread []domain.KeptBranch
	for _, repo := range repos {
		found, err := d.planRepo(ctx, state, repo, family, reported, created, renamed, merged)
		if err != nil {
			d.Logger.Warn("branch discard: repository not read", "path", repo.path, "err", err)
			unread = append(unread, domain.KeptBranch{Repo: repo.name, Reason: domain.KeptFailed, Detail: err.Error()})
			continue
		}
		targets = append(targets, found...)
	}
	plan := domain.BranchDiscardPlan{Run: func(ctx context.Context) []domain.KeptBranch {
		return append(slices.Clone(unread), d.run(ctx, targets)...)
	}}
	for _, t := range targets {
		for _, sha := range t.listed {
			plan.Unmerged = append(plan.Unmerged, domain.UnmergedBranch{Repo: t.repo.label, Branch: t.branch, HeadSHA: sha, SessionID: t.owner})
		}
	}
	return plan, nil
}

func (d *BranchDiscard) repos(ctx context.Context, project domain.ProjectRecord) ([]discardRepo, error) {
	defaultBranch, err := d.DefaultBranch(ctx, project)
	if err != nil {
		// Without it the provider's own answer still protects the default one.
		d.Logger.Warn("branch discard: default branch unknown", "project", project.ID, "err", err)
	}
	root := discardRepo{path: project.Path, origin: project.RepoOriginURL, defaultBranch: defaultBranch, only: true}
	if project.Kind.WithDefault() != domain.ProjectKindWorkspace {
		return []discardRepo{root}, nil
	}
	children, err := d.Store.ListWorkspaceRepos(ctx, project.ID)
	if err != nil {
		return nil, err
	}
	root.only, root.label = false, domain.RootWorkspaceRepoName
	repos := []discardRepo{root}
	for _, child := range children {
		repos = append(repos, discardRepo{
			name: child.Name, label: child.Name, path: filepath.Join(project.Path, child.RelativePath),
			origin: child.RepoOriginURL, defaultBranch: child.DefaultBranch,
		})
	}
	return repos, nil
}

func (d *BranchDiscard) planRepo(ctx context.Context, state cleanupState, repo discardRepo, family []domain.SessionRecord, reported map[domain.SessionID][]string, created, renamed map[domain.SessionID]string, merged []string) ([]discardTarget, error) {
	upstreams, err := d.Git.LocalBranches(ctx, repo.path)
	if err != nil {
		return nil, err
	}
	local, origin, err := d.Git.BranchTips(ctx, repo.path)
	if err != nil {
		return nil, err
	}
	origins, err := d.Git.BranchOrigins(ctx, repo.path)
	if err != nil {
		return nil, err
	}
	var scm ports.SCMRepo
	var hasSCM bool
	if d.SCM != nil {
		scm, hasSCM = d.SCM.ParseRepository(repo.origin)
	}
	// From here on a pull request of this repository has an empty Repo.
	here := state
	here.prs = map[domain.SessionID][]domain.PullRequest{}
	for id, prs := range state.prs {
		for _, pr := range prs {
			if hasSCM && strings.EqualFold(pr.Repo, scm.Repo) || !hasSCM && repo.only {
				pr.Repo = ""
				here.prs[id] = append(here.prs[id], pr)
			}
		}
	}

	names := maps.Clone(origin)
	maps.Copy(names, local)
	orchestrator := family[0].ID
	owned, others, issue := map[string]bool{}, map[string]domain.SessionID{}, map[string]bool{}
	owners, bases := map[string]domain.SessionID{}, map[domain.SessionID]string{}
	// taskNamed are the branches Delegient renamed from a session's temporary one.
	taskNamed := map[string]bool{}
	for _, rec := range family {
		bases[rec.ID] = rec.Metadata.DiffBaseSHA
		for _, generated := range d.SessionBranches(state.project, rec) {
			own, rest := here.workerBranches(rec, cleanupJob{}, generated, names, reported[rec.ID])
			// The suffixed branch its spawn created when the generated one
			// was taken.
			if branch := created[rec.ID]; names[branch] != "" && strings.HasPrefix(branch, generated+"-") {
				owned[branch], owners[branch] = true, rec.ID
			}
			for _, branch := range own {
				owned[branch], owners[branch] = true, rec.ID
			}
			for _, branch := range rest {
				others[branch] = rec.ID
			}
			for branch := range local {
				fromOwn := slices.ContainsFunc(origins.RenamedFrom[branch], func(from string) bool { return namedAfter(from, generated) })
				// Once the log of the rename expired, only the record tells. A
				// branch made again under that name has a log of its own.
				recorded := branch == created[rec.ID] && namedAfter(renamed[rec.ID], generated) &&
					!origins.Created[branch] && len(origins.RenamedFrom[branch]) == 0
				if fromOwn || recorded {
					owned[branch], taskNamed[branch], owners[branch] = true, true, rec.ID
				}
			}
		}
	}
	for _, plan := range state.plans {
		if plan.OrchestratorSessionID == orchestrator && plan.IssueBranch != "" {
			issue[plan.IssueBranch], owned[plan.IssueBranch] = true, true
			owners[plan.IssueBranch] = orchestrator
		}
	}
	// A local branch under another name is a worker's copy only when its
	// session created it, still records it and it follows a branch of theirs.
	copies := map[string]bool{}
	for _, rec := range family {
		branch := created[rec.ID]
		if _, there := local[branch]; !there || owned[branch] {
			continue
		}
		if branch == rec.Metadata.Branch && owned[upstreams[branch]] {
			copies[branch], owners[branch] = true, rec.ID
		} else {
			others[branch] = rec.ID
		}
	}
	// A session's own branch that nothing shows it created is named, never left
	// in silence.
	for _, rec := range family {
		if branch := rec.Metadata.Branch; branch != "" && !owned[branch] && !copies[branch] {
			others[branch] = rec.ID
		}
	}

	blocked := state.discardBlocked(repo, family)
	headsOf := map[string][]string{}
	for _, rec := range family {
		for _, pr := range here.prs[rec.ID] {
			if !pr.HeadFromFork && pr.HeadSHA != "" {
				headsOf[pr.SourceBranch] = append(headsOf[pr.SourceBranch], pr.HeadSHA)
			}
		}
	}
	var targets []discardTarget
	var failed error
	add := func(branch string, localOnly bool) {
		t := discardTarget{repo: repo, scm: scm, hasSCM: hasSCM, branch: branch, localTip: local[branch], localOnly: localOnly,
			owner: owners[branch], merged: merged, base: bases[owners[branch]]}
		t.onRemote = !localOnly && (origin[branch] != "" || len(headsOf[branch]) > 0)
		// A renamed branch's copy at the provider goes only with proof that it
		// was pushed from here.
		if taskNamed[branch] && t.onRemote && len(headsOf[branch]) == 0 && !origins.Pushed[branch] {
			targets = append(targets, discardTarget{repo: repo, branch: branch, keptRemote: true})
			t.onRemote, t.localOnly = false, true
		}
		if t.localTip == "" && !t.onRemote {
			return
		}
		if b, ok := blocked[branch]; ok {
			t.blocked, t.blockedBy = b.reason, b.by
			targets = append(targets, t)
			return
		}
		tips := []string{t.localTip}
		if !localOnly {
			tips = append(tips, origin[branch])
		}
		// Only its pull requests say where the provider's copy was.
		if t.localTip == "" && origin[branch] == "" {
			tips = headsOf[branch]
		}
		var err error
		if t.listed, err = d.unmerged(ctx, t, tips); err != nil {
			failed = err
		}
		targets = append(targets, t)
	}
	maps.Copy(owned, copies)
	// The issue branch goes last: the pull requests into it close first.
	for _, branch := range slices.Sorted(maps.Keys(owned)) {
		if !issue[branch] {
			add(branch, copies[branch])
		}
	}
	for _, branch := range slices.Sorted(maps.Keys(issue)) {
		add(branch, false)
	}
	// A renamed branch pushed under another name leaves that copy behind.
	for _, name := range slices.Sorted(maps.Keys(origin)) {
		if _, used := blocked[name]; used || owned[name] || others[name] != "" || !origins.Pushed[name] {
			continue
		}
		for branch := range taskNamed {
			if upstreams[branch] == name || origin[name] == local[branch] {
				targets = append(targets, discardTarget{repo: repo, branch: name, keptRemote: true})
				break
			}
		}
	}
	for _, branch := range slices.Sorted(maps.Keys(others)) {
		if _, used := blocked[branch]; owned[branch] || used {
			continue
		}
		// Named only while it is there: a merged one may be long gone.
		if local[branch] != "" || origin[branch] != "" {
			targets = append(targets, discardTarget{repo: repo, branch: branch, localTip: local[branch],
				onRemote: origin[branch] != "", blocked: domain.KeptNotCreated, blockedBy: string(others[branch])})
		}
	}
	return targets, failed
}

// unmerged are the tips that hold work the default branch does not have,
// leaving out one that another of them contains.
func (d *BranchDiscard) unmerged(ctx context.Context, t discardTarget, tips []string) ([]string, error) {
	var out []string
	for _, tip := range tips {
		if tip == "" || d.integrated(ctx, t, tip) {
			continue
		}
		covered, err := d.within(ctx, t.repo.path, tip, out)
		if err != nil {
			return nil, err
		}
		if covered {
			continue
		}
		var rest []string
		for _, other := range out {
			contained, err := d.Git.ContainsCommit(ctx, t.repo.path, other, tip)
			if err != nil {
				return nil, err
			}
			if !contained {
				rest = append(rest, other)
			}
		}
		rest = append(rest, tip)
		out = rest
	}
	return out, nil
}

// integrated reports a commit that holds nothing of the branch's own. What
// cannot be checked is not integrated.
func (d *BranchDiscard) integrated(ctx context.Context, t discardTarget, commit string) bool {
	if commit == t.base {
		return true
	}
	ok, err := d.Git.CommitIntegrated(ctx, t.repo.path, commit, t.repo.defaultBranch, t.merged)
	if err != nil {
		d.Logger.Warn("branch discard: commit not compared", "branch", t.branch, "err", err)
	}
	return err == nil && ok
}

// within reports whether commit is one of commits or an ancestor of one.
func (d *BranchDiscard) within(ctx context.Context, repo, commit string, commits []string) (bool, error) {
	for _, of := range commits {
		if of == commit {
			return true, nil
		}
		if contained, err := d.Git.ContainsCommit(ctx, repo, commit, of); err != nil || contained {
			return contained, err
		}
	}
	return false, nil
}

type branchBlock struct{ reason, by string }

// discardBlocked is what must stay whoever created it: the default branch, and
// what another session, plan or pull request uses.
func (s cleanupState) discardBlocked(repo discardRepo, family []domain.SessionRecord) map[string]branchBlock {
	ours := func(id domain.SessionID) bool {
		return slices.ContainsFunc(family, func(rec domain.SessionRecord) bool { return rec.ID == id })
	}
	blocked := map[string]branchBlock{}
	for id, prs := range s.prs {
		for _, pr := range prs {
			if !ours(id) && !pr.Merged && !pr.Closed && !pr.HeadFromFork {
				blocked[pr.SourceBranch] = branchBlock{domain.KeptOtherPR, string(id)}
			}
		}
	}
	for _, plan := range s.plans {
		if id := plan.OrchestratorSessionID; id != "" && !ours(id) {
			blocked[plan.IssueBranch] = branchBlock{domain.KeptInUse, string(id)}
		}
	}
	for _, rec := range s.sessions {
		branch := rec.Metadata.Branch
		generated := strings.HasPrefix(branch, domain.SessionBranchPrefix+"/") || strings.HasPrefix(branch, domain.LegacySessionBranchPrefix+"/")
		if !ours(rec.ID) && (!rec.IsTerminated || rec.Kind == domain.KindOrchestrator && generated) {
			blocked[branch] = branchBlock{domain.KeptInUse, string(rec.ID)}
		}
	}
	if repo.defaultBranch != "" {
		blocked[repo.defaultBranch] = branchBlock{reason: domain.KeptDefault}
	}
	return blocked
}

func (d *BranchDiscard) run(ctx context.Context, targets []discardTarget) []domain.KeptBranch {
	var kept []domain.KeptBranch
	gone := map[string]bool{}         // repository path and branch
	unreachable := map[string]error{} // repository path
	for _, t := range targets {
		keep := func(remote bool, reason, detail string) {
			kept = append(kept, domain.KeptBranch{Repo: t.repo.name, Branch: t.branch, Remote: remote, Reason: reason, Detail: detail})
		}
		local, _, err := d.Git.BranchTips(ctx, t.repo.path)
		if err != nil {
			keep(false, domain.KeptFailed, err.Error())
			continue
		}
		if t.keptRemote {
			keep(true, domain.KeptNotCreated, "")
			continue
		}
		tip := local[t.branch]
		if t.blocked != "" {
			if tip != "" || t.onRemote {
				keep(false, t.blocked, t.blockedBy)
			}
			continue
		}
		if tip != "" {
			folder, err := d.Git.CheckedOutAt(ctx, t.repo.path, t.branch)
			switch {
			case err != nil:
				keep(false, domain.KeptFailed, err.Error())
				continue
			case folder != "":
				keep(false, domain.KeptCheckedOut, folder)
				continue
			}
			accepted, err := d.accepted(ctx, t, tip)
			if err != nil {
				keep(false, domain.KeptFailed, err.Error())
				continue
			}
			if !accepted {
				keep(false, domain.KeptNewCommits, "")
				continue
			}
		}
		if !t.localOnly && !d.discardRemote(ctx, t, gone, unreachable, keep) {
			continue
		}
		if tip != "" {
			if err := d.Git.DeleteBranchAt(ctx, t.repo.path, t.branch, tip); err != nil {
				keep(false, domain.KeptFailed, err.Error())
				continue
			}
		}
		gone[t.repo.path+"\x00"+t.branch] = true
	}
	return kept
}

// discardRemote deletes the provider's copy. It reports whether this computer's
// copy may go: yes when it is gone, and also when it could not be reached.
func (d *BranchDiscard) discardRemote(ctx context.Context, t discardTarget, gone map[string]bool, unreachable map[string]error, keep func(remote bool, reason, detail string)) bool {
	// A branch never pushed leaves nothing to report when it cannot be asked.
	unreached := func(reason, detail string) bool {
		if t.onRemote {
			keep(true, reason, detail)
		}
		return true
	}
	if !t.hasSCM {
		return unreached(domain.KeptNoProvider, "")
	}
	// One failure to connect is enough: each further one would wait it out.
	if err := unreachable[t.repo.path]; err != nil {
		return unreached(domain.KeptUnreachable, err.Error())
	}
	failed := func(err error) bool {
		var network net.Error
		if errors.As(err, &network) || errors.Is(err, context.DeadlineExceeded) {
			unreachable[t.repo.path] = err
		}
		return unreached(domain.KeptUnreachable, err.Error())
	}
	ctx, cancel := context.WithTimeout(ctx, providerTimeout)
	defer cancel()
	branch, err := d.SCM.InspectBranch(ctx, t.scm, t.branch)
	if err != nil {
		return failed(err)
	}
	if branch.Tip != "" {
		switch {
		case branch.Default:
			keep(false, domain.KeptDefault, "")
			return false
		case branch.Protected:
			keep(false, domain.KeptProtected, "")
			return false
		case slices.ContainsFunc(branch.BasePRs, func(head string) bool { return head == "" || !gone[t.repo.path+"\x00"+head] }):
			keep(false, domain.KeptOtherPR, "")
			return false
		}
		accepted, err := d.accepted(ctx, t, branch.Tip)
		if err != nil {
			keep(false, domain.KeptFailed, err.Error())
			return false
		}
		if !accepted {
			keep(false, domain.KeptNewCommits, "")
			return false
		}
		refused, err := d.SCM.DeleteBranchAt(ctx, t.scm, t.branch, branch.Tip)
		if err != nil {
			return failed(err)
		}
		if refused != "" {
			keep(false, domain.KeptRefused, refused)
			return false
		}
	}
	// Only the record of it: a failure changes nothing at the provider.
	if err := d.Git.ForgetOriginBranch(ctx, t.repo.path, t.branch); err != nil {
		d.Logger.Warn("branch discard: forget origin branch", "branch", t.branch, "err", err)
	}
	return true
}

// accepted reports whether deleting tip loses nothing the person was not told
// about.
func (d *BranchDiscard) accepted(ctx context.Context, t discardTarget, tip string) (bool, error) {
	if d.integrated(ctx, t, tip) {
		return true, nil
	}
	return d.within(ctx, t.repo.path, tip, t.listed)
}
