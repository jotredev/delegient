package sessionmanager

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// envNamesFile is where a session workspace lists the variable names of the
// .env* files Delegient refused to copy or link. It never holds values.
const envNamesFile = ".delegient/env-names.txt"

// isEnvFileName reports whether a file name is a .env* file (.env, .env.local,
// .envrc, ...). The match is on the base name, in any folder.
func isEnvFileName(name string) bool {
	return strings.HasPrefix(name, ".env")
}

// envFilesUnder returns the project-relative paths of every .env* file at or
// below rel, a path that exists under projectPath. Symbolic links are
// followed, including links nested inside a folder, so a folder that would
// expose a .env* through a link is reported too. The link itself is returned
// for a nested link; a cycle is visited once. An error means the folder could
// not be inspected, so the caller must not treat it as free of .env* files.
func envFilesUnder(ctx context.Context, projectPath, rel string) ([]string, error) {
	var found []string
	err := collectEnvFiles(ctx, filepath.Join(projectPath, rel), filepath.ToSlash(rel), map[string]bool{}, &found)
	return found, err
}

func collectEnvFiles(ctx context.Context, p, rel string, visited map[string]bool, found *[]string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	named := isEnvFileName(filepath.Base(p))
	// EvalSymlinks hides the names a chain of links passes through, so each
	// hop is checked: local.conf -> .env.local -> secrets/local.conf is blocked.
	viaEnv, chainErr := linkChainPassesThroughEnv(p)
	if chainErr != nil {
		return fmt.Errorf("inspect %s: %w", rel, chainErr)
	}
	if viaEnv {
		*found = append(*found, rel)
		return nil
	}
	resolved, err := filepath.EvalSymlinks(p)
	if err == nil {
		var info os.FileInfo
		if info, err = os.Stat(resolved); err == nil {
			if named || (!info.IsDir() && isEnvFileName(filepath.Base(resolved))) {
				*found = append(*found, rel)
				return nil
			}
			if !info.IsDir() || visited[resolved] {
				return nil
			}
			visited[resolved] = true
			entries, readErr := os.ReadDir(resolved)
			if readErr != nil {
				return fmt.Errorf("inspect %s: %w", rel, readErr)
			}
			for _, entry := range entries {
				if err := collectEnvFiles(ctx, filepath.Join(p, entry.Name()), rel+"/"+entry.Name(), visited, found); err != nil {
					return err
				}
			}
			return nil
		}
	}
	// A broken link is harmless unless it is named .env*, which stays blocked.
	if errors.Is(err, fs.ErrNotExist) {
		if named {
			*found = append(*found, rel)
		}
		return nil
	}
	return fmt.Errorf("inspect %s: %w", rel, err)
}

// maxLinkHops bounds how many links one path may chain; more is treated as a
// loop and refused.
const maxLinkHops = 40

// linkChainPassesThroughEnv follows p one link at a time and reports whether
// any target on the way is named .env*. A path that is not a link, or a link
// whose next hop does not exist, ends the chain without error.
func linkChainPassesThroughEnv(p string) (bool, error) {
	current := p
	for range maxLinkHops {
		info, err := os.Lstat(current)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return false, nil
			}
			return false, err
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			return false, nil
		}
		target, err := os.Readlink(current)
		if err != nil {
			return false, err
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(current), target)
		}
		if isEnvFileName(filepath.Base(target)) {
			return true, nil
		}
		current = target
	}
	return false, errors.New("too many levels of symbolic links")
}

