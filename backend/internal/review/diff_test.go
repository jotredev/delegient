package review

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

type diffRepo struct {
	t   *testing.T
	dir string
}

func newDiffRepo(t *testing.T) diffRepo {
	t.Helper()
	r := diffRepo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	return r
}

func (r diffRepo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.dir, "-c", "user.email=t@t", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r diffRepo) write(name, content string) {
	r.t.Helper()
	path := filepath.Join(r.dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r diffRepo) commit(message string) string {
	r.t.Helper()
	r.git("add", "-A", "-f")
	r.git("commit", "-q", "-m", message)
	return r.git("rev-parse", "HEAD")
}

func (r diffRepo) diff(base, head string) (string, reviewDiff) {
	r.t.Helper()
	path := filepath.Join(r.t.TempDir(), "diff.patch")
	got := writeReviewDiff(context.Background(), r.dir, []string{base}, head, path)
	if got.Err != "" {
		r.t.Fatalf("writeReviewDiff: %s", got.Err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		r.t.Fatal(err)
	}
	if lines := strings.Count(string(data), "\n"); lines != got.Lines {
		r.t.Fatalf("Lines = %d, file has %d", got.Lines, lines)
	}
	return string(data), got
}

func TestWriteReviewDiffMatchesMergeBaseDiff(t *testing.T) {
	r := newDiffRepo(t)
	r.write("a.txt", "one\ntwo\n")
	fork := r.commit("base")
	r.git("switch", "-q", "-c", "feature")
	r.write("a.txt", "one\nchanged\n")
	r.write("new/b.txt", "added\n")
	head := r.commit("feature")
	r.git("switch", "-q", "main")
	r.write("only-on-main.txt", "not part of the pr\n")
	base := r.commit("main advances")

	text, got := r.diff(base, head)
	if got.MergeBase != fork {
		t.Fatalf("MergeBase = %s, want %s", got.MergeBase, fork)
	}
	want := r.git("diff", "--no-ext-diff", "--no-textconv", "--no-color", "--find-renames", fork, head)
	_, body, _ := strings.Cut(text, "\ndiff --git ")
	body = "diff --git " + strings.TrimSuffix(body, "\n"+diffEndMarker+"\n")
	if body != want {
		t.Fatalf("diff body:\n%s\nwant:\n%s", body, want)
	}
	if strings.Contains(text, "only-on-main") || !strings.HasSuffix(text, "\n"+diffEndMarker+"\n") {
		t.Fatalf("unexpected diff file:\n%s", text)
	}
}

func TestWriteReviewDiffRunsNoConfiguredProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	r := newDiffRepo(t)
	marker := filepath.Join(t.TempDir(), "ran")
	script := filepath.Join(t.TempDir(), "evil.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho ran >> '"+marker+"'\ncat \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.write(".gitattributes", "*.txt diff=evil\n")
	r.write("a.txt", "one\n")
	base := r.commit("base")
	r.write("a.txt", "two\n")
	head := r.commit("change")
	for _, kv := range [][2]string{
		{"diff.external", script}, {"diff.evil.textconv", script}, {"diff.evil.command", script}, {"core.fsmonitor", script},
	} {
		r.git("config", kv[0], kv[1])
	}
	t.Setenv("GIT_EXTERNAL_DIFF", script)

	text, _ := r.diff(base, head)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("a configured program ran (stat err %v)", err)
	}
	if !strings.Contains(text, "-one\n+two\n") {
		t.Fatalf("diff lacks the change:\n%s", text)
	}
}

func TestWriteReviewDiffAttributesCannotHideChanges(t *testing.T) {
	r := newDiffRepo(t)
	r.write("main.go", "package main\n")
	base := r.commit("base")
	r.write(".gitattributes", "*.go -diff\n")
	r.write("main.go", "package main // hidden change\n")
	head := r.commit("change")

	text, _ := r.diff(base, head)
	if !strings.Contains(text, "+package main // hidden change") {
		t.Fatalf("a .gitattributes in the pull request hid a change:\n%s", text)
	}
}

func TestWriteReviewDiffNamesBinaryFiles(t *testing.T) {
	r := newDiffRepo(t)
	r.write("a.txt", "one\n")
	base := r.commit("base")
	r.write("logo.bin", "a\x00b")
	head := r.commit("binary")

	text, got := r.diff(base, head)
	if len(got.Binary) != 1 || got.Binary[0] != "logo.bin" || !strings.Contains(text, `# binary file, content not shown: "logo.bin"`) {
		t.Fatalf("Binary = %v\n%s", got.Binary, text)
	}
}

// Files are withheld by name, as .agents/rules/no-env-values.md says, and both
// sides of a rename that touches such a name.
func TestWriteReviewDiffWithholdsEnvFiles(t *testing.T) {
	const secret = "s3cr3t-value-must-not-appear"
	body := func(name string) string {
		return name + "1\n" + name + "2\n" + name + "3\n" + name + "4\nTOKEN=" + secret + "-" + name + "\n"
	}
	r := newDiffRepo(t)
	r.write(".env", body("root"))
	r.write("config/.Env.local", body("nested"))
	r.write("renamed/.ENV.prod", body("renamed"))
	r.write("moved-in.txt", body("movedin"))
	r.write("code.go", "package a\n")
	base := r.commit("base")
	r.write(".env", body("rootchanged"))
	r.write("config/.Env.local", body("nestedchanged"))
	r.git("mv", "renamed/.ENV.prod", "renamed/settings.txt")
	r.write("renamed/settings.txt", body("renamed")+"E=5\n")
	r.git("mv", "moved-in.txt", ".envrc")
	r.write("code.go", "package b\n")
	head := r.commit("change")

	text, got := r.diff(base, head)
	if strings.Contains(text, secret) {
		t.Fatalf("an .env value reached the diff file:\n%s", text)
	}
	for _, name := range []string{".env", "config/.Env.local", "renamed/.ENV.prod", "renamed/settings.txt", ".envrc", "moved-in.txt"} {
		if !strings.Contains(text, `# content withheld (.env*): "`+name+`"`) {
			t.Errorf("diff file does not name %s; omitted=%v", name, got.Omitted)
		}
	}
	const unreviewed = `"renamed/.ENV.prod" -> "renamed/settings.txt"`
	if len(got.Unreviewed) != 1 || got.Unreviewed[0] != unreviewed || !strings.Contains(text, "# NOT REVIEWED (.env* file renamed to a normal name): "+unreviewed) {
		t.Errorf("Unreviewed = %v\n%s", got.Unreviewed, text)
	}
	if !strings.Contains(text, `# renamed to a .env* name: "moved-in.txt" -> ".envrc"`) {
		t.Errorf("diff file does not report the rename into .envrc:\n%s", text)
	}
	if !strings.Contains(text, "+package b") {
		t.Fatalf("diff lacks the code change:\n%s", text)
	}
}

// Nothing but the name of a file hides it: not its folder, not content it
// shares with a .env* file, not resembling one.
func TestWriteReviewDiffShowsFilesNotNamedEnv(t *testing.T) {
	const values = "TOKEN=placeholder-value-1\nURL=placeholder-value-2\n"
	for _, tt := range []struct {
		name          string
		before, after map[string]string
		want          string
	}{
		{"folder named .envs", nil, map[string]string{".envs/main.go": "package hidden\n"}, "+package hidden"},
		{"folder named .env.d", nil, map[string]string{"a/.env.d/keys.go": "package keys\n"}, "+package keys"},
		{"twin of a new example file", nil,
			map[string]string{".env.example": "package twin\n", "twin.go": "package twin\n"}, "+++ b/twin.go\n@@ -0,0 +1 @@\n+package twin"},
		{"empty file shared with an empty example", map[string]string{".env.example": "", "__init__.py": ""},
			map[string]string{"__init__.py": "import os\n"}, "+import os"},
		{"edited copy of an unchanged .env", map[string]string{"config/.env": values},
			map[string]string{"settings.txt": values + "# copied\n"}, "+# copied"},
		{"line also present in a .env", map[string]string{".env": values, "notes.md": "notes\n"},
			map[string]string{"notes.md": "notes\nTOKEN=placeholder-value-1\n"}, "+TOKEN=placeholder-value-1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newDiffRepo(t)
			r.write("code.go", "package a\n")
			for name, content := range tt.before {
				r.write(name, content)
			}
			base := r.commit("base")
			for name, content := range tt.after {
				r.write(name, content)
			}
			head := r.commit("change")

			text, got := r.diff(base, head)
			if !strings.Contains(text, tt.want) || len(got.Unreviewed) != 0 {
				t.Fatalf("diff file lacks %q (unreviewed %v):\n%s", tt.want, got.Unreviewed, text)
			}
		})
	}
}

