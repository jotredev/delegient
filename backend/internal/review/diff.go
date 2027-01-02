package review

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	aoprocess "github.com/aoagents/agent-orchestrator/backend/internal/process"
)

// A reviewer cannot trust terminal output to show a whole diff: a user hook can
// rewrite `git diff` into a tool that shortens it. AO therefore writes each
// queued diff to a file beside the task, running git directly.

// diffEndMarker is the last line of a complete diff file.
const diffEndMarker = "# END OF DIFF"

const reviewDiffTimeout = 2 * time.Minute

// reviewDiff is one queued task's diff file, or why there is none.
type reviewDiff struct {
	RunID     string
	PRURL     string
	Head      string
	MergeBase string
	Path      string
	Lines     int
	// Omitted are changed files whose content is withheld: .env* files and the
	// other side of a rename from or to one.
	Omitted []string
	// Unreviewed are .env* files renamed to a normal name, as "old" -> "new".
	Unreviewed []string
	// Classified says the changed files were listed, so Omitted and Unreviewed
	// are known even when writing the file failed afterwards.
	Classified bool
	// Binary are changed files git shows no text for.
	Binary []string
	// Hidden are files with text that a .gitattributes keeps out of the diff,
	// on a Git that cannot ignore it (before 2.41).
	Hidden []string
	Err    string
}

// PullRequestLister reads the pull requests a worker session owns, for their
// base commits.
type PullRequestLister interface {
	ListPRsBySession(ctx context.Context, id domain.SessionID) ([]domain.PullRequest, error)
}

// WithPullRequests lets the launcher find each queued PR's base and write its
// diff. Without it every task states that the diff is missing.
func WithPullRequests(prs PullRequestLister) LauncherOption {
	return func(l *agentLauncher) { l.prs = prs }
}

// writeDiffs writes one diff file per queued task into dir. A failure never
// stops the review: it is recorded so the task can say so.
func (l *agentLauncher) writeDiffs(ctx context.Context, spec LaunchSpec, dir string) []reviewDiff {
	diffs := []reviewDiff{{RunID: spec.RunID, PRURL: spec.PRURL, Head: spec.TargetSHA}}
	if len(spec.ReviewQueue) > 1 {
		diffs = diffs[:0]
		for _, task := range spec.ReviewQueue {
			diffs = append(diffs, reviewDiff{RunID: task.RunID, PRURL: task.PRURL, Head: task.TargetSHA})
		}
	}
	since := map[string]string{}
	for _, task := range spec.ReviewQueue {
		since[task.RunID] = task.SinceSHA
	}
	var prs []domain.PullRequest
	listErr := errors.New("pull request details are not available")
	if l.prs != nil {
		prs, listErr = l.prs.ListPRsBySession(ctx, spec.WorkerID)
	}
	for i, task := range diffs {
		fail := func(reason string) {
			diffs[i].Err = reason
		}
		if task.RunID == "" || filepath.Base(task.RunID) != task.RunID {
			fail("the run id cannot name a file")
			continue
		}
		if listErr != nil {
			fail("could not read the pull request's base")
			continue
		}
		var bases []string
		for _, pr := range prs {
			if pr.URL != task.PRURL {
				continue
			}
			// The target branch covers a base commit that was never fetched.
			// Its merge base can only be older, so the diff only grows.
			if sha := strings.TrimSpace(pr.BaseSHA); sha != "" {
				bases = append(bases, sha)
			}
			if branch := strings.TrimSpace(pr.TargetBranch); branch != "" {
				bases = append(bases, "refs/remotes/origin/"+branch)
			}
			break
		}
		// A re-check diffs from the last reviewed commit, unless history was
		// rewritten under it: then the whole change is reviewed again.
		if sha := since[task.RunID]; sha != "" && isAncestor(ctx, spec.WorkspacePath, sha, task.Head) {
			bases = []string{sha}
		}
		diff := writeReviewDiff(ctx, spec.WorkspacePath, bases, task.Head, filepath.Join(dir, "diff-"+task.RunID+".patch"))
		diff.RunID, diff.PRURL = task.RunID, task.PRURL
		diffs[i] = diff
	}
	return diffs
}