// envVariableNames reads a .env* file and returns its variable names only.
// It accepts KEY=value and export KEY=value lines; comments, blank lines, lines
// without "=" and the lines of a multi-line quoted value are skipped so no
// value can leak. A value whose end cannot be found safely (see
// errUndelimitableValue) makes it return no names at all. Anything but a regular file is refused without being opened.
func envVariableNames(ctx context.Context, p string) ([]string, error) {
	info, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var names []string
	// open is the multi-line value still open; its lines hold values only, so
	// they are skipped until it closes.
	var open valueState
	continued := false
	first := true
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		text := scanner.Text()
		if first {
			text = strings.TrimPrefix(text, "\ufeff")
			first = false
		}
		line := strings.TrimSpace(text)
		if open.quote != 0 {
			if closesQuote(line, open.quote, open.escapes) {
				open = valueState{}
			}
			continue
		}
		if continued {
			// The previous line ended with a backslash: this is its value.
			continued = endsWithBackslash(line)
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "export"); ok && rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
			line = strings.TrimSpace(rest)
		}
		// A line without "=" is a stray value (a raw token), never a name.
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		// An open value is tracked even when the name is rejected, so the
		// rest of a multi-line value is never read as names.
		value = strings.TrimSpace(value)
		if undelimitableValue(value) {
			return nil, errUndelimitableValue
		}
		open = openValue(value)
		continued = open.quote == 0 && endsWithBackslash(value)
		if name = strings.TrimSpace(name); validEnvName(name) {
			names = append(names, name)
		}
	}
	return names, scanner.Err()
}

// errUndelimitableValue means a value uses shell syntax whose end cannot be
// found safely line by line ($'..', $"..", $(..), (..), heredocs). The file is
// then listed with its header only: losing names beats leaking a value.
var errUndelimitableValue = errors.New("a value cannot be delimited safely")

func undelimitableValue(value string) bool {
	return strings.HasPrefix(value, "$'") || strings.HasPrefix(value, "$\"") ||
		strings.HasPrefix(value, "$(") || strings.HasPrefix(value, "(") ||
		strings.Contains(value, "<<")
}

// valueState describes a multi-line value that a line leaves open: a quote
// (single, double or backtick) not closed on the same line.
type valueState struct {
	quote   byte
	escapes bool
}

// openValue reports what the value of one assignment leaves open.
func openValue(value string) valueState {
	if value == "" {
		return valueState{}
	}
	switch value[0] {
	case '"':
		if !closesQuote(value[1:], '"', true) {
			return valueState{quote: '"', escapes: true}
		}
	case '\'':
		if !closesQuote(value[1:], '\'', false) {
			return valueState{quote: '\''}
		}
	case '`':
		if !closesQuote(value[1:], '`', false) {
			return valueState{quote: '`'}
		}
	}
	return valueState{}
}

// closesQuote reports whether text holds the closing quote q, skipping a
// backslash-escaped character when escapes is set.
func closesQuote(text string, q byte, escapes bool) bool {
	for i := 0; i < len(text); i++ {
		if text[i] == '\\' && escapes {
			i++
			continue
		}
		if text[i] == q {
			return true
		}
	}
	return false
}

// endsWithBackslash reports whether a line ends in an odd run of backslashes,
// which continues the value on the next line.
func endsWithBackslash(line string) bool {
	n := 0
	for i := len(line) - 1; i >= 0 && line[i] == '\\'; i-- {
		n++
	}
	return n%2 == 1
}

func validEnvName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		letter := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		digit := r >= '0' && r <= '9'
		if !letter && (!digit || i == 0) && (i == 0 || (r != '.' && r != '-')) {
			return false
		}
	}
	return true
}