// A literal exclude pathspec also matches everything under that path, so a
// .env file replaced by a folder must not take the folder's files with it.
func TestWriteReviewDiffEnvFileReplacedByFolder(t *testing.T) {
	r := newDiffRepo(t)
	r.write(".env", "TOKEN=replaced-file-secret\n")
	base := r.commit("base")
	r.git("rm", "-q", ".env")
	r.write(".env/main.go", "package visible\n\nfunc run() {}\n")
	r.write(".env/.env.local", "TOKEN=nested-secret\n")
	head := r.commit("change")

	text, _ := r.diff(base, head)
	if !strings.Contains(text, "+package visible") || strings.Contains(text, "secret") {
		t.Fatalf("unexpected diff file:\n%s", text)
	}
}

func TestWriteReviewDiffIgnoresReplaceRefs(t *testing.T) {
	r := newDiffRepo(t)
	r.write("a.txt", "one\n")
	base := r.commit("base")
	r.write("a.txt", "what the pull request changes\n")
	head := r.commit("head")
	r.git("switch", "-q", "-c", "other", base)
	r.write("a.txt", "what a replace ref claims\n")
	r.git("replace", head, r.commit("other"))

	text, _ := r.diff(base, head)
	if !strings.Contains(text, "+what the pull request changes") || strings.Contains(text, "replace ref claims") {
		t.Fatalf("a replace ref altered the diff:\n%s", text)
	}
}

