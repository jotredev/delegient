// Package issuecopy keeps one read-only checkout per orchestrator holding what
// its issue has delivered: the issue branch or, for a single worker without one,
// that worker's pull request. The person browses it and opens terminals in it.
// It only reads branches: it never commits, pushes or moves one, installs
// nothing and copies no untracked file into the checkout.
package issuecopy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/process"
)

const (
	rootName = "issue-copies"
	// refPrefix holds, per installation and orchestrator, the tips last read
	// (branch-*, pull-*), what to compare with (base), whose content it
	// holds (issue/*), whether it is still shown (inactive), the one the checkout was put on (head), the one it was
	// last being moved to (next) and the mark of one being created. None is a branch.
	refPrefix = "refs/delegient/issue-copy/"

	// UpdateInterval is how often a copy is brought up to date.
	UpdateInterval = 30 * time.Second
	// retryInterval spaces the attempts to create a copy that has nothing to
	// show yet, since a single view asks for the folder many times.
	retryInterval = 5 * time.Second
	fetchTimeout  = 30 * time.Second
	syncTimeout   = 3 * time.Minute
)

// Store is what deciding a copy's content reads.
type Store interface {
	GetSession(ctx context.Context, id domain.SessionID) (domain.SessionRecord, bool, error)
	GetProject(ctx context.Context, id string) (domain.ProjectRecord, bool, error)
	GetWorkflowPlanByOrchestrator(ctx context.Context, id domain.SessionID) (domain.WorkflowPlan, error)
	OrchestratorPredecessors(ctx context.Context, id domain.SessionID) ([]domain.SessionID, error)
	ListSessions(ctx context.Context, project domain.ProjectID) ([]domain.SessionRecord, error)
	ListPRsBySession(ctx context.Context, id domain.SessionID) ([]domain.PullRequest, error)
}

// Copies owns every orchestrator's checkout.
type Copies struct {
	store Store
	root  string
	// refs prefixes this installation's private refs.
	refs     string
	log      *slog.Logger
	now      func() time.Time
	onChange func(domain.SessionID)

	mu      sync.Mutex
	entries map[domain.SessionID]*entry
	// Stop ends stopping, which cuts downloads and lets nothing new start, then
	// waits for running, which only grows under mu while stopping is not over.
	stopping context.Context
	stop     context.CancelFunc
	running  sync.WaitGroup
}

// errStopped leaves a copy as it was: Stop came before it was written to.
var errStopped = errors.New("issue copy: stopping")

type entry struct {
	// work serializes everything that touches one checkout.
	work sync.Mutex

	// The rest is guarded by Copies.mu.
	held bool
	// base is the commit Files last compared the copy with.
	base        string
	syncedAt    time.Time
	syncing     bool
	subscribers map[chan struct{}]struct{}
}

// New returns the copies kept under dataDir.
func New(store Store, dataDir string, log *slog.Logger) *Copies {
	if log == nil {
		log = slog.Default()
	}
	stopping, stop := context.WithCancel(context.Background())
	return &Copies{
		stopping: stopping, stop: stop,
		store: store, root: filepath.Join(dataDir, rootName), refs: refPrefix + shortHash(filepath.Clean(dataDir)) + "/", log: log,
		now: time.Now, entries: map[domain.SessionID]*entry{},
	}
}

// OnChange sets what runs when a copy's content or notice changes. Call it
// before serving.
func (c *Copies) OnChange(fn func(domain.SessionID)) { c.onChange = fn }

// Dir returns the orchestrator's checkout, creating it the first time there is
// something delivered to put in it. false means the caller shows the
// orchestrator's own folder.
func (c *Copies) Dir(ctx context.Context, rec domain.SessionRecord) (string, bool) {
	path, ok := c.path(rec)
	if !ok {
		return "", false
	}
	e := c.entry(rec.ID)
	ready := c.shown(ctx, rec, path)
	c.mu.Lock()
	age := c.now().Sub(e.syncedAt)
	c.mu.Unlock()
	switch {
	case ready:
		// What is there is shown at once; it is refreshed behind the request.
		if age >= UpdateInterval {
			c.syncInBackground(rec.ID)
		}
		return path, true
	case age < retryInterval:
		return "", false
	}
	c.sync(ctx, rec.ID, c.now())
	if !c.shown(ctx, rec, path) {
		return "", false
	}
	return path, true
}

// shown reports a copy that stands for the orchestrator's delivered work.
func (c *Copies) shown(ctx context.Context, rec domain.SessionRecord, path string) bool {
	return isDir(path) && c.complete(ctx, rec, path) && !c.inactive(ctx, rec.ID, path)
}