func isAncestor(ctx context.Context, repo, ancestor, head string) bool {
	return diffGit{repo: repo}.run(ctx, io.Discard, "merge-base", "--is-ancestor", ancestor, head) == nil
}

// writeReviewDiff writes the diff from the merge base of the first resolvable
// base to head into path. On failure it leaves no file there.
func writeReviewDiff(ctx context.Context, repo string, bases []string, head, path string) reviewDiff {
	ctx, cancel := context.WithTimeout(ctx, reviewDiffTimeout)
	defer cancel()
	diff := reviewDiff{Head: head}
	// A file left by an earlier attempt must never pass for this one.
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		diff.Err = "could not remove an earlier diff file"
		return diff
	}
	if err := diff.write(ctx, repo, bases, path); err != nil {
		diff.Err, diff.Path, diff.Lines = err.Error(), "", 0
	}
	return diff
}

func (d *reviewDiff) write(ctx context.Context, repo string, bases []string, path string) error {
	if strings.TrimSpace(repo) == "" {
		return errors.New("the worker has no workspace")
	}
	git := diffGit{repo: repo}
	head, err := git.commit(ctx, d.Head)
	if err != nil {
		return errors.New("the queued commit is not in this repository")
	}
	base := ""
	for _, candidate := range bases {
		if base, err = git.commit(ctx, candidate); err == nil {
			break
		}
	}
	if base == "" {
		return errors.New("the base commit is not in this repository")
	}
	if d.MergeBase, err = git.line(ctx, "merge-base", base, head); err != nil {
		return errors.New("git found no merge base")
	}
	// Ignore the pull request's own .gitattributes: "-diff" would hide a change.
	emptyTree, err := git.line(ctx, "hash-object", "-t", "tree", "--stdin")
	if err != nil {
		return errors.New("git could not read the repository")
	}
	git.attrSource = emptyTree

	changes, err := git.changes(ctx, d.MergeBase, head)
	if err != nil {
		return errors.New("git could not list the changed files")
	}
	if len(changes) == 0 {
		return errors.New("the merge base and the queued commit do not differ")
	}
	plan := planDiff(changes)
	d.Omitted, d.Unreviewed, d.Classified = plan.omitted, plan.unreviewed, true
	binary, err := git.binary(ctx, d.MergeBase, head)
	if err != nil {
		return errors.New("git could not list the changed files")
	}
	d.Binary = slices.DeleteFunc(binary, func(name string) bool { return slices.Contains(plan.omitted, name) })
	if !git.honorsAttrSource(ctx) {
		d.Binary, d.Hidden = git.splitHidden(ctx, d.MergeBase, head, d.Binary)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".diff-*")
	if err != nil {
		return errors.New("could not create the diff file")
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name()) // a no-op once renamed
	}()
	out := &lineCounter{w: tmp}
	_, _ = fmt.Fprintf(out, "# Delegient review diff\n# pull request head: %s\n# merge base: %s\n", head, d.MergeBase)
	for _, name := range d.Omitted {
		_, _ = fmt.Fprintf(out, "# content withheld (.env*): %q\n", name)
	}
	for _, rename := range d.Unreviewed {
		_, _ = fmt.Fprintf(out, "# NOT REVIEWED (.env* file renamed to a normal name): %s\n", rename)
	}
	for _, name := range d.Hidden {
		_, _ = fmt.Fprintf(out, "# NOT REVIEWED (its .gitattributes hides it from this Git): %q\n", name)
	}
	for _, rename := range plan.intoEnv {
		_, _ = fmt.Fprintf(out, "# renamed to a .env* name: %s\n", rename)
	}
	for _, name := range d.Binary {
		_, _ = fmt.Fprintf(out, "# binary file, content not shown: %q\n", name)
	}
	for _, pathspec := range plan.pathspecs {
		args := append([]string{"diff-tree", "-r", "-p", "--no-commit-id", "--no-ext-diff", "--no-textconv", "--no-color",
			"--find-renames", "--src-prefix=a/", "--dst-prefix=b/", d.MergeBase, head}, pathspec...)
		if err := git.run(ctx, out, args...); err != nil {
			return errors.New("git diff failed")
		}
	}
	_, _ = fmt.Fprintln(out, diffEndMarker)
	if out.err != nil {
		return errors.New("could not write the diff file")
	}
	if err := tmp.Close(); err != nil {
		return errors.New("could not write the diff file")
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return errors.New("could not write the diff file")
	}
	d.Path, d.Lines = path, out.lines
	return nil
}