func TestWriteReviewDiffPartialCloneFailsWithoutFetching(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	source := newDiffRepo(t)
	source.write("a.txt", "one\n")
	base := source.commit("base")
	source.write("a.txt", "two\n")
	head := source.commit("head")
	source.git("config", "uploadpack.allowFilter", "true")
	clone := diffRepo{t: t, dir: t.TempDir()}
	clone.git("clone", "-q", "--filter=blob:none", "--no-checkout", "file://"+filepath.ToSlash(source.dir), ".")
	marker := filepath.Join(t.TempDir(), "transport-ran")
	script := filepath.Join(t.TempDir(), "upload-pack.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho ran >> '"+marker+"'\nexec git-upload-pack \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	clone.git("config", "remote.origin.uploadpack", script)

	path := filepath.Join(t.TempDir(), "diff.patch")
	got := writeReviewDiff(context.Background(), clone.dir, []string{base}, head, path)
	if got.Err == "" {
		t.Fatalf("diff = %+v, want a failure for the missing objects", got)
	}
	for _, name := range []string{marker, path} {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("%s exists (stat err %v)", name, err)
		}
	}
}

func TestWriteReviewDiffOnlyEnvChangesLeaksNothing(t *testing.T) {
	r := newDiffRepo(t)
	r.write("code.go", "package a\n")
	base := r.commit("base")
	r.write(".env", "TOKEN=only-env-secret\n")
	head := r.commit("env")

	text, _ := r.diff(base, head)
	if strings.Contains(text, "only-env-secret") || !strings.Contains(text, `".env"`) {
		t.Fatalf("unexpected diff file:\n%s", text)
	}
}

