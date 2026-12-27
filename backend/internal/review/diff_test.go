package review

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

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

func TestWriteReviewDiffWithholdsEnvFiles(t *testing.T) {
	const secret = "s3cr3t-value-must-not-appear"
	body := func(name string) string {
		return "A=1\nB=2\nC=3\nD=4\nTOKEN=" + secret + "-" + name + "\n"
	}
	r := newDiffRepo(t)
	r.write(".env", body("root"))
	r.write("config/.Env.local", body("nested"))
	r.write("renamed/.ENV.prod", body("renamed"))
	r.write("copied/.env.shared", body("copied"))
	r.write("moved-in.txt", "x\ny\nz\nTOKEN="+secret+"-moved-in\n")
	r.write("code.go", "package a\n")
	base := r.commit("base")
	r.write(".env", body("root-changed"))
	r.write("config/.Env.local", body("nested-changed"))
	r.git("mv", "renamed/.ENV.prod", "renamed/settings.txt")
	r.write("renamed/settings.txt", body("renamed")+"E=5\n")
	r.write("copied/plain.txt", body("copied"))
	r.git("mv", "moved-in.txt", "sub.envs.txt")
	r.git("mv", "sub.envs.txt", ".envrc")
	r.write(".env.d/keys", body("dir"))
	r.write("code.go", "package b\n")
	head := r.commit("change")

	text, got := r.diff(base, head)
	if strings.Contains(text, secret) {
		t.Fatalf("an .env value reached the diff file:\n%s", text)
	}
	for _, name := range []string{".env", "config/.Env.local", "renamed/.ENV.prod", "renamed/settings.txt", "copied/plain.txt", ".envrc", "moved-in.txt", ".env.d/keys"} {
		if !strings.Contains(text, `# content withheld (.env* values): "`+name+`"`) {
			t.Errorf("diff file does not name %s; omitted=%v", name, got.Omitted)
		}
	}
	if !strings.Contains(text, "+package b") {
		t.Fatalf("diff lacks the code change:\n%s", text)
	}
}

// An exact copy of a .env* file that did not itself change: git pairs it with
// nothing, so only its content identifies it.
func TestWriteReviewDiffWithholdsCopyOfUnchangedEnvFile(t *testing.T) {
	r := newDiffRepo(t)
	r.write("app/.env", "TOKEN=unchanged-secret\n")
	base := r.commit("base")
	r.write("notes.txt", "TOKEN=unchanged-secret\n")
	head := r.commit("copy")

	text, _ := r.diff(base, head)
	if strings.Contains(text, "unchanged-secret") || !strings.Contains(text, `"notes.txt"`) {
		t.Fatalf("unexpected diff file:\n%s", text)
	}
}

// Edited copies of a .env* file: git's default copy detection does not look at
// unchanged sources, and never pairs two new files or a file that already
// existed.
func TestWriteReviewDiffWithholdsEditedEnvCopies(t *testing.T) {
	const secrets = "TOKEN=s3cr3t-token-value\nexport API_KEY=\"s3cr3t-api-key\"\nDB=s3cr3t-db-url\n"
	// Too short to be matched line by line: only copy detection finds these.
	const short = "A=zq1\nB=zq2\nC=zq3\nD=zq4\nE=zq5\nF=zq6\n"
	for _, tt := range []struct {
		name          string
		before, after map[string]string
		leak          []string
	}{
		{"unchanged source, line added",
			map[string]string{"config/.env": secrets},
			map[string]string{"settings.txt": secrets + "# copied\n"}, []string{"s3cr3t"}},
		{"unchanged source, short values",
			map[string]string{"config/.env": short},
			map[string]string{"settings.txt": short + "# copied\n"}, []string{"zq1", "zq6"}},
		{"new source",
			nil,
			map[string]string{".env": secrets, "settings.txt": "# copied\n" + secrets}, []string{"s3cr3t"}},
		{"pasted into an existing file",
			map[string]string{".env": secrets, "notes.md": "notes\n"},
			map[string]string{"notes.md": "notes\n  API_KEY=\"s3cr3t-api-key\"\r\n"}, []string{"s3cr3t"}},
		{"removed from an existing file",
			map[string]string{".env": secrets, "notes.md": "notes\n" + secrets},
			map[string]string{"notes.md": "notes\n"}, []string{"s3cr3t"}},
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
			r.write("code.go", "package b\n")
			head := r.commit("change")

			text, _ := r.diff(base, head)
			for _, value := range tt.leak {
				if strings.Contains(text, value) {
					t.Fatalf("an .env value reached the diff file:\n%s", text)
				}
			}
			if !strings.Contains(text, "+package b") {
				t.Fatalf("diff lacks the code change:\n%s", text)
			}
		})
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
