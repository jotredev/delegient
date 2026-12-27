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
	// Omitted are changed files whose content is withheld (.env* values).
	Omitted []string
	// Binary are changed files git shows no text for.
	Binary []string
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
		diff := writeReviewDiff(ctx, spec.WorkspacePath, bases, task.Head, filepath.Join(dir, "diff-"+task.RunID+".patch"))
		diff.RunID, diff.PRURL = task.RunID, task.PRURL
		diffs[i] = diff
	}
	return diffs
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

	changed, omitted, err := git.changes(ctx, d.MergeBase, head)
	if err != nil {
		return errors.New("git could not list the changed files")
	}
	if !changed {
		return errors.New("the merge base and the queued commit do not differ")
	}
	d.Omitted = omitted
	var pathspec []string
	if len(omitted) > 0 {
		pathspec = append(pathspec, "--")
		for _, name := range omitted {
			pathspec = append(pathspec, ":(top,exclude,literal)"+name)
		}
	}
	if d.Binary, err = git.binary(ctx, d.MergeBase, head, pathspec); err != nil {
		return errors.New("git could not list the changed files")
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
		_, _ = fmt.Fprintf(out, "# content withheld (.env* values): %q\n", name)
	}
	for _, name := range d.Binary {
		_, _ = fmt.Fprintf(out, "# binary file, content not shown: %q\n", name)
	}
	args := append([]string{"diff-tree", "-r", "-p", "--no-commit-id", "--no-ext-diff", "--no-textconv", "--no-color",
		"--find-renames", "--src-prefix=a/", "--dst-prefix=b/", d.MergeBase, head}, pathspec...)
	if err := git.run(ctx, out, args...); err != nil {
		return errors.New("git diff failed")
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
		name, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(name) {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_EXTERNAL_DIFF", "GIT_DIFF_OPTS", "GIT_ATTR_SOURCE":
			return true
		}
		return false
	})
	// No lazy fetch: it would run the repository's configured transport.
	cmd.Env = append(cmd.Env, "GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1", "GIT_OPTIONAL_LOCKS=0")
	if g.attrSource != "" {
		cmd.Env = append(cmd.Env, "GIT_ATTR_SOURCE="+g.attrSource)
	}
	cmd.Stdout = stdout
	return cmd.Run()
}

func (g diffGit) line(ctx context.Context, args ...string) (string, error) {
	var out bytes.Buffer
	err := g.run(ctx, &out, args...)
	return strings.TrimSpace(out.String()), err
}

func (g diffGit) commit(ctx context.Context, rev string) (string, error) {
	return g.line(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}")
}

// isEnvFile reports whether any part of a repository path is a .env* name.
func isEnvFile(path string) bool {
	return slices.ContainsFunc(strings.Split(path, "/"), func(part string) bool {
		return strings.HasPrefix(strings.ToLower(part), ".env")
	})
}

// changes reports whether anything changed and which changed paths must be
// withheld: .env* files, what was renamed or copied from or into one, and any
// file with the same content or a same assignment line as one. Both sides of a
// rename are withheld, since excluding only one would print the other in full.
func (g diffGit) changes(ctx context.Context, base, head string) (changed bool, omitted []string, err error) {
	envBlobs, envPaths := map[string]bool{}, map[string]bool{}
	for _, tree := range []string{base, head} {
		var out bytes.Buffer
		if err := g.run(ctx, &out, "ls-tree", "-r", "-z", "--full-tree", tree); err != nil {
			return false, nil, err
		}
		for _, entry := range strings.Split(out.String(), "\x00") {
			meta, path, ok := strings.Cut(entry, "\t")
			if fields := strings.Fields(meta); ok && len(fields) == 3 && fields[1] == "blob" && isEnvFile(path) {
				envBlobs[fields[2]], envPaths[path] = true, true
			}
		}
	}
	records, err := g.raw(ctx, base, head)
	if err != nil {
		return false, nil, err
	}
	withheld := map[string]bool{}
	var added []string
	for _, r := range records {
		if r.status != 'M' && r.status != 'D' && r.status != 'T' {
			added = append(added, r.dest)
		}
		fromEnv := isEnvFile(r.source) || envBlobs[r.oldBlob]
		toEnv := isEnvFile(r.dest) || envBlobs[r.newBlob]
		switch {
		case fromEnv || (toEnv && r.status == 'R'):
			withheld[r.source], withheld[r.dest] = true, true
		case toEnv:
			withheld[r.dest] = true
		}
	}
	copies, err := g.envCopies(ctx, base, head, slices.Sorted(maps.Keys(envPaths)), added)
	if err != nil {
		return false, nil, err
	}
	for _, path := range copies {
		withheld[path] = true
	}
	lines, err := g.envLines(ctx, envBlobs)
	if err != nil {
		return false, nil, err
	}
	for _, r := range records {
		if len(lines) == 0 || (withheld[r.source] && withheld[r.dest]) {
			continue
		}
		repeats, err := g.repeats(ctx, lines, r)
		if err != nil {
			return false, nil, err
		}
		if repeats {
			withheld[r.source], withheld[r.dest] = true, true
		}
	}
	return len(records) > 0, slices.Sorted(maps.Keys(withheld)), nil
}

// rawChange is one entry of git's raw diff.
type rawChange struct {
	oldMode, newMode string
	oldBlob, newBlob string
	status           byte
	source, dest     string
}