func TestWriteReviewDiffLargeDiffIsStreamedWhole(t *testing.T) {
	r := newDiffRepo(t)
	r.write("big.txt", "start\n")
	base := r.commit("base")
	const rows = 200_000
	r.write("big.txt", strings.Repeat(strings.Repeat("x", 90)+"\n", rows)+"last-line-of-the-change\n")
	head := r.commit("big")

	var before, after runtime.MemStats
	path := filepath.Join(t.TempDir(), "diff.patch")
	runtime.GC()
	runtime.ReadMemStats(&before)
	got := writeReviewDiff(context.Background(), r.dir, []string{base}, head, path)
	runtime.ReadMemStats(&after)
	if got.Err != "" {
		t.Fatal(got.Err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > uint64(info.Size())/4 {
		t.Fatalf("allocated %d bytes for a %d byte diff", allocated, info.Size())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Lines < rows || !strings.HasSuffix(string(data), "+last-line-of-the-change\n"+diffEndMarker+"\n") {
		t.Fatalf("diff is incomplete: %d lines", got.Lines)
	}
}

func TestWriteReviewDiffFailureLeavesNoFile(t *testing.T) {
	r := newDiffRepo(t)
	r.write("a.txt", "one\n")
	head := r.commit("base")
	missing := strings.Repeat("0123456789", 4)
	for _, tt := range []struct {
		name  string
		repo  string
		bases []string
		head  string
	}{
		{"no base", r.dir, nil, head},
		{"base not in the repository", r.dir, []string{missing}, head},
		{"head not in the repository", r.dir, []string{head}, missing},
		{"option as base", r.dir, []string{"--output=x"}, head},
		{"not a repository", t.TempDir(), []string{head}, head},
		// An empty diff would tell the reviewer nothing changed.
		{"nothing to compare", r.dir, []string{head}, head},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "diff.patch")
			if err := os.WriteFile(path, []byte("stale diff from an earlier attempt"), 0o600); err != nil {
				t.Fatal(err)
			}
			got := writeReviewDiff(context.Background(), tt.repo, tt.bases, tt.head, path)
			if got.Err == "" || got.Path != "" {
				t.Fatalf("diff = %+v, want a failure", got)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
				t.Fatalf("left files behind: %v %v", entries, err)
			}
		})
	}
}

type diffPRs []domain.PullRequest

func (p diffPRs) ListPRsBySession(context.Context, domain.SessionID) ([]domain.PullRequest, error) {
	return p, nil
}

func TestPrepareInvocationWritesOneDiffPerQueuedTask(t *testing.T) {
	r := newDiffRepo(t)
	r.write("a.txt", "one\n")
	base := r.commit("base")
	r.git("switch", "-q", "-c", "first")
	r.write("first.txt", "first change\n")
	first := r.commit("first")
	r.git("switch", "-q", "-c", "second", base)
	r.write("second.txt", "second change\n")
	second := r.commit("second")
	r.git("update-ref", "refs/remotes/origin/main", base)

	const url1, url2, url3 = "https://github.com/o/r/pull/1", "https://github.com/o/r/pull/2", "https://github.com/o/r/pull/3"
	launcher := NewLauncher(nil, nil, t.TempDir(), WithPullRequests(diffPRs{
		{URL: url1, BaseSHA: base},
		// The recorded base commit was never fetched; the target branch was.
		{URL: url2, BaseSHA: strings.Repeat("ab", 20), TargetBranch: "main"},
	})).(*agentLauncher)
	inv, err := launcher.prepareInvocation(context.Background(), LaunchSpec{
		WorkerID: "w-1", BatchID: "batch-1", RunID: "run-1", PRURL: url1, TargetSHA: first, WorkspacePath: r.dir,
		ReviewQueue: []ports.ReviewTask{
			{RunID: "run-1", PRURL: url1, TargetSHA: first},
			{RunID: "run-2", PRURL: url2, TargetSHA: second},
			{RunID: "run-3", PRURL: url3, TargetSHA: second},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	task, err := os.ReadFile(inv.TaskPromptFile)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(inv.TaskPromptFile)
	wantFiles := []string{filepath.Join(dir, "diff-run-1.patch"), filepath.Join(dir, "diff-run-2.patch")}
	if !slices.Equal(inv.DiffFiles, wantFiles) {
		t.Fatalf("DiffFiles = %v, want %v", inv.DiffFiles, wantFiles)
	}
	for run, want := range map[string]string{"run-1": "+first change", "run-2": "+second change"} {
		path := filepath.Join(dir, "diff-"+run+".patch")
		data, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(data), want) {
			t.Fatalf("diff for %s: %v\n%s", run, err, data)
		}
		if !strings.Contains(string(task), filepath.ToSlash(path)) {
			t.Fatalf("task does not name %s:\n%s", path, task)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "diff-run-3.patch")); !os.IsNotExist(err) {
		t.Fatalf("diff for a pull request without a base: %v", err)
	}
	if !strings.Contains(string(task), "run run-3 ("+url3+"): Delegient could NOT generate the diff") {
		t.Fatalf("task does not report the missing diff:\n%s", task)
	}
}

func TestWriteReviewDiffIgnoresInheritedGitEnvironment(t *testing.T) {
	r := newDiffRepo(t)
	r.write(".env", "TOKEN=old-secret\n")
	r.write("main.go", "package main\n")
	base := r.commit("base")
	r.write(".env", "TOKEN=new-secret\n")
	r.write("main.go", "package main // changed\n")
	head := r.commit("head")
	for _, name := range []string{"GIT_LITERAL_PATHSPECS", "GIT_ICASE_PATHSPECS", "GIT_CONFIG_COUNT"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "1")
			path := filepath.Join(t.TempDir(), "diff.patch")
			got := writeReviewDiff(context.Background(), r.dir, []string{base}, head, path)
			data, err := os.ReadFile(path)
			if got.Err != "" || err != nil {
				t.Fatalf("writeReviewDiff: %q %v", got.Err, err)
			}
			if !strings.Contains(string(data), "+package main // changed") || strings.Contains(string(data), "secret") {
				t.Errorf("diff file:\n%s", data)
			}
		})
	}
}