// diffGit runs git without a shell and without any program the repository
// configures.
type diffGit struct {
	repo       string
	attrSource string
}

func (g diffGit) run(ctx context.Context, stdout io.Writer, args ...string) error {
	full := append([]string{"-C", g.repo, "-c", "core.fsmonitor=false", "-c", "core.attributesFile=" + os.DevNull, "-c", "core.quotePath=true"}, args...)
	cmd := aoprocess.CommandContext(ctx, "git", full...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		// Any inherited GIT_ variable can change which repository is read or how
		// arguments are understood. Only the ones set below apply.
		return strings.HasPrefix(strings.ToUpper(kv), "GIT_")
	})
	// No lazy fetch and no transport at all: fetching a partial clone's missing
	// object would run the repository's configured programs.
	cmd.Env = append(cmd.Env, "GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=", "GIT_OPTIONAL_LOCKS=0")
	if g.attrSource != "" {
		cmd.Env = append(cmd.Env, "GIT_ATTR_SOURCE="+g.attrSource)
	}
	cmd.Stdout = stdout
	return cmd.Run()
}

// honorsAttrSource asks Git itself, not its version number: a Git that reads
// GIT_ATTR_SOURCE refuses one that names no tree, an older one ignores it.
func (g diffGit) honorsAttrSource(ctx context.Context) bool {
	probe := []string{"check-attr", "diff", "--", "probe"}
	if g.run(ctx, io.Discard, probe...) != nil {
		return false
	}
	g.attrSource = "delegient-no-such-tree"
	return g.run(ctx, io.Discard, probe...) != nil
}

// splitHidden tells apart, among the files Git showed no text for, those that
// are binary by content from those an attribute made so.
func (g diffGit) splitHidden(ctx context.Context, base, head string, names []string) (binary, hidden []string) {
	for _, name := range names {
		if g.hasNUL(ctx, base, name) || g.hasNUL(ctx, head, name) {
			binary = append(binary, name)
		} else {
			hidden = append(hidden, name)
		}
	}
	return binary, hidden
}

// hasNUL applies Git's own test for binary content: a NUL byte in the first
// 8000. A side the file does not exist on, or git could not read, has none.
func (g diffGit) hasNUL(ctx context.Context, rev, name string) bool {
	start := &prefixWriter{max: 8000}
	err := g.run(ctx, start, "cat-file", "blob", rev+":"+name)
	// Cutting git off once the writer is full makes it fail; that is expected.
	if err != nil && len(start.data) < start.max {
		return false
	}
	return bytes.IndexByte(start.data, 0) >= 0
}

// errPrefixFull ends the copy of git's output, which closes the pipe.
var errPrefixFull = errors.New("read enough")

// prefixWriter keeps the first max bytes written to it, then refuses more.
type prefixWriter struct {
	data []byte
	max  int
}

func (w *prefixWriter) Write(p []byte) (int, error) {
	n := min(len(p), w.max-len(w.data))
	w.data = append(w.data, p[:n]...)
	if len(w.data) == w.max {
		return n, errPrefixFull
	}
	return n, nil
}

func (g diffGit) line(ctx context.Context, args ...string) (string, error) {
	var out bytes.Buffer
	err := g.run(ctx, &out, args...)
	return strings.TrimSpace(out.String()), err
}

func (g diffGit) commit(ctx context.Context, rev string) (string, error) {
	return g.line(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}")
}

// isEnvFile reports whether a repository path names a .env* file. Only the
// file's own name counts, not its folders. See .agents/rules/no-env-values.md.
func isEnvFile(path string) bool {
	return strings.HasPrefix(strings.ToLower(path[strings.LastIndexByte(path, '/')+1:]), ".env")
}

