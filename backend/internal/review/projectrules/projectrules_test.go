package projectrules

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

func TestParseExtractsTopLevelListItemsWithLines(t *testing.T) {
	src := "# Title\n" + // 1
		"\n" + // 2
		"- First rule\n" + // 3
		"  continues here\n" + // 4
		"  - nested child\n" + // 5
		"- Second rule\n" + // 6
		"\n" + // 7
		"1. Numbered rule\n" // 8
	got := Parse("AGENTS.md", []byte(src))
	if len(got) != 3 {
		t.Fatalf("got %d rules, want 3: %+v", len(got), got)
	}
	wantIDs := []string{"AGENTS.md:3", "AGENTS.md:6", "AGENTS.md:8"}
	for i, r := range got {
		if r.ID != wantIDs[i] {
			t.Errorf("rule %d id = %q, want %q", i, r.ID, wantIDs[i])
		}
		if r.Kind != domain.ReviewRuleKindProject || r.Status != domain.ReviewRuleStatusPending || r.Source != "AGENTS.md" {
			t.Errorf("rule %d has wrong metadata: %+v", i, r)
		}
	}
	if got[0].SourceLine != 3 {
		t.Errorf("SourceLine = %d, want 3", got[0].SourceLine)
	}
	if got[0].Text != "First rule continues here - nested child" {
		t.Errorf("nested/continuation not folded: %q", got[0].Text)
	}
	if got[2].Text != "Numbered rule" {
		t.Errorf("numbered text = %q", got[2].Text)
	}
}

func TestParseSkipsCodeFencesTablesAndHeadings(t *testing.T) {
	src := "## Heading\n" +
		"```bash\n" +
		"- not a rule\n" +
		"npm run x\n" +
		"```\n" +
		"| a | b |\n" +
		"|---|---|\n" +
		"> quoted\n" +
		"[link](https://example.com)\n" +
		"---\n" +
		"- real rule\n"
	got := Parse("AGENTS.md", []byte(src))
	if len(got) != 1 || got[0].Text != "real rule" {
		t.Fatalf("got %+v, want only 'real rule'", got)
	}
}

func TestParseTruncatesLongRuleAtRuneBoundary(t *testing.T) {
	long := "- " + strings.Repeat("é", 900) + "\n"
	got := Parse("AGENTS.md", []byte(long))
	if len(got) != 1 {
		t.Fatalf("got %d rules", len(got))
	}
	text := got[0].Text
	if !utf8.ValidString(text) {
		t.Fatal("truncated text is not valid UTF-8")
	}
	if n := utf8.RuneCountInString(text); n > MaxRuleRunes {
		t.Fatalf("rune count = %d, want <= %d", n, MaxRuleRunes)
	}
	if !strings.HasSuffix(text, "...") {
		t.Fatalf("missing ellipsis suffix")
	}
}

func TestParseDeduplicatesWithinFile(t *testing.T) {
	got := Parse("AGENTS.md", []byte("- same\n- other\n- same\n"))
	if len(got) != 2 {
		t.Fatalf("got %d rules, want 2: %+v", len(got), got)
	}
	if got[0].ID != "AGENTS.md:1" {
		t.Errorf("first occurrence must win, got %q", got[0].ID)
	}
}

func TestParseKeepsParagraphRules(t *testing.T) {
	src := "# Heading\n\nAlways read the design doc\nbefore changing UI.\n\nNext paragraph rule.\n"
	got := Parse("CLAUDE.md", []byte(src))
	if len(got) != 2 {
		t.Fatalf("got %d rules, want 2: %+v", len(got), got)
	}
	if got[0].Text != "Always read the design doc before changing UI." || got[0].ID != "CLAUDE.md:3" {
		t.Errorf("paragraph rule = %+v", got[0])
	}
}

func TestBuiltinHasStableID(t *testing.T) {
	b := Builtin()
	if len(b) != 1 {
		t.Fatalf("builtin count = %d", len(b))
	}
	r := b[0]
	if r.ID != "delegient:tests" {
		t.Errorf("id = %q", r.ID)
	}
	if r.Kind != domain.ReviewRuleKindBuiltin || r.Source != "delegient" || r.SourceLine != 0 || r.Status != domain.ReviewRuleStatusPending {
		t.Errorf("metadata = %+v", r)
	}
	if !strings.Contains(r.Text, "delivered the tests") {
		t.Errorf("text = %q", r.Text)
	}
}

func fakeRead(files map[string]string, gotRef *string) ReadFunc {
	return func(_ context.Context, ref, path string) ([]byte, bool, error) {
		if gotRef != nil {
			*gotRef = ref
		}
		c, ok := files[path]
		return []byte(c), ok, nil
	}
}

