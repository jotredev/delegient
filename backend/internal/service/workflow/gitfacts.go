package workflow

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/process"
)

// IssueSync is how the issue branch stands against the default branch.
type IssueSync struct {
	// BehindDefault is how many commits the default branch has that the issue
	// branch does not.
	BehindDefault int
	// LastSyncedAt is when the default branch was last merged into the issue
	// branch; nil when it never was.
	LastSyncedAt *time.Time
}

// GitReader reads git facts the plan view needs. Both reads report ok=false
// when git cannot answer (no repository, unknown branch): the field is then
// left out, never filled with zeros.
type GitReader interface {
	// LastPush is when origin/<branch> was last updated by a push from this
	// repository. remoteHead identifies the tip the answer is valid for, so a
	// reader may cache by it.
	LastPush(ctx context.Context, dir, branch, remoteHead string) (time.Time, bool)
	// IssueSync reports the issue branch against the default branch.
	IssueSync(ctx context.Context, dir, issueBranch, defaultBranch string) (IssueSync, bool)
}

// ExecGit is the GitReader that shells out to git. Read-only commands only.
type ExecGit struct {
	// Run executes git in dir and returns stdout. Nil uses the git binary.
	Run func(ctx context.Context, dir string, args ...string) (string, error)

	mu   sync.Mutex
	push map[string]time.Time
}

var _ GitReader = (*ExecGit)(nil)

const gitCommandTimeout = 10 * time.Second

func (g *ExecGit) run(ctx context.Context, dir string, args ...string) (string, error) {
	if g.Run != nil {
		return g.Run(ctx, dir, args...)
	}
	ctx, cancel := context.WithTimeout(ctx, gitCommandTimeout)
	defer cancel()
	cmd := process.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(cmd.Environ(), "GIT_OPTIONAL_LOCKS=0")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return out.String(), nil
}

// LastPush implements GitReader from the reflog of the remote-tracking ref: git
// writes "update by push" there when a push moves it, and "fetch ..." when a
// fetch does, so only the former counts.
func (g *ExecGit) LastPush(ctx context.Context, dir, branch, remoteHead string) (time.Time, bool) {
	if dir == "" || branch == "" {
		return time.Time{}, false
	}
	key := dir + "\x00" + branch + "\x00" + remoteHead
	if remoteHead != "" {
		g.mu.Lock()
		at, ok := g.push[key]
		g.mu.Unlock()
		if ok {
			return at, !at.IsZero()
		}
	}
	out, err := g.run(ctx, dir, "reflog", "show", "--date=iso-strict", "--format=%gd%x09%gs", "-n", "50", "refs/remotes/origin/"+branch)
	if err != nil {
		return time.Time{}, false
	}
	var at time.Time
	for _, line := range strings.Split(out, "\n") {
		sel, subject, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok || !strings.HasPrefix(subject, "update by push") {
			continue
		}
		start, end := strings.Index(sel, "@{"), strings.LastIndex(sel, "}")
		if start < 0 || end <= start {
			continue
		}
		t, err := time.Parse(time.RFC3339, sel[start+2:end])
		if err != nil {
			continue
		}
		at = t.UTC()
		break
	}
	if remoteHead != "" {
		g.mu.Lock()
		if g.push == nil || len(g.push) > 512 {
			g.push = map[string]time.Time{}
		}
		g.push[key] = at
		g.mu.Unlock()
	}
	return at, !at.IsZero()
}

// IssueSync implements GitReader. It compares the first readable ref of each
// branch (remote-tracking first, then local) so a fresh fetch or a local branch
// both answer.
func (g *ExecGit) IssueSync(ctx context.Context, dir, issueBranch, defaultBranch string) (IssueSync, bool) {
	if dir == "" || issueBranch == "" || defaultBranch == "" {
		return IssueSync{}, false
	}
	issue, ok := g.firstRef(ctx, dir, issueBranch)
	if !ok {
		return IssueSync{}, false
	}
	def, ok := g.firstRef(ctx, dir, defaultBranch)
	if !ok {
		return IssueSync{}, false
	}
	out, err := g.run(ctx, dir, "rev-list", "--count", issue+".."+def)
	if err != nil {
		return IssueSync{}, false
	}
	behind, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return IssueSync{}, false
	}
	res := IssueSync{BehindDefault: behind}
	// Newest merge commits on the issue branch first. One counts as a sync when
	// a parent other than the first is already part of the default branch.
	merges, err := g.run(ctx, dir, "rev-list", "--merges", "--parents", "--format=%cI", "-n", "50", issue)
	if err == nil {
		res.LastSyncedAt = g.lastSync(ctx, dir, merges, def)
	}
	return res, true
}

func (g *ExecGit) lastSync(ctx context.Context, dir, merges, def string) *time.Time {
	lines := strings.Split(merges, "\n")
	for i := 0; i+1 < len(lines); i++ {
		fields := strings.Fields(lines[i])
		if len(fields) < 3 || fields[0] != "commit" {
			continue
		}
		when, err := time.Parse(time.RFC3339, strings.TrimSpace(lines[i+1]))
		if err != nil {
			continue
		}
		// fields: "commit", sha, parent1, parent2...
		for _, parent := range fields[3:] {
			if _, err := g.run(ctx, dir, "merge-base", "--is-ancestor", parent, def); err == nil {
				t := when.UTC()
				return &t
			}
		}
	}
	return nil
}

func (g *ExecGit) firstRef(ctx context.Context, dir, branch string) (string, bool) {
	for _, ref := range []string{"refs/remotes/origin/" + branch, "refs/heads/" + branch} {
		if _, err := g.run(ctx, dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err == nil {
			return ref, true
		}
	}
	return "", false
}
