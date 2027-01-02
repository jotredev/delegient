// Package projectrules turns the repository's guidance files (AGENTS.md,
// CLAUDE.md, DESIGN.md) into the rule list a reviewer checks one by one.
package projectrules

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/process"
)

// RuleFiles are the repo-relative files rules are read from, in rule order.
var RuleFiles = []string{"AGENTS.md", "CLAUDE.md", "DESIGN.md"}

// DesignFile is the rule file that applies only to interface changes.
const DesignFile = "DESIGN.md"

// uiPathPrefixes mark a PR as an interface change, which makes DESIGN.md rules
// apply.
var uiPathPrefixes = []string{
	"frontend/src/renderer/",
	"frontend/src/styles/",
	"packages/product-ui/",
}

// MaxRuleRunes caps the stored text of one rule.
const MaxRuleRunes = 600

const builtinTestsText = "The worker delivered the tests for its part of the change: every changed or added behavior in non-test code is covered by tests included in this PR, unless the PR changes only docs, configuration or generated files, or the sub-issue is an end-to-end-tests-only piece."

var (
	listItemRE = regexp.MustCompile(`^(?:[-*]|\d+\.)\s+`)
	ruleRE     = regexp.MustCompile(`^(?:-{3,}|\*{3,}|_{3,})\s*$`)
	linkLineRE = regexp.MustCompile(`^(?:\[[^\]]*\]\([^)]*\)|<https?://[^>]*>|https?://\S+)\s*$`)
)

// Builtin returns the rules Delegient applies to every review.
func Builtin() []domain.ReviewRuleCheck {
	return []domain.ReviewRuleCheck{{
		ID:     domain.BuiltinTestsRuleID,
		Kind:   domain.ReviewRuleKindBuiltin,
		Source: "delegient",
		Text:   builtinTestsText,
		Status: domain.ReviewRuleStatusPending,
	}}
}

type ruleBuilder struct {
	source string
	rules  []domain.ReviewRuleCheck
	seen   map[string]bool

	open   bool
	isItem bool
	line   int
	parts  []string
}

func (b *ruleBuilder) flush() {
	if !b.open {
		return
	}
	b.open = false
	text := truncate(strings.Join(strings.Fields(strings.Join(b.parts, " ")), " "))
	b.parts = nil
	if text == "" || b.seen[text] {
		return
	}
	b.seen[text] = true
	b.rules = append(b.rules, domain.ReviewRuleCheck{
		ID:         b.source + ":" + strconv.Itoa(b.line),
		Kind:       domain.ReviewRuleKindProject,
		Source:     b.source,
		SourceLine: b.line,
		Text:       text,
		Status:     domain.ReviewRuleStatusPending,
	})
}

func (b *ruleBuilder) start(line int, item bool, text string) {
	b.flush()
	b.open, b.isItem, b.line = true, item, line
	b.parts = []string{text}
}

func truncate(s string) string {
	if utf8.RuneCountInString(s) <= MaxRuleRunes {
		return s
	}
	r := []rune(s)
	return string(r[:MaxRuleRunes-3]) + "..."
}

// Parse extracts rules from one markdown file. Every rule is pending.
func Parse(source string, content []byte) []domain.ReviewRuleCheck {
	b := &ruleBuilder{source: source, seen: map[string]bool{}}
	inFence := false
	fenceMarker := ""
	blankSinceOpen := false
	for i, raw := range strings.Split(string(content), "\n") {
		lineNo := i + 1
		line := strings.TrimRight(raw, " \t\r")
		trimmed := strings.TrimSpace(line)

		if marker := fenceStart(trimmed); marker != "" {
			if inFence {
				if strings.HasPrefix(trimmed, fenceMarker) {
					inFence = false
				}
			} else {
				inFence, fenceMarker = true, marker
			}
			continue
		}
		if inFence {
			continue
		}
		if trimmed == "" {
			if b.open && !b.isItem {
				b.flush()
			}
			blankSinceOpen = b.open
			continue
		}
		indented := line[0] == ' ' || line[0] == '\t'
		switch {
		case indented:
			// Continuation or nested item of the open list item; indented text
			// outside an item (indented code) is ignored.
			if b.open && b.isItem {
				b.parts = append(b.parts, listItemRE.ReplaceAllString(trimmed, "- "))
			}
		case strings.HasPrefix(trimmed, "#"):
			b.flush()
		case strings.HasPrefix(trimmed, "|"), strings.HasPrefix(trimmed, ">"),
			strings.HasPrefix(trimmed, "<!--"), ruleRE.MatchString(trimmed), linkLineRE.MatchString(trimmed):
			b.flush()
		case listItemRE.MatchString(trimmed):
			b.start(lineNo, true, listItemRE.ReplaceAllString(trimmed, ""))
		case b.open && !blankSinceOpen:
			b.parts = append(b.parts, trimmed) // lazy continuation or paragraph line
		default:
			b.start(lineNo, false, trimmed)
		}
		blankSinceOpen = false
	}
	b.flush()
	return b.rules
}

func fenceStart(trimmed string) string {
	for _, m := range []string{"```", "~~~"} {
		if strings.HasPrefix(trimmed, m) {
			return m
		}
	}
	return ""
}

