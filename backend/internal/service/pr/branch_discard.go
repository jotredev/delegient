package pr

import (
	"context"
	"log/slog"
	"maps"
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
	only                              bool // the project's only repository
}

// discardTarget is one branch as it was when the deletion was confirmed.
type discardTarget struct {
	repo     discardRepo
	scm      ports.SCMRepo
	hasSCM   bool
	branch   string
	localTip string
	// seen are the commits the person was told about.
	seen      []string
	onRemote  bool
	localOnly bool // a local copy under another name; the provider is left alone
	blocked   string
	blockedBy string
}

// PlanDiscard settles which branches go, and at which commit, while the
// records that prove it still exist. Run it once their folders are released; it
// returns what stayed, and can be repeated.
func (d *BranchDiscard) PlanDiscard(ctx context.Context, orchestrator domain.SessionRecord, workers []domain.SessionRecord) (func(context.Context) []domain.KeptBranch, error) {
	projects, err := d.Store.ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(projects, func(p domain.ProjectRecord) bool { return p.ID == string(orchestrator.ProjectID) })
	if i < 0 || projects[i].Kind.WithDefault() == domain.ProjectKindScratch {
		return func(context.Context) []domain.KeptBranch { return nil }, nil
	}
	project := projects[i]
	all, err := d.Store.ListAllSessions(ctx)
	if err != nil {
		return nil, err
	}
	state := cleanupState{project: project, sessions: map[domain.SessionID]domain.SessionRecord{}, prs: map[domain.SessionID][]domain.PullRequest{}}
	for _, rec := range all {
		if rec.ProjectID != orchestrator.ProjectID {
			continue
		}
		state.sessions[rec.ID] = rec
		if state.prs[rec.ID], err = d.Store.ListPRsBySession(ctx, rec.ID); err != nil {
			return nil, err
		}
	}
	if state.plans, err = d.Store.ListWorkflowPlans(ctx, orchestrator.ProjectID); err != nil {
		return nil, err
	}
	family := append([]domain.SessionRecord{orchestrator}, workers...)
	reported, created := map[domain.SessionID][]string{}, map[domain.SessionID]string{}
	for _, rec := range family {
		if reported[rec.ID], err = d.Store.ListReportedPRURLs(ctx, rec.ID); err != nil {
			return nil, err
		}
		if created[rec.ID], err = d.Store.GetSessionCreatedBranch(ctx, rec.ID); err != nil {
			return nil, err
		}
	}
	repos, err := d.repos(ctx, project)
	if err != nil {
		return nil, err
	}

	var targets []discardTarget
	var unread []domain.KeptBranch
	for _, repo := range repos {
		found, err := d.planRepo(ctx, state, repo, family, reported, created)
		if err != nil {
			d.Logger.Warn("branch discard: repository not read", "path", repo.path, "err", err)
			unread = append(unread, domain.KeptBranch{Repo: repo.name, Reason: domain.KeptFailed, Detail: err.Error()})
			continue
		}
		targets = append(targets, found...)
	}
	return func(ctx context.Context) []domain.KeptBranch {
		return append(slices.Clone(unread), d.run(ctx, targets)...)
	}, nil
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
	root.only = false
	repos := []discardRepo{root}
	for _, child := range children {
		repos = append(repos, discardRepo{
			name: child.Name, path: filepath.Join(project.Path, child.RelativePath),
			origin: child.RepoOriginURL, defaultBranch: child.DefaultBranch,
		})
	}
	return repos, nil
}

func (d *BranchDiscard) planRepo(ctx context.Context, state cleanupState, repo discardRepo, family []domain.SessionRecord, reported map[domain.SessionID][]string, created map[domain.SessionID]string) ([]discardTarget, error) {
	upstreams, err := d.Git.LocalBranches(ctx, repo.path)
	if err != nil {
		return nil, err
	}
	local, origin, err := d.Git.BranchTips(ctx, repo.path)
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
	for _, rec := range family {
		for _, generated := range d.SessionBranches(state.project, rec) {
			own, rest := here.workerBranches(rec, cleanupJob{}, generated, names, reported[rec.ID])
			// The suffixed branch its spawn created when the generated one
			// was taken.
			if branch := created[rec.ID]; names[branch] != "" && strings.HasPrefix(branch, generated+"-") {
				owned[branch] = true
			}
			for _, branch := range own {
				owned[branch] = true
			}
			for _, branch := range rest {
				others[branch] = rec.ID
			}
		}
	}
	for _, plan := range state.plans {
		if plan.OrchestratorSessionID == orchestrator && plan.IssueBranch != "" {
			issue[plan.IssueBranch], owned[plan.IssueBranch] = true, true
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
			copies[branch] = true
		} else {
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
	add := func(branch string, localOnly bool) {
		t := discardTarget{repo: repo, scm: scm, hasSCM: hasSCM, branch: branch, localTip: local[branch], localOnly: localOnly}
		t.onRemote = !localOnly && (origin[branch] != "" || len(headsOf[branch]) > 0)
		if t.localTip == "" && !t.onRemote {
			return
		}
		if !localOnly {
			t.seen = slices.Clone(headsOf[branch])
		}
		if t.localTip != "" {
			t.seen = append(t.seen, t.localTip)
		}
		if len(t.seen) == 0 {
			t.seen = []string{origin[branch]}
		}
		if b, ok := blocked[branch]; ok {
			t.blocked, t.blockedBy = b.reason, b.by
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
	return targets, nil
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
	gone := map[string]bool{} // repository path and branch
	for _, t := range targets {
		keep := func(remote bool, reason, detail string) {
			kept = append(kept, domain.KeptBranch{Repo: t.repo.name, Branch: t.branch, Remote: remote, Reason: reason, Detail: detail})
		}
		local, _, err := d.Git.BranchTips(ctx, t.repo.path)
		if err != nil {
			keep(false, domain.KeptFailed, err.Error())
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
			case tip != t.localTip:
				keep(false, domain.KeptNewCommits, "")
				continue
			}
		}
		if !t.localOnly && !d.discardRemote(ctx, t, gone, keep) {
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
func (d *BranchDiscard) discardRemote(ctx context.Context, t discardTarget, gone map[string]bool, keep func(remote bool, reason, detail string)) bool {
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
	ctx, cancel := context.WithTimeout(ctx, providerTimeout)
	defer cancel()
	branch, err := d.SCM.InspectBranch(ctx, t.scm, t.branch)
	if err != nil {
		return unreached(domain.KeptUnreachable, err.Error())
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
		seen, err := d.saw(ctx, t, branch.Tip)
		if err != nil {
			keep(false, domain.KeptFailed, err.Error())
			return false
		}
		if !seen {
			keep(false, domain.KeptNewCommits, "")
			return false
		}
		refused, err := d.SCM.DeleteBranchAt(ctx, t.scm, t.branch, branch.Tip)
		if err != nil {
			return unreached(domain.KeptUnreachable, err.Error())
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

// saw reports whether tip holds nothing beyond what the person was told about.
func (d *BranchDiscard) saw(ctx context.Context, t discardTarget, tip string) (bool, error) {
	for _, seen := range t.seen {
		if seen == tip {
			return true, nil
		}
		if contained, err := d.Git.ContainsCommit(ctx, t.repo.path, tip, seen); err != nil || contained {
			return contained, err
		}
	}
	return false, nil
}