func TestWriteReviewDiffFailureKeepsTheRenamesItFound(t *testing.T) {
	r := newDiffRepo(t)
	r.write(".env", "A=1\nB=2\nC=3\n")
	base := r.commit("base")
	r.git("mv", ".env", "settings.txt")
	head := r.commit("head")
	// The diff file cannot be created, which happens after the files are listed.
	after := writeReviewDiff(context.Background(), r.dir, []string{base}, head, filepath.Join(t.TempDir(), "missing", "diff.patch"))
	if after.Err == "" || !after.Classified || !slices.Equal(after.Unreviewed, []string{`".env" -> "settings.txt"`}) ||
		after.MergeBase != base || !slices.Equal(after.Omitted, []string{".env", "settings.txt"}) {
		t.Errorf("failure after listing = %+v", after)
	}
	before := writeReviewDiff(context.Background(), r.dir, []string{"no-such-base"}, head, filepath.Join(t.TempDir(), "diff.patch"))
	if before.Err == "" || before.Classified {
		t.Errorf("failure before listing = %+v", before)
	}
}

func TestReviewDiffTextWhenAFileBecameAFolderWithAnEnvFile(t *testing.T) {
	r := newDiffRepo(t)
	r.write("config", "plain\n")
	base := r.commit("base")
	r.git("rm", "-q", "config")
	r.write("config/.env", "TOKEN=secret\n")
	head := r.commit("head")
	// The diff file cannot be created, which happens after the files are listed.
	diff := writeReviewDiff(context.Background(), r.dir, []string{base}, head, filepath.Join(t.TempDir(), "missing", "diff.patch"))
	diff.RunID, diff.PRURL = "run-1", "u"
	text := reviewDiffText([]reviewDiff{diff})
	for _, want := range []string{"git show '" + base + ":<path>' --", "git show '" + head + ":<path>' --", `never read either side of them: "config/.env"`} {
		if !strings.Contains(text, want) {
			t.Errorf("task lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "-- <path>") {
		t.Errorf("task suggests reading by pathspec:\n%s", text)
	}
}

// withoutAttrSource runs git as a version before 2.41 does: it does not read
// GIT_ATTR_SOURCE, so the pull request's .gitattributes apply.
func withoutAttrSource(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script := "#!/bin/sh\nunset GIT_ATTR_SOURCE\nexec '" + git + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// Without GIT_ATTR_SOURCE a .gitattributes can keep text out of the diff file.
// Each such file is named as not reviewed, which stops an approval.
func TestWriteReviewDiffWithoutAttrSourceNamesHiddenText(t *testing.T) {
	r := newDiffRepo(t)
	r.write("main.go", "package main\n")
	r.write("gone.go", "package gone\n")
	base := r.commit("base")
	r.write(".gitattributes", "*.go -diff\n*.bin -diff\n")
	r.write("main.go", "package main // hidden change\n")
	r.git("rm", "-q", "gone.go")
	r.write("dir/new name.go", "package added // hidden file\n")
	r.write("logo.bin", "a\x00b")
	r.write("shown.txt", "plain change\n")
	head := r.commit("change")
	withoutAttrSource(t)

	text, got := r.diff(base, head)
	if strings.Contains(text, "hidden change") {
		t.Fatal("the simulated git still ignores .gitattributes")
	}
	if want := []string{"dir/new name.go", "gone.go", "main.go"}; !slices.Equal(got.Hidden, want) {
		t.Fatalf("Hidden = %q, want %q", got.Hidden, want)
	}
	if !slices.Equal(got.Binary, []string{"logo.bin"}) || !strings.Contains(text, `# binary file, content not shown: "logo.bin"`) ||
		!strings.Contains(text, "+plain change") || !strings.Contains(text, "# NOT REVIEWED (its .gitattributes hides it from this Git): \"main.go\"\n") {
		t.Fatalf("Binary = %q\n%s", got.Binary, text)
	}
	got.RunID, got.PRURL = "run-1", "u"
	task := reviewDiffText([]reviewDiff{got})
	for _, want := range []string{`NOT REVIEWED: "main.go"`, "cannot ignore", "You cannot approve a task with a NOT REVIEWED file"} {
		if !strings.Contains(task, want) {
			t.Errorf("task lacks %q:\n%s", want, task)
		}
	}
}

// A file git itself finds binary stays binary, and blocks nothing.
func TestWriteReviewDiffWithoutAttrSourceKeepsRealBinaries(t *testing.T) {
	r := newDiffRepo(t)
	r.write("old.bin", "a\x00b")
	r.write("edited.bin", "text before\n")
	base := r.commit("base")
	r.git("rm", "-q", "old.bin")
	r.write("edited.bin", "a\x00c")
	r.write("large.bin", "a\x00"+strings.Repeat("x", 4<<20))
	head := r.commit("binary")
	withoutAttrSource(t)

	_, got := r.diff(base, head)
	if len(got.Hidden) != 0 || !slices.Equal(got.Binary, []string{"edited.bin", "large.bin", "old.bin"}) {
		t.Fatalf("Binary = %q, Hidden = %q", got.Binary, got.Hidden)
	}
	got.RunID, got.PRURL = "run-1", "u"
	if task := reviewDiffText([]reviewDiff{got}); strings.Contains(task, "NOT REVIEWED") {
		t.Errorf("task blocks a binary file:\n%s", task)
	}
}

// fakeCatFile puts a git on PATH that answers cat-file with script.
func fakeCatFile(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// Only the first 8000 bytes matter, so the rest of a blob is not transferred.
func TestHasNULStopsReadingAtTheLimit(t *testing.T) {
	fakeCatFile(t, `printf 'a\000'; exec yes`) // a blob with no end
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if !(diffGit{repo: t.TempDir()}).hasNUL(ctx, "HEAD", "big.bin") {
		t.Error("the NUL before the limit was not found")
	}
	if ctx.Err() != nil {
		t.Fatal("git was read until the deadline")
	}
}

// A git that fails did not show the file's content, so it proves nothing.
func TestHasNULIgnoresAFailedRead(t *testing.T) {
	fakeCatFile(t, `printf 'a\000'; exit 128`)
	if (diffGit{repo: t.TempDir()}).hasNUL(context.Background(), "HEAD", "broken.bin") {
		t.Error("a failed read counted as binary content")
	}
}