// ReadFunc reads path at git ref. found is false when the path does not exist
// at that ref; every other failure is an error.
type ReadFunc func(ctx context.Context, ref, path string) (content []byte, found bool, err error)

// Loader builds the rule list for a review run.
type Loader struct{ Read ReadFunc }

// Load returns the rules that apply to a PR: AGENTS.md and CLAUDE.md always,
// DESIGN.md only when changedPaths touch interface files, then the built-in
// rules. Files are read at ref (the PR base commit).
func (l Loader) Load(ctx context.Context, ref string, changedPaths []string) ([]domain.ReviewRuleCheck, error) {
	designApplies := touchesUI(changedPaths)
	var rules []domain.ReviewRuleCheck
	for _, file := range RuleFiles {
		if file == DesignFile && !designApplies {
			continue
		}
		content, found, err := l.Read(ctx, ref, file)
		if err != nil {
			return nil, fmt.Errorf("read %s at %s: %w", file, ref, err)
		}
		if !found {
			continue
		}
		rules = append(rules, Parse(file, content)...)
	}
	return append(rules, Builtin()...), nil
}

func touchesUI(paths []string) bool {
	for _, p := range paths {
		for _, prefix := range uiPathPrefixes {
			if strings.HasPrefix(p, prefix) {
				return true
			}
		}
	}
	return false
}

// GitReader reads files from a workspace's git object store with
// `git show <ref>:<path>`, so a worker's edits in its own branch cannot change
// the rules it is reviewed against.
func GitReader(workspacePath string) ReadFunc {
	return func(ctx context.Context, ref, path string) ([]byte, bool, error) {
		cmd := process.CommandContext(ctx, "git", "-C", workspacePath, "show", ref+":"+path)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, false, ctxErr
			}
			msg := stderr.String()
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) && exitErr.ExitCode() == 128 &&
				(strings.Contains(msg, "exists on disk, but not in") || strings.Contains(msg, "does not exist in")) {
				// Git words an unknown full-length sha like a missing path, so
				// confirm the ref resolves before treating the file as absent.
				check := process.CommandContext(ctx, "git", "-C", workspacePath, "cat-file", "-e", ref+"^{commit}")
				if check.Run() == nil {
					return nil, false, nil
				}
			}
			return nil, false, fmt.Errorf("git show %s:%s: %w: %s", ref, path, err, strings.TrimSpace(msg))
		}
		return stdout.Bytes(), true, nil
	}
}

// WorkspaceLoader is the production rule loader: it reads rule files from a
// worker workspace's git objects.
type WorkspaceLoader struct{}

// NewWorkspaceLoader returns the production loader.
func NewWorkspaceLoader() *WorkspaceLoader { return &WorkspaceLoader{} }

// Load reads the applicable rules at baseRef inside workspacePath. The PR's
// changed files (baseRef...headRef) decide whether interface rules apply.
func (*WorkspaceLoader) Load(ctx context.Context, workspacePath, baseRef, headRef string) ([]domain.ReviewRuleCheck, error) {
	if err := ensureCommits(ctx, workspacePath, baseRef, headRef); err != nil {
		return nil, err
	}
	changed, err := changedPaths(ctx, workspacePath, baseRef, headRef)
	if err != nil {
		return nil, err
	}
	return Loader{Read: GitReader(workspacePath)}.Load(ctx, baseRef, changed)
}

// fetchTimeout bounds the one fetch a review may wait for.
const fetchTimeout = time.Minute

// ensureCommits fetches when a commit of the PR is not in the workspace yet. A
// commit made on the host, like the one that joins the last part of an issue,
// is unknown locally until then.
func ensureCommits(ctx context.Context, workspacePath string, refs ...string) error {
	missing := func() string {
		for _, ref := range refs {
			if ref != "" && process.CommandContext(ctx, "git", "-C", workspacePath, "cat-file", "-e", ref+"^{commit}").Run() != nil {
				return ref
			}
		}
		return ""
	}
	if missing() == "" {
		return nil
	}
	fetchCtx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	cmd := process.CommandContext(fetchCtx, "git", "-C", workspacePath, "fetch", "--all", "--no-tags", "--no-write-fetch-head", "--no-recurse-submodules")
	// Nobody is there to answer a credential prompt.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	process.ConfigureTreeCancellation(cmd)
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if ref := missing(); ref != "" {
		return fmt.Errorf("commit %s is not available in the review workspace (git fetch: %s)", ref, strings.TrimSpace(fmt.Sprint(err, " ", string(out))))
	}
	return nil
}

// changedPaths lists the files the PR changes relative to its merge base.
func changedPaths(ctx context.Context, workspacePath, baseRef, headRef string) ([]string, error) {
	if strings.TrimSpace(headRef) == "" {
		return nil, errors.New("pull request has no head commit")
	}
	cmd := process.CommandContext(ctx, "git", "-C", workspacePath, "diff", "--name-only", "-z", baseRef+"..."+headRef, "--")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git diff --name-only %s...%s: %w: %s", baseRef, headRef, err, strings.TrimSpace(stderr.String()))
	}
	var paths []string
	for _, p := range strings.Split(stdout.String(), "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}