func TestLoadSkipsMissingFilesAndAppendsBuiltin(t *testing.T) {
	l := Loader{Read: fakeRead(map[string]string{"AGENTS.md": "- a\n"}, nil)}
	got, err := l.Load(context.Background(), "base", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "AGENTS.md:1" || got[1].ID != domain.BuiltinTestsRuleID {
		t.Fatalf("got %+v", got)
	}
}

func TestLoadReadsAtGivenRef(t *testing.T) {
	var ref string
	l := Loader{Read: fakeRead(map[string]string{"AGENTS.md": "- a\n"}, &ref)}
	if _, err := l.Load(context.Background(), "basesha123", nil); err != nil {
		t.Fatal(err)
	}
	if ref != "basesha123" {
		t.Fatalf("ref = %q", ref)
	}
}

func TestLoadPropagatesReadError(t *testing.T) {
	boom := errors.New("boom")
	l := Loader{Read: func(context.Context, string, string) ([]byte, bool, error) { return nil, false, boom }}
	if _, err := l.Load(context.Background(), "base", nil); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
}

func TestLoaderSkipsDesignRulesWhenNoUIFilesChanged(t *testing.T) {
	files := map[string]string{"AGENTS.md": "- a\n", "CLAUDE.md": "- c\n", "DESIGN.md": "- d\n"}
	l := Loader{Read: fakeRead(files, nil)}
	got, err := l.Load(context.Background(), "base", []string{"backend/main.go", "docs/x.md"})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range got {
		if r.Source == "DESIGN.md" {
			t.Fatalf("DESIGN.md rule included without UI changes: %+v", r)
		}
	}
	if len(got) != 3 {
		t.Fatalf("got %d rules, want AGENTS + CLAUDE + builtin", len(got))
	}
}

func TestLoaderIncludesDesignRulesWhenUIFilesChanged(t *testing.T) {
	files := map[string]string{"AGENTS.md": "- a\n", "CLAUDE.md": "- c\n", "DESIGN.md": "- d\n"}
	for _, changed := range []string{"frontend/src/renderer/App.tsx", "frontend/src/styles/x.css", "packages/product-ui/src/a.ts"} {
		l := Loader{Read: fakeRead(files, nil)}
		got, err := l.Load(context.Background(), "base", []string{"backend/x.go", changed})
		if err != nil {
			t.Fatal(err)
		}
		var hasDesign bool
		for _, r := range got {
			hasDesign = hasDesign || r.Source == "DESIGN.md"
		}
		if !hasDesign || len(got) != 4 {
			t.Fatalf("changed=%s: got %+v", changed, got)
		}
	}
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestWorkspaceLoaderAppliesDesignRulesOnlyForUIChanges(t *testing.T) {
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q", "-b", "main")
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("AGENTS.md", "- agents rule\n")
	write("DESIGN.md", "- design rule\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-q", "-m", "base")
	base := gitRun(t, dir, "rev-parse", "HEAD")

	gitRun(t, dir, "switch", "-q", "-c", "backend-change")
	write("backend/x.go", "package x\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-q", "-m", "backend")
	backendHead := gitRun(t, dir, "rev-parse", "HEAD")

	gitRun(t, dir, "switch", "-q", "-c", "ui-change", base)
	write("frontend/src/renderer/App.tsx", "export {}\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-q", "-m", "ui")
	uiHead := gitRun(t, dir, "rev-parse", "HEAD")

	loader := NewWorkspaceLoader()
	sources := func(head string) []string {
		rules, err := loader.Load(context.Background(), dir, base, head)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rules {
			out = append(out, r.Source)
		}
		return out
	}
	if got := strings.Join(sources(backendHead), ","); got != "AGENTS.md,delegient" {
		t.Errorf("backend-only sources = %s", got)
	}
	if got := strings.Join(sources(uiHead), ","); got != "AGENTS.md,DESIGN.md,delegient" {
		t.Errorf("ui sources = %s", got)
	}
	if _, err := loader.Load(context.Background(), dir, base, ""); err == nil {
		t.Error("missing head must fail instead of dropping rules")
	}
}

func TestGitReaderReadsFromBaseNotWorkingTree(t *testing.T) {
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("- rule A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-q", "-m", "base")
	mainSHA := gitRun(t, dir, "rev-parse", "HEAD")
	gitRun(t, dir, "switch", "-q", "-c", "feature")
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("- weakened\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "commit", "-q", "-am", "weaken")

	read := GitReader(dir)
	ctx := context.Background()
	content, found, err := read(ctx, mainSHA, "AGENTS.md")
	if err != nil || !found || string(content) != "- rule A\n" {
		t.Fatalf("content=%q found=%v err=%v", content, found, err)
	}
	_, found, err = read(ctx, mainSHA, "DESIGN.md")
	if err != nil || found {
		t.Fatalf("missing file: found=%v err=%v", found, err)
	}
	if _, _, err = read(ctx, "0000000000000000000000000000000000000000", "AGENTS.md"); err == nil {
		t.Fatal("bogus ref must return an error")
	}
}

// GitHub creates the commit that joins the last part, so the workspace has
// never seen the final head it is asked to review.
func TestWorkspaceLoaderFetchesCommitsMadeOnTheRemote(t *testing.T) {
	origin, workspace, other := t.TempDir(), t.TempDir(), t.TempDir()
	gitRun(t, origin, "init", "--bare", "--initial-branch=main")
	gitRun(t, other, "clone", origin, ".")
	if err := os.WriteFile(filepath.Join(other, "AGENTS.md"), []byte("- Keep it small.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitRun(t, other, "add", ".")
	gitRun(t, other, "commit", "-m", "base")
	gitRun(t, other, "push", "origin", "HEAD:main")
	gitRun(t, workspace, "clone", origin, ".")

	// Both move on the remote after the workspace was cloned.
	gitRun(t, other, "commit", "--allow-empty", "-m", "new base")
	gitRun(t, other, "push", "origin", "HEAD:main")
	base := gitRun(t, other, "rev-parse", "HEAD")
	gitRun(t, other, "commit", "--allow-empty", "-m", "joined parts")
	gitRun(t, other, "push", "origin", "HEAD:refs/heads/issue")
	head := gitRun(t, other, "rev-parse", "HEAD")

	rules, err := NewWorkspaceLoader().Load(context.Background(), workspace, base, head)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !slices.ContainsFunc(rules, func(r domain.ReviewRuleCheck) bool { return strings.Contains(r.Text, "Keep it small") }) {
		t.Fatalf("rules = %+v, want the project rule", rules)
	}

	_, err = NewWorkspaceLoader().Load(context.Background(), workspace, base, strings.Repeat("a", 40))
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("Load of a commit the remote lacks = %v, want not available", err)
	}
}