// rawChange is one changed file.
type rawChange struct {
	status       byte
	source, dest string
}

// changes lists what differs between two trees. A low similarity bar and no
// limit, so an edited rename of a .env* file is still paired.
func (g diffGit) changes(ctx context.Context, base, head string) ([]rawChange, error) {
	var out bytes.Buffer
	if err := g.run(ctx, &out, "diff-tree", "-r", "-z", "--name-status", "--no-commit-id", "-M20%", "-l0", base, head); err != nil {
		return nil, err
	}
	tokens := strings.Split(strings.TrimSuffix(out.String(), "\x00"), "\x00")
	var changes []rawChange
	for i := 0; i < len(tokens) && tokens[i] != ""; {
		// A status, then one path, or two for a rename.
		if i+1 >= len(tokens) {
			return nil, errors.New("unexpected git output")
		}
		change := rawChange{status: tokens[i][0], source: tokens[i+1], dest: tokens[i+1]}
		i += 2
		if change.status == 'R' {
			if i >= len(tokens) {
				return nil, errors.New("unexpected git output")
			}
			change.dest = tokens[i]
			i++
		}
		changes = append(changes, change)
	}
	return changes, nil
}

// diffPlan says what the diff file shows and what it only names.
type diffPlan struct {
	omitted, unreviewed, intoEnv []string
	// pathspecs holds one git pathspec per diff-tree run.
	pathspecs [][]string
}

// planDiff withholds by name alone. Content shared with a .env* file never
// hides another file, or a pull request could use it to hide code.
func planDiff(changes []rawChange) diffPlan {
	var plan diffPlan
	withheld := map[string]bool{}
	for _, c := range changes {
		fromEnv, toEnv := isEnvFile(c.source), isEnvFile(c.dest)
		if !fromEnv && !toEnv {
			continue
		}
		// Both sides of a rename: excluding one would print the other in full.
		withheld[c.source], withheld[c.dest] = true, true
		rename := fmt.Sprintf("%q -> %q", c.source, c.dest)
		switch {
		case c.status == 'R' && !toEnv:
			plan.unreviewed = append(plan.unreviewed, rename)
		case c.status == 'R' && !fromEnv:
			plan.intoEnv = append(plan.intoEnv, rename)
		}
	}
	plan.omitted = slices.Sorted(maps.Keys(withheld))
	if len(plan.omitted) == 0 {
		plan.pathspecs = [][]string{nil}
		return plan
	}
	// A literal pathspec also matches everything under its path, so excluding a
	// file that became a folder would drop the folder's files. Those are shown
	// by a second run that names them.
	under := map[string]bool{}
	for _, c := range changes {
		for _, path := range []string{c.source, c.dest} {
			if !withheld[path] && slices.ContainsFunc(plan.omitted, func(name string) bool { return strings.HasPrefix(path, name+"/") }) {
				under[path] = true
			}
		}
	}
	first := []string{"--"}
	for _, name := range plan.omitted {
		first = append(first, ":(top,exclude,literal)"+name)
	}
	plan.pathspecs = [][]string{first}
	if len(under) > 0 {
		second := []string{"--"}
		for _, path := range slices.Sorted(maps.Keys(under)) {
			second = append(second, ":(top,literal)"+path)
			for _, name := range plan.omitted {
				if strings.HasPrefix(name, path+"/") {
					second = append(second, ":(top,exclude,literal)"+name)
				}
			}
		}
		plan.pathspecs = append(plan.pathspecs, second)
	}
	return plan
}

func (g diffGit) binary(ctx context.Context, base, head string) ([]string, error) {
	var out bytes.Buffer
	if err := g.run(ctx, &out, "diff-tree", "-r", "-z", "--numstat", "--no-renames", "--no-commit-id", "--no-textconv", base, head); err != nil {
		return nil, err
	}
	var binary []string
	for _, entry := range strings.Split(out.String(), "\x00") {
		if path, ok := strings.CutPrefix(entry, "-\t-\t"); ok {
			binary = append(binary, path)
		}
	}
	return binary, nil
}

// lineCounter counts what passes through, keeping the first write error.
type lineCounter struct {
	w     io.Writer
	lines int
	err   error
}