// writeEnvNames gives the worker the variable names of the blocked .env*
// files, never their values, in .delegient/env-names.txt. The file is kept out
// of Git and only created when something was blocked. It is published inside
// the workspace root without following, truncating or deleting anything the
// branch keeps at the target, so a link planted by the branch cannot redirect
// it and a tracked file is never lost.
func writeEnvNames(ctx context.Context, project domain.ProjectRecord, workspacePath string, workspace ports.Workspace, blocked []string, logger *slog.Logger) error {
	blocked = uniqueSorted(blocked)
	if len(blocked) == 0 {
		return nil
	}
	if workspace == nil {
		return errors.New(".env names: workspace file protection is unavailable")
	}
	if logger == nil {
		logger = slog.Default()
	}
	var out strings.Builder
	out.WriteString("# Variable names only. Delegient never copies or links .env* files, and never writes their values.\n")
	for _, rel := range blocked {
		if err := ctx.Err(); err != nil {
			return err
		}
		names, err := envVariableNames(ctx, filepath.Join(project.Path, filepath.FromSlash(rel)))
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			// An unreadable blocked path (broken link, folder, pipe) stays
			// blocked; the worker only sees its header.
			logger.Warn("cannot read names of a blocked .env* path; listing it without names", "path", rel)
			names = nil
		}
		fmt.Fprintf(&out, "\n# %s\n", rel)
		for _, name := range names {
			out.WriteString(name + "\n")
		}
	}
	info := ports.WorkspaceInfo{ProjectID: domain.ProjectID(project.ID), Path: workspacePath}
	if err := workspace.AddExclude(ctx, info, "/"+envNamesFile); err != nil {
		return fmt.Errorf(".env names: keep the file out of Git: %w", err)
	}
	root, err := os.OpenRoot(workspacePath)
	if err != nil {
		return fmt.Errorf(".env names: %w", err)
	}
	defer func() { _ = root.Close() }()
	// Git refuses to look through a link, so the folder is checked first.
	if err := prepareEnvNamesFolder(ctx, root); err != nil {
		return err
	}
	// A rule in the branch's .gitignore can re-include the file.
	ignored, err := worktreeIncludeGit(ctx, workspacePath, []byte(envNamesFile+"\x00"), "check-ignore", "-z", "--stdin")
	if err != nil {
		return fmt.Errorf(".env names: %w", err)
	}
	if !strings.Contains(string(ignored), envNamesFile) {
		return fmt.Errorf(".env names: the session does not ignore %s; remove the rule that re-includes it, then try again", envNamesFile)
	}
	return publishEnvNames(ctx, root, out.String())
}

// errEnvNamesConflict is returned when the branch already has something of its
// own where the names file or its folder must go. It is never removed.
var errEnvNamesConflict = errors.New("the path is already used by the branch")

// prepareEnvNamesFolder makes .delegient a real folder inside root. A file or
// link the branch keeps there is left alone and reported as a conflict.
func prepareEnvNamesFolder(ctx context.Context, root *os.Root) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := path.Dir(envNamesFile)
	info, err := root.Lstat(dir)
	switch {
	case err == nil && !info.IsDir():
		return fmt.Errorf(".env names: %s: %w; move it so the names file can be created", dir, errEnvNamesConflict)
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf(".env names: %w", err)
	}
	if err := root.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf(".env names: %w", err)
	}
	return nil
}

// publishEnvNames creates .delegient/env-names.txt inside root, exclusively. An
// earlier regular copy of this file (an ignored, untracked leftover from a
// previous provisioning) is replaced; a link or anything else the branch put
// there is a conflict and is never touched.
func publishEnvNames(ctx context.Context, root *os.Root, content string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := root.Lstat(envNamesFile)
	switch {
	case err == nil && info.Mode().IsRegular():
		if err := root.Remove(envNamesFile); err != nil {
			return fmt.Errorf(".env names: %w", err)
		}
	case err == nil:
		return fmt.Errorf(".env names: %s: %w; move it so the names file can be created", envNamesFile, errEnvNamesConflict)
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf(".env names: %w", err)
	}
	f, err := root.OpenFile(envNamesFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf(".env names: %w", err)
	}
	if _, err := f.WriteString(content); err != nil {
		_ = f.Close()
		return fmt.Errorf(".env names: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf(".env names: %w", err)
	}
	return nil
}

func uniqueSorted(items []string) []string {
	seen := make(map[string]bool, len(items))
	var out []string
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	sort.Strings(out)
	return out
}

func warnEnvBlocked(logger *slog.Logger, via, blockedPath string) {
	if logger == nil {
		logger = slog.Default()
	}
	logger.Warn("not sharing .env* file with the worker; it only gets variable names", "via", via, "path", blockedPath)
}