// Held reports a copy left behind because it holds unsaved changes.
func (c *Copies) Held(id domain.SessionID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[id]
	return e != nil && e.held
}

// Changes signals each time the orchestrator's copy changes, until ctx ends.
// While someone listens, Run also creates the copy once something is delivered.
func (c *Copies) Changes(ctx context.Context, id domain.SessionID) <-chan struct{} {
	e := c.entry(id)
	ch := make(chan struct{}, 1)
	c.mu.Lock()
	if e.subscribers == nil {
		e.subscribers = map[chan struct{}]struct{}{}
	}
	e.subscribers[ch] = struct{}{}
	c.mu.Unlock()
	go func() {
		<-ctx.Done()
		c.mu.Lock()
		delete(e.subscribers, ch)
		c.mu.Unlock()
	}()
	return ch
}

// Run keeps the existing and the watched copies up to date until ctx ends.
func (c *Copies) Run(ctx context.Context) {
	ticker := time.NewTicker(UpdateInterval)
	defer ticker.Stop()
	for {
		c.UpdateAll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// UpdateAll syncs every copy on disk, which is how they are found again after a
// restart, and every one someone is watching.
func (c *Copies) UpdateAll(ctx context.Context) {
	ids := map[domain.SessionID]bool{}
	dirs, _ := filepath.Glob(filepath.Join(c.root, "*", "*"))
	for _, dir := range dirs {
		ids[domain.SessionID(filepath.Base(dir))] = true
	}
	c.mu.Lock()
	for id, e := range c.entries {
		if len(e.subscribers) > 0 {
			ids[id] = true
		}
	}
	c.mu.Unlock()
	for id := range ids {
		if ctx.Err() != nil {
			return
		}
		c.Sync(ctx, id)
	}
}

func (c *Copies) syncInBackground(id domain.SessionID) {
	e := c.entry(id)
	c.mu.Lock()
	defer c.mu.Unlock()
	if e.syncing || c.stopping.Err() != nil {
		return
	}
	e.syncing = true
	c.running.Add(1)
	go func() {
		defer c.running.Done()
		c.Sync(context.Background(), id)
		c.mu.Lock()
		e.syncing = false
		c.mu.Unlock()
	}()
}

// Stop cuts the downloads under way, lets no copy be created or moved from then
// on, and waits until ctx ends for the updates already writing.
func (c *Copies) Stop(ctx context.Context) error {
	c.mu.Lock()
	c.stop()
	c.mu.Unlock()
	done := make(chan struct{})
	go func() {
		c.running.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Sync creates or updates one orchestrator's copy. A copy with unsaved changes
// is left as it is. An ended orchestrator's is never touched.
func (c *Copies) Sync(ctx context.Context, id domain.SessionID) {
	c.sync(ctx, id, time.Time{})
}

// sync is Sync, skipped when another one finished at or after asked: callers
// that waited for it need no second look.
func (c *Copies) sync(ctx context.Context, id domain.SessionID, asked time.Time) {
	e := c.entry(id)
	e.work.Lock()
	defer e.work.Unlock()
	c.mu.Lock()
	skip := c.stopping.Err() != nil || (!asked.IsZero() && !e.syncedAt.Before(asked))
	if !skip {
		c.running.Add(1)
	}
	c.mu.Unlock()
	if skip {
		return
	}
	defer c.running.Done()
	// A caller giving up must not leave a half written checkout behind.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), syncTimeout)
	defer cancel()

	// Read under the lock: a deletion may have removed the copy while waiting.
	rec, ok, err := c.store.GetSession(ctx, id)
	if err != nil || !ok || rec.IsTerminated {
		return
	}
	path, ok := c.path(rec)
	if !ok {
		return
	}
	changed, held, err := c.apply(ctx, rec, path)
	if errors.Is(err, errStopped) {
		return
	}
	if err != nil {
		c.log.Warn("issue copy: update failed", "session", id, "error", err)
	}
	// The comparison can move under a copy that stays put.
	var base string
	if isDir(path) {
		if ref := c.DefaultRef(ctx, rec); ref != "" {
			base, _ = commit(ctx, path, ref)
		}
	}
	c.mu.Lock()
	changed = changed || held != e.held || (e.base != "" && base != "" && base != e.base)
	e.held, e.syncedAt = held, c.now()
	if base != "" {
		e.base = base
	}
	var listeners []chan struct{}
	if changed {
		for ch := range e.subscribers {
			listeners = append(listeners, ch)
		}
	}
	c.mu.Unlock()
	if !changed {
		return
	}
	if c.onChange != nil {
		c.onChange(id)
	}
	for _, ch := range listeners {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (c *Copies) apply(ctx context.Context, rec domain.SessionRecord, path string) (changed, held bool, err error) {
	project, ok, err := c.store.GetProject(ctx, string(rec.ProjectID))
	if err != nil || !ok || project.Kind.WithDefault() != domain.ProjectKindSingleRepo {
		return false, false, err
	}
	repo := project.Path
	complete := isDir(path) && c.complete(ctx, rec, path)
	// Before anything reads the copy, whether it then moves, is retired or stays.
	if complete {
		if err := c.settle(ctx, repo, rec.ID, path); err != nil {
			return false, true, err
		}
	}
	source, ok, err := c.source(ctx, rec)
	if err != nil || !ok {
		if !complete {
			return false, false, err
		}
		if err != nil {
			// A failed read says nothing about the source.
			held, _ = c.unsaved(ctx, repo, rec.ID, path)
			return false, held, err
		}
		return c.retire(ctx, repo, rec.ID, path)
	}
	other := complete && c.otherIssue(ctx, repo, rec.ID, source.issue)
	sha, tracking, fetched, ok := c.tip(ctx, project, rec.ID, source)
	// What a cut download leaves to read is not a reason to change anything.
	if c.stopping.Err() != nil {
		return false, false, errStopped
	}
	if !ok {
		switch {
		case !complete:
			return false, false, nil
		case other:
			// Nothing is known of the new issue, and what is there is not it.
			return c.retire(ctx, repo, rec.ID, path)
		}
		held, _ = c.unsaved(ctx, repo, rec.ID, path)
		return false, held, nil
	}
	nothing := !source.delivered && !aheadOfDefault(ctx, project, tracking, source.defaultBranch, sha)
	if !complete {
		if nothing {
			return false, false, nil
		}
		c.setBase(ctx, project, rec.ID, source, tracking)
		if err := c.create(ctx, repo, rec.ID, path, sha); err != nil {
			return true, false, err
		}
		c.setIssue(ctx, repo, rec.ID, source.issue, sha)
		_, err := c.setInactive(ctx, repo, rec.ID, false)
		return true, false, err
	}
	inactive := c.inactive(ctx, rec.ID, path)
	if nothing && (inactive || other) {
		return c.retire(ctx, repo, rec.ID, path)
	}
	// Another issue's commit is nothing to protect from going back.
	changed, held, err = c.update(ctx, repo, rec.ID, path, sha, fetched || other)
	if err != nil {
		return changed, held, err
	}
	current, ok := commit(ctx, path, "HEAD")
	there := ok && current == sha
	if there {
		c.setIssue(ctx, repo, rec.ID, source.issue, sha)
	}
	// Changes kept from another issue are still read against what they came from.
	if there || !other {
		c.setBase(ctx, project, rec.ID, source, tracking)
	}
	// Shown again only once it holds the new source, or the person's changes.
	if inactive && (held || there) {
		revived, err := c.setInactive(ctx, repo, rec.ID, false)
		return changed || revived, held, err
	}
	return changed, held, nil
}

// retire stops showing a copy whose content no longer stands for the issue, so
// the orchestrator's folder is used again. One with changes stays in sight.
func (c *Copies) retire(ctx context.Context, repo string, id domain.SessionID, path string) (changed, held bool, err error) {
	held, _ = c.unsaved(ctx, repo, id, path)
	changed, err = c.setInactive(ctx, repo, id, !held)
	return changed, held, err
}

// otherIssue reports a copy made for an issue that is not the current one.
func (c *Copies) otherIssue(ctx context.Context, repo string, id domain.SessionID, issue string) bool {
	prefix := c.ref(id, "issue") + "/"
	recorded, err := git(ctx, repo, "for-each-ref", "--format=%(refname)", prefix)
	return err == nil && recorded != "" && !slices.Contains(strings.Fields(recorded), prefix+issue)
}

// setIssue records whose content the copy holds, so it holds across restarts.
func (c *Copies) setIssue(ctx context.Context, repo string, id domain.SessionID, issue, sha string) {
	prefix := c.ref(id, "issue") + "/"
	recorded, err := git(ctx, repo, "for-each-ref", "--format=%(refname)", prefix)
	if err != nil || recorded == prefix+issue {
		return
	}
	for _, ref := range strings.Fields(recorded) {
		_, _ = git(ctx, repo, "update-ref", "-d", ref)
	}
	_, _ = git(ctx, repo, "update-ref", prefix+issue, sha)
}

// inactive reports a copy whose source is gone, so it is no longer shown.
func (c *Copies) inactive(ctx context.Context, id domain.SessionID, path string) bool {
	_, ok := commit(ctx, path, c.ref(id, "inactive"))
	return ok
}

// setInactive records it, so it holds across restarts, and reports a change.
func (c *Copies) setInactive(ctx context.Context, repo string, id domain.SessionID, inactive bool) (bool, error) {
	ref := c.ref(id, "inactive")
	if _, was := commit(ctx, repo, ref); was == inactive {
		return false, nil
	}
	args := []string{"update-ref", "-d", ref}
	if inactive {
		args = []string{"update-ref", ref, c.ref(id, "head")}
	}
	_, err := git(ctx, repo, args...)
	return err == nil, err
}

// setBase records what the copy is compared with. Without tracking, a pull
// request has the base commit it was observed on and an issue branch leaves it
// to the project's default.
func (c *Copies) setBase(ctx context.Context, project domain.ProjectRecord, id domain.SessionID, from source, tracking string) {
	repo, base := project.Path, c.ref(id, "base")
	switch {
	case tracking != "":
		_, _ = git(ctx, repo, "symbolic-ref", base, tracking)
	case from.pull != nil:
		if sha, ok := commit(ctx, repo, from.pull.BaseSHA); ok {
			_, _ = git(ctx, repo, "update-ref", "--no-deref", base, sha)
		}
	default:
		if _, ok := commit(ctx, repo, base); ok {
			_, _ = git(ctx, repo, "update-ref", "--no-deref", "-d", base)
		}
	}
}

// source is where an orchestrator's delivered work is read from.
type source struct {
	// remoteRef is what is fetched from origin.
	remoteRef string
	// issue identifies the planned issue.
	issue string
	// pull is the pull request followed; nil reads a branch of origin.
	pull *domain.PullRequest
	// localRefs are read when origin cannot answer, the first that exists.
	localRefs []string
	// delivered says there is something to show even when the tip adds nothing
	// to the default branch.
	delivered     bool
	defaultBranch string
}

func (c *Copies) source(ctx context.Context, rec domain.SessionRecord) (source, bool, error) {
	replaced, err := c.store.OrchestratorPredecessors(ctx, rec.ID)
	if err != nil {
		return source{}, false, fmt.Errorf("orchestrator predecessors: %w", err)
	}
	family := append([]domain.SessionID{rec.ID}, replaced...)

	var plan domain.WorkflowPlan
	found := false
	for _, id := range family {
		plan, err = c.store.GetWorkflowPlanByOrchestrator(ctx, id)
		if errors.Is(err, domain.ErrWorkflowPlanNotFound) {
			continue
		}
		if err != nil {
			return source{}, false, fmt.Errorf("workflow plan: %w", err)
		}
		found = true
		break
	}
	if !found {
		return source{}, false, nil
	}

	sessions, err := c.store.ListSessions(ctx, rec.ProjectID)
	if err != nil {
		return source{}, false, fmt.Errorf("list sessions: %w", err)
	}
	var workers []domain.SessionID
	// Sync steps run no worker and do not count as parts.
	parts := 0
	planned := plan.IssueNumber
	for _, node := range plan.Nodes {
		if !node.Kind.RunsWorker() {
			continue
		}
		parts++
		if node.SubIssueNumber != 0 {
			planned = node.SubIssueNumber
		}
		if node.WorkerSessionID != "" && !slices.Contains(workers, node.WorkerSessionID) {
			workers = append(workers, node.WorkerSessionID)
		}
	}
	if len(workers) == 0 && parts <= 1 {
		for _, session := range sessions {
			// An earlier issue's worker stays with the orchestrator, so only
			// the planned issue's counts.
			n, ok := domain.ParseIssueNumber(session.IssueID)
			if ok && n == planned && session.Kind == domain.KindWorker && !session.IsTaskPreparation &&
				slices.Contains(family, session.OrchestratorSessionID) {
				workers = append(workers, session.ID)
			}
		}
	}

	out := source{
		issue:         shortHash(strconv.Itoa(plan.IssueNumber) + " " + plan.IssueURL + " " + plan.IssueBranch),
		defaultBranch: plan.DefaultBranch,
	}
	if branch := plan.IssueBranch; branch != "" {
		out.remoteRef = "refs/heads/" + branch
		out.localRefs = []string{"refs/remotes/origin/" + branch, "refs/heads/" + branch}
		for _, id := range workers {
			prs, err := c.store.ListPRsBySession(ctx, id)
			if err != nil {
				return source{}, false, fmt.Errorf("list pull requests: %w", err)
			}
			out.delivered = out.delivered || slices.ContainsFunc(prs, func(pr domain.PullRequest) bool {
				return pr.Merged && pr.TargetBranch == branch
			})
		}
		return out, true, nil
	}

	// Without an issue branch only a single worker has one thing to follow.
	// Several workers then are tries at the same step.
	if len(workers) == 0 || parts > 1 {
		return source{}, false, nil
	}
	var prs []domain.PullRequest
	for _, id := range workers {
		of, err := c.store.ListPRsBySession(ctx, id)
		if err != nil {
			return source{}, false, fmt.Errorf("list pull requests: %w", err)
		}
		prs = append(prs, of...)
	}
	pr, ok := followedPR(prs)
	if !ok {
		// None yet, or every one was closed without being merged.
		return source{}, false, nil
	}
	out.pull = &pr
	// The provider's ref of the pull request, not its branch name: it also
	// reaches a fork's head and outlives a deleted branch.
	if pr.Provider == "gitlab" {
		out.remoteRef = fmt.Sprintf("refs/merge-requests/%d/head", pr.Number)
	} else {
		out.remoteRef = fmt.Sprintf("refs/pull/%d/head", pr.Number)
	}
	if pr.HeadSHA != "" {
		out.localRefs = []string{pr.HeadSHA}
	}
	out.delivered = true
	return out, true, nil
}

// followedPR is the newest open pull request, or else the newest
// merged one.
func followedPR(prs []domain.PullRequest) (domain.PullRequest, bool) {
	var best domain.PullRequest
	for _, pr := range prs {
		if pr.Number == 0 || (pr.Closed && !pr.Merged) {
			continue
		}
		open, bestOpen := !pr.Merged, !best.Merged
		if best.Number == 0 || (open && !bestOpen) || (open == bestOpen && pr.Number > best.Number) {
			best = pr
		}
	}
	return best, best.Number != 0
}

// tip fetches the source and returns its commit. Without a connection, or after
// its branch was deleted, it is the last one this computer knows. tracking is
// the default branch of the source's repository, which this clone or a fork's
// origin can lag behind, or "" when this computer has none.
func (c *Copies) tip(ctx context.Context, project domain.ProjectRecord, id domain.SessionID, from source) (sha, tracking string, fetched, ok bool) {
	repo := project.Path
	// Each branch and pull request keeps its own ref: what was fetched of one
	// says nothing about another.
	name := "branch-" + shortHash(from.remoteRef)
	if pr := from.pull; pr != nil {
		name = "pull-" + shortHash(strings.ToLower(pr.Provider+"/"+pr.Host+"/"+pr.Repo)+" "+from.remoteRef)
	}
	target := c.ref(id, name)
	if _, err := git(ctx, repo, "check-ref-format", from.remoteRef); err != nil {
		return "", "", false, false
	}
	fetchCtx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	defer context.AfterFunc(c.stopping, cancel)()
	candidates := append([]string{target}, from.localRefs...)
	if remote, ok := remoteOf(ctx, repo, from.pull); ok {
		planned := from.defaultBranch
		if planned == "" && from.pull != nil {
			planned = from.pull.TargetBranch
		}
		branch := defaultBranchName(ctx, project, planned)
		head, track := "refs/heads/"+branch, "refs/remotes/"+remote+"/"+branch
		specs := []string{"+" + from.remoteRef + ":" + target}
		if _, err := git(ctx, repo, "check-ref-format", head); err == nil {
			specs = append(specs, "+"+head+":"+track)
		}
		fetched = download(fetchCtx, repo, remote, specs, from.remoteRef, head)
		if _, ok := commit(ctx, repo, track); ok {
			tracking = track
		}
	}
	// A pull request's observed head wins over what an earlier fetch kept only
	// when it is known to come after it, so a copy never goes back.
	if !fetched && from.pull != nil {
		for _, observed := range from.localRefs {
			if after, err := isAncestor(ctx, repo, target, observed); err == nil && after {
				candidates = append([]string{observed}, candidates...)
			}
		}
	}
	for _, ref := range candidates {
		if sha, ok := commit(ctx, repo, ref); ok {
			return sha, tracking, fetched, true
		}
	}
	return "", tracking, fetched, false
}

// download reads the source (specs[0]) and its default branch in one go. Only
// when the remote lacks one of them is the other asked for alone. It reports
// whether the source was read.
func download(ctx context.Context, repo, remote string, specs []string, sourceRef, head string) bool {
	fetch := func(specs ...string) error {
		args := append([]string{"fetch", "--no-tags", "--no-write-fetch-head", remote}, specs...)
		_, err := git(ctx, repo, args...)
		return err
	}
	err := fetch(specs...)
	if err == nil {
		return true
	}
	missing := func(ref string) bool { return strings.Contains(err.Error()+"\n", "remote ref "+ref+"\n") }
	switch {
	case len(specs) < 2:
	case missing(sourceRef):
		_ = fetch(specs[1])
	case missing(head):
		return fetch(specs[0]) == nil
	}
	return false
}

// remoteOf is where a source is fetched from. A branch comes from origin. A
// pull request comes only from the remote registered for its repository, which
// can be an upstream while origin is a fork: another repository's same number is
// other code, so without that remote nothing is fetched.
func remoteOf(ctx context.Context, repo string, pr *domain.PullRequest) (string, bool) {
	if pr == nil {
		return "origin", true
	}
	names, err := git(ctx, repo, "remote")
	if err != nil {
		return "", false
	}
	for _, name := range strings.Fields(names) {
		url, err := git(ctx, repo, "config", "--get", "remote."+name+".url")
		if err != nil {
			continue
		}
		if identity, err := domain.ParseRepositoryIdentity(url); err == nil && identity.Is(pr.Provider, pr.Host, pr.Repo) {
			return name, true
		}
	}
	return "", false
}

// isAncestor reports whether older is part of newer's history. An error means
// git could not say.
func isAncestor(ctx context.Context, repo, older, newer string) (bool, error) {
	_, err := git(ctx, repo, "merge-base", "--is-ancestor", older, newer)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}

// DefaultRef names the default branch a copy's changes are read against, or ""
// when the repository has none this computer knows.
func (c *Copies) DefaultRef(ctx context.Context, rec domain.SessionRecord) string {
	project, ok, err := c.store.GetProject(ctx, string(rec.ProjectID))
	if err != nil || !ok {
		return ""
	}
	base := c.ref(rec.ID, "base")
	if target, err := git(ctx, project.Path, "symbolic-ref", "--quiet", base); err == nil {
		if _, ok := commit(ctx, project.Path, target); ok {
			return target
		}
	}
	if _, ok := commit(ctx, project.Path, base); ok {
		return base
	}
	return defaultRef(ctx, project, "")
}

// defaultBranchName prefers planned, the branch a plan recorded, then the
// project's configured one, then the remote's.
func defaultBranchName(ctx context.Context, project domain.ProjectRecord, planned string) string {
	branch := planned
	if branch == "" {
		branch = project.Config.WorktreeBaseBranch()
	}
	if branch == "" {
		head, err := git(ctx, project.Path, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
		if err != nil {
			head = "main"
		}
		branch = head
	}
	return strings.TrimPrefix(branch, "origin/")
}

// defaultRef is the default branch as origin or this clone last had it.
func defaultRef(ctx context.Context, project domain.ProjectRecord, planned string) string {
	branch := defaultBranchName(ctx, project, planned)
	for _, ref := range []string{"refs/remotes/origin/" + branch, "refs/heads/" + branch} {
		if _, ok := commit(ctx, project.Path, ref); ok {
			return ref
		}
	}
	return ""
}

// aheadOfDefault reports whether sha holds something the default branch lacks.
func aheadOfDefault(ctx context.Context, project domain.ProjectRecord, tracking, planned, sha string) bool {
	base := tracking
	if base == "" {
		base = defaultRef(ctx, project, planned)
	}
	if base == "" {
		return false
	}
	// Content since the common base, not commits: an issue branch starts with
	// an empty one.
	_, err := git(ctx, project.Path, "diff", "--quiet", base+"..."+sha, "--")
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 1
}

// complete reports a checkout that may hold someone's work. Only the marker
// written before creating it, and dropped before anyone is shown it, proves it
// was cut short. A missing or unreadable ref proves nothing.
func (c *Copies) complete(ctx context.Context, rec domain.SessionRecord, path string) bool {
	_, creating := commit(ctx, path, c.ref(rec.ID, "creating"))
	return !creating
}

func (c *Copies) create(ctx context.Context, repo string, id domain.SessionID, path, sha string) error {
	// Only a folder known to be absent or half made is ever marked for redoing.
	switch _, err := os.Stat(path); {
	case err == nil:
		if err := c.removeCheckout(ctx, repo, path, true); err != nil {
			return err
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	// Marks the folder as ours to redo until the checkout is whole.
	creating := c.ref(id, "creating")
	if _, err := git(ctx, repo, "update-ref", creating, sha); err != nil {
		return err
	}
	// --force only re-registers a path whose folder went missing. Hooks are off
	// so that nothing is installed on its own.
	if _, err := git(ctx, repo, "-c", "core.hooksPath="+os.DevNull, "worktree", "add", "--force", "--detach", path, sha); err != nil {
		return err
	}
	if err := c.place(ctx, repo, id, sha); err != nil {
		return err
	}
	_, err := git(ctx, repo, "update-ref", "-d", creating)
	return err
}

// update moves a copy to sha. Whatever cannot be verified leaves it held.
func (c *Copies) update(ctx context.Context, repo string, id domain.SessionID, path, sha string, fetched bool) (changed, held bool, err error) {
	current, ok := commit(ctx, path, "HEAD")
	if !ok {
		return false, true, fmt.Errorf("read the checked out commit of %s", path)
	}
	head := c.ref(id, "head")
	placed, ok := commit(ctx, repo, head)
	if !ok {
		return false, true, nil
	}
	dirty, err := dirtyTree(ctx, path)
	if err != nil {
		return false, true, err
	}
	// Already there, also when a stop fell between the checkout and its ref.
	if current == sha {
		// A branch the person put there is theirs, not a move left unrecorded.
		if dirty || (placed != current && !detached(ctx, path)) {
			return false, true, nil
		}
		return false, false, c.place(ctx, repo, id, sha)
	}
	// A commit or checkout the person made there is theirs to keep, too.
	if dirty || placed != current {
		return false, true, nil
	}
	// Without an answer from origin the copy never goes back.
	if !fetched {
		older, err := isAncestor(ctx, repo, sha, current)
		if err != nil || older {
			return false, false, err
		}
	}
	if c.stopping.Err() != nil {
		return false, false, errStopped
	}
	next := c.ref(id, "next")
	if _, err := git(ctx, repo, "update-ref", next, sha); err != nil {
		return false, true, err
	}
	// Ignored files stay: a checkout that would write over one does not happen.
	if _, err := git(ctx, path, "-c", "core.hooksPath="+os.DevNull, "checkout", "--detach", "--no-overwrite-ignore", sha); err != nil {
		// A move git refused must not be recognized later as one that happened.
		if after, ok := commit(ctx, path, "HEAD"); ok && after == current {
			_, _ = git(ctx, repo, "update-ref", "-d", next)
		}
		return false, true, err
	}
	return true, false, c.place(ctx, repo, id, sha)
}

// settle deals with next, which names where a move was headed and is left when
// something stopped it. A clean copy never keeps it: sitting there on no branch,
// as a move leaves it, the copy is placed there; anywhere else the move did not
// happen. A changed copy keeps it, since the changes may be the move itself.
func (c *Copies) settle(ctx context.Context, repo string, id domain.SessionID, path string) error {
	next := c.ref(id, "next")
	meant, ok := commit(ctx, repo, next)
	if !ok {
		return nil
	}
	current, ok := commit(ctx, path, "HEAD")
	if !ok {
		return nil
	}
	if dirty, err := dirtyTree(ctx, path); err != nil || dirty {
		return err
	}
	if meant == current && detached(ctx, path) {
		return c.place(ctx, repo, id, current)
	}
	_, err := git(ctx, repo, "update-ref", "-d", next)
	return err
}

// detached reports a checkout that is on no branch.
func detached(ctx context.Context, path string) bool {
	name, err := git(ctx, path, "rev-parse", "--symbolic-full-name", "HEAD")
	return err == nil && name == "HEAD"
}

// place records the commit the checkout was put on, which ends a move to it.
func (c *Copies) place(ctx context.Context, repo string, id domain.SessionID, sha string) error {
	if _, err := git(ctx, repo, "update-ref", c.ref(id, "head"), sha); err != nil {
		return err
	}
	_, err := git(ctx, repo, "update-ref", "-d", c.ref(id, "next"))
	return err
}

// unsaved reports changes that only the checkout holds. What cannot be
// verified counts as unsaved, so it is only removed when the person confirms.
func (c *Copies) unsaved(ctx context.Context, repo string, id domain.SessionID, path string) (bool, error) {
	dirty, err := dirtyTree(ctx, path)
	if err != nil || dirty {
		return true, err
	}
	current, ok := commit(ctx, path, "HEAD")
	placed, placedOK := commit(ctx, repo, c.ref(id, "head"))
	if !ok || !placedOK {
		return true, nil
	}
	if current == placed {
		return false, nil
	}
	// Moved onto something a ref already holds, nothing is lost with the folder.
	refs, err := git(ctx, repo, "for-each-ref", "--contains", current, "--count=1", "--format=%(refname)")
	return err != nil || refs == "", err
}

// Unsaved reports whether removing the orchestrator's copy would lose changes.
func (c *Copies) Unsaved(ctx context.Context, rec domain.SessionRecord) (bool, error) {
	path, ok := c.path(rec)
	if !ok || !isDir(path) || !c.complete(ctx, rec, path) {
		return false, nil
	}
	project, ok, err := c.store.GetProject(ctx, string(rec.ProjectID))
	if err != nil || !ok {
		return true, errors.Join(err, errors.New("issue copy: its project cannot be read"))
	}
	if project.Kind.WithDefault() != domain.ProjectKindSingleRepo {
		return false, nil
	}
	unsaved, err := c.unsaved(ctx, project.Path, rec.ID, path)
	if err != nil {
		// Reported as unsaved, not as a failure, so the person can still confirm.
		c.log.Warn("issue copy: cannot be verified", "session", rec.ID, "error", err)
	}
	return unsaved, nil
}

// Remove deletes the orchestrator's copy, and nothing else. Without force a
// copy with unsaved changes stays and the error wraps ports.ErrWorkspaceDirty.
func (c *Copies) Remove(ctx context.Context, rec domain.SessionRecord, force bool) error {
	path, ok := c.path(rec)
	if !ok {
		return nil
	}
	e := c.entry(rec.ID)
	e.work.Lock()
	defer e.work.Unlock()
	project, ok, err := c.store.GetProject(ctx, string(rec.ProjectID))
	if err != nil {
		return err
	}
	// Only a single repository ever has a copy or its refs.
	if !ok || project.Kind.WithDefault() != domain.ProjectKindSingleRepo {
		return nil
	}
	if isDir(path) {
		if !force {
			unsaved, err := c.Unsaved(ctx, rec)
			if err != nil {
				return err
			}
			if unsaved {
				return fmt.Errorf("issue copy %s: %w", path, ports.ErrWorkspaceDirty)
			}
		}
		// A half created checkout holds nothing anyone wrote.
		if err := c.removeCheckout(ctx, project.Path, path, force || !c.complete(ctx, rec, path)); err != nil {
			return err
		}
	}
	// Leftover refs hold nothing of the person's, so failing to drop them, as when
	// the repository is gone, does not stop the deletion.
	refs, err := git(ctx, project.Path, "for-each-ref", "--format=%(refname)", c.ref(rec.ID, ""))
	for _, ref := range strings.Fields(refs) {
		if _, err = git(ctx, project.Path, "update-ref", "--no-deref", "-d", ref); err != nil {
			break
		}
	}
	if err != nil {
		c.log.Warn("issue copy: refs not removed", "session", rec.ID, "error", err)
	}
	return nil
}

// removeCheckout removes one of our checkouts. Without force git itself refuses
// a changed one; ignored files go with the folder either way.
func (c *Copies) removeCheckout(ctx context.Context, repo, path string, force bool) error {
	args := []string{"worktree", "remove", path}
	if force {
		args = []string{"worktree", "remove", "--force", path}
	}
	_, err := git(ctx, repo, args...)
	if err == nil {
		return nil
	}
	if !force {
		return err
	}
	// A folder git no longer registers is still ours to clear.
	return os.RemoveAll(path)
}

// path is where an orchestrator's copy lives. false for anything that does not
// get one.
func (c *Copies) path(rec domain.SessionRecord) (string, bool) {
	if rec.Kind != domain.KindOrchestrator {
		return "", false
	}
	for _, name := range []string{string(rec.ProjectID), string(rec.ID)} {
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\*?[`) {
			return "", false
		}
	}
	return filepath.Join(c.root, string(rec.ProjectID), string(rec.ID)), true
}

// ref names one of an orchestrator's private refs. Installations can share a
// clone and number their sessions alike, so each data dir has its own.
func (c *Copies) ref(id domain.SessionID, name string) string {
	return c.refs + string(id) + "/" + name
}

func shortHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:6])
}

func (c *Copies) entry(id domain.SessionID) *entry {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[id]
	if e == nil {
		e = &entry{}
		c.entries[id] = e
	}
	return e
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func dirtyTree(ctx context.Context, path string) (bool, error) {
	out, err := git(ctx, path, "status", "--porcelain", "--untracked-files=normal")
	return out != "", err
}

func commit(ctx context.Context, dir, ref string) (string, bool) {
	out, err := git(ctx, dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	return out, err == nil && out != ""
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := process.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	// Nobody is there to answer a prompt.
	cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	if args[0] == "fetch" {
		// A download is cut short on purpose: git gets to remove its lock files.
		process.TerminateTreeOnCancel(cmd, time.Second)
	} else {
		process.ConfigureTreeCancellation(cmd)
	}
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}