func (c *lineCounter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.lines += bytes.Count(p[:n], []byte{'\n'})
	if c.err == nil {
		c.err = err
	}
	return n, err
}

// diffFiles returns the diff files that were written.
func diffFiles(diffs []reviewDiff) []string {
	var files []string
	for _, d := range diffs {
		if d.Path != "" {
			files = append(files, d.Path)
		}
	}
	return files
}

// reviewDiffText lists each queued task's diff file for the task prompt, with
// the instructions that apply to what was actually written.
func reviewDiffText(diffs []reviewDiff) string {
	if len(diffs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nDiffs, one per review task:\n")
	written, unreviewed := false, false
	for _, d := range diffs {
		if d.Err != "" {
			list, unknown := "git diff --name-status", ""
			if !d.Classified {
				// Git's own rename detection is stricter than Delegient's, so it
				// cannot be trusted to show where a .env* file went.
				list = "git diff --name-status --no-renames"
				unknown = " If the list shows any file whose name starts with .env as deleted, any added file may be its rename: do not read any added file, and do not approve."
			}
			// Each side is read as one exact blob. A path given to git diff also
			// selects everything under it, which can be a .env* file.
			base, find := d.MergeBase, ""
			if base == "" {
				base = "<merge-base>"
				find = " <merge-base> is the common ancestor of the pull request's base and the queued commit, not the tip of the base; if you cannot determine it, do not read the old side and do not approve."
			}
			withheld := ""
			if len(d.Omitted) > 0 {
				names := make([]string, len(d.Omitted))
				for i, name := range d.Omitted {
					names[i] = fmt.Sprintf("%q", name)
				}
				withheld = " Withheld paths, never read either side of them: " + strings.Join(names, ", ") + "."
			}
			fmt.Fprintf(&b, "- run %[1]s (%[2]s): Delegient could NOT generate the diff (%[3]s). There is no diff file. Never request the diff of the whole range, because it would print .env* values. Read the base commit from the PR metadata and list the changed files with `%[5]s <base-sha>...%[4]s`. Then read one file at a time, only as an exact blob, with the revision and path in single quotes and `--` at the end: `git show '%[4]s:<path>' --` for an added or modified file, `git show '%[8]s:<path>' --` for a deleted file and to compare the old side.%[9]s Never use `git diff` with a path: it also selects everything under that path. Never read a file whose name starts with .env, and a file renamed from such a name is NOT REVIEWED: do not read it.%[7]s%[6]s A folder listing or a failed read does not verify a file. If you cannot verify every other changed file, do not approve. Say in your summary that the complete diff could not be verified.\n", d.RunID, d.PRURL, d.Err, d.Head, list, unknown, withheld, base, find)
		} else {
			written = true
			fmt.Fprintf(&b, "- run %s (%s): `%s` (%d lines, %s...%s)\n", d.RunID, d.PRURL, filepath.ToSlash(d.Path), d.Lines, d.MergeBase, d.Head)
		}
		for _, rename := range d.Unreviewed {
			unreviewed = true
			fmt.Fprintf(&b, "  - NOT REVIEWED: %s\n", rename)
		}
		for _, name := range d.Hidden {
			unreviewed = true
			fmt.Fprintf(&b, "  - NOT REVIEWED: %q (its text is not in the diff: this Git cannot ignore the .gitattributes that hides it)\n", name)
		}
	}
	if written {
		b.WriteString("\nA diff file is the complete and authoritative source of its task's change. Read it with your file reading tool, or use the copy already loaded in your context, in parts with offset and limit when it is large (use a smaller limit if a part is cut off), until the line `" + diffEndMarker + "`, and do not judge a change you have not read. Git and gh terminal output can arrive truncated, because a command hook may shorten it, so never use it to decide what changed in a task that has a diff file. The file names, without their content, files whose name starts with .env and files renamed from or to one; do not try to read their values.\n")
	}
	if unreviewed {
		b.WriteString("\nYou cannot approve a task with a NOT REVIEWED file: nobody has seen what it holds now. Use verdict changes_requested, name the file in your summary, and ask for a person to check it.\n")
	}
	return b.String()
}