// raw lists the changes between two trees. A low similarity bar and no limit,
// so an edited rename or copy is still paired.
func (g diffGit) raw(ctx context.Context, base, head string, extra ...string) ([]rawChange, error) {
	var out bytes.Buffer
	args := append([]string{"diff-tree", "-r", "-z", "--raw", "--no-abbrev", "--no-commit-id", "-M20%", "-C20%", "-l0", base, head}, extra...)
	if err := g.run(ctx, &out, args...); err != nil {
		return nil, err
	}
	tokens := strings.Split(strings.TrimSuffix(out.String(), "\x00"), "\x00")
	var changes []rawChange
	for i := 0; i < len(tokens) && tokens[i] != ""; {
		// ":oldmode newmode oldblob newblob status", then one or two paths.
		fields := strings.Fields(tokens[i])
		if len(fields) != 5 || i+1 >= len(tokens) {
			return nil, errors.New("unexpected git output")
		}
		r := rawChange{oldMode: strings.TrimPrefix(fields[0], ":"), newMode: fields[1], oldBlob: fields[2], newBlob: fields[3],
			status: fields[4][0], source: tokens[i+1], dest: tokens[i+1]}
		i += 2
		if r.status == 'R' || r.status == 'C' {
			if i >= len(tokens) {
				return nil, errors.New("unexpected git output")
			}
			r.dest = tokens[i]
			i++
		}
		changes = append(changes, r)
	}
	return changes, nil
}

// envCopies returns the new files that are copies of a .env* file, changed or
// not. Only new files and .env* files are compared, so no other source can win
// the pairing and unchanged .env* files are cheap to include.
func (g diffGit) envCopies(ctx context.Context, base, head string, envPaths, added []string) ([]string, error) {
	if len(envPaths) == 0 {
		return nil, nil
	}
	var copies []string
	// In batches, to stay under the command line limit.
	for batch := range slices.Chunk(added, 200) {
		extra := []string{"--find-copies-harder", "--"}
		for _, path := range slices.Concat(envPaths, batch) {
			extra = append(extra, ":(top,literal)"+path)
		}
		records, err := g.raw(ctx, base, head, extra...)
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			if (r.status == 'C' || r.status == 'R') && isEnvFile(r.source) {
				copies = append(copies, r.dest)
			}
		}
	}
	return copies, nil
}

// minSecretLength keeps short settings such as PORT=3000 from withholding code.
const minSecretLength = 8

// assignment is a line as compared between .env* files and other files.
func assignment(line string) string {
	return strings.TrimPrefix(strings.TrimSpace(line), "export ")
}

// envLines collects the assignment lines of every .env* file.
func (g diffGit) envLines(ctx context.Context, blobs map[string]bool) (map[string]bool, error) {
	lines := map[string]bool{}
	for blob := range blobs {
		var out bytes.Buffer
		if err := g.run(ctx, &out, "cat-file", "blob", blob); err != nil {
			return nil, err
		}
		for _, line := range strings.Split(out.String(), "\n") {
			line = assignment(line)
			_, value, ok := strings.Cut(line, "=")
			if ok && !strings.HasPrefix(line, "#") && len(strings.Trim(value, ` "'`)) >= minSecretLength {
				lines[line] = true
			}
		}
	}
	return lines, nil
}

// repeats reports whether either side of a change holds one of lines, which
// catches what similarity cannot pair: values pasted into an existing file, or
// copied from a .env* file that is itself new.
func (g diffGit) repeats(ctx context.Context, lines map[string]bool, r rawChange) (bool, error) {
	for _, side := range [][2]string{{r.oldMode, r.oldBlob}, {r.newMode, r.newBlob}} {
		// Only files: a missing side has mode 000000, a submodule 160000.
		if !strings.HasPrefix(side[0], "10") && !strings.HasPrefix(side[0], "12") {
			continue
		}
		matcher := &lineMatcher{lines: lines}
		if err := g.run(ctx, matcher, "cat-file", "blob", side[1]); err != nil {
			return false, err
		}
		matcher.match()
		if matcher.found {
			return true, nil
		}
	}
	return false, nil
}

// lineMatcher looks for known lines in a stream, without holding the stream.
type lineMatcher struct {
	lines map[string]bool
	line  []byte
	found bool
}

// maxMatchedLine bounds the buffer; the rest of a longer line is ignored.
const maxMatchedLine = 64 << 10

func (m *lineMatcher) Write(p []byte) (int, error) {
	for rest := p; len(rest) > 0; {
		part, after, newline := bytes.Cut(rest, []byte{'\n'})
		m.line = append(m.line, part[:min(len(part), maxMatchedLine-len(m.line))]...)
		if newline {
			m.match()
		}
		rest = after
	}
	return len(p), nil
}

func (m *lineMatcher) match() {
	m.found = m.found || m.lines[assignment(string(m.line))]
	m.line = m.line[:0]
}

func (g diffGit) binary(ctx context.Context, base, head string, pathspec []string) ([]string, error) {
	var out bytes.Buffer
	args := append([]string{"diff-tree", "-r", "-z", "--numstat", "--no-renames", "--no-commit-id", "--no-textconv", base, head}, pathspec...)
	if err := g.run(ctx, &out, args...); err != nil {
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

// reviewDiffText lists each queued task's diff file for the task prompt.
func reviewDiffText(diffs []reviewDiff) string {
	if len(diffs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nDiff files, one per review task:\n")
	for _, d := range diffs {
		if d.Err != "" {
			fmt.Fprintf(&b, "- run %s (%s): Delegient could NOT generate the diff (%s). There is no diff file. Read the base commit from the PR metadata and use `git diff <base-sha>...%s`. Do not treat any terminal output as the complete diff, and say in your summary that the full diff could not be verified.\n", d.RunID, d.PRURL, d.Err, d.Head)
			continue
		}
		fmt.Fprintf(&b, "- run %s (%s): `%s` (%d lines, %s...%s)\n", d.RunID, d.PRURL, filepath.ToSlash(d.Path), d.Lines, d.MergeBase, d.Head)
	}
	return b.String()
}
