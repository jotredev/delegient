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
	"unicode"
	"unicode/utf8"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// envNamesFile is where a session workspace lists the variable names of the
// .env* files Delegient refused to copy or link. It never holds values.
const envNamesFile = ".delegient/env-names.txt"

// envNamesHeader is the first line of every names file Delegient writes; it
// is how a later run recognises its own earlier copy.
const envNamesHeader = "# Variable names only. Delegient never copies or links .env* files, and never writes their values."

// isEnvFileName reports whether a file name is a .env* file (.env, .env.local,
// .envrc, ...). The match is on the base name, in any folder, and ignores
// case: on a volume that does not tell cases apart (macOS and Windows by
// default) ".ENV" opens the same file as ".env", and the name asked for is
// the one a path keeps.
func isEnvFileName(name string) bool {
	const prefix = ".env"
	return len(name) >= len(prefix) && strings.EqualFold(name[:len(prefix)], prefix)
}

// envFilesUnder returns the project-relative paths of every .env* file at or
// below rel, a path that exists under projectPath. Symbolic links are
// followed, including links nested inside a folder, so a folder that would
// expose a .env* through a link is reported too. The link itself is returned
// for a nested link; a cycle is visited once. The .env* name counts for files
// and links to files only: a folder is walked whatever its name. An error means
// the folder could not be inspected, so the caller must not treat it as free of
// .env* files.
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
	viaEnv, chainErr := linkChainPassesThroughEnv(ctx, p)
	if chainErr != nil {
		return fmt.Errorf("inspect %s: %w", rel, chainErr)
	}
	resolved, err := filepath.EvalSymlinks(p)
	var info os.FileInfo
	if err == nil {
		info, err = os.Stat(resolved)
	}
	if err != nil {
		// A broken link is harmless unless it is, or passes through, a .env*
		// name, which stays blocked.
		if viaEnv || (named && errors.Is(err, fs.ErrNotExist)) {
			*found = append(*found, rel)
			return nil
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("inspect %s: %w", rel, err)
	}
	if !info.IsDir() {
		if named || viaEnv || isEnvFileName(filepath.Base(resolved)) {
			*found = append(*found, rel)
		}
		return nil
	}
	if visited[resolved] {
		return nil
	}
	visited[resolved] = true
	entries, err := os.ReadDir(resolved)
	if err != nil {
		return fmt.Errorf("inspect %s: %w", rel, err)
	}
	for _, entry := range entries {
		if err := collectEnvFiles(ctx, filepath.Join(p, entry.Name()), rel+"/"+entry.Name(), visited, found); err != nil {
			return err
		}
	}
	return nil
}

// maxLinkHops bounds how many links one path may chain; more is treated as a
// loop and refused.
const maxLinkHops = 40

// linkChainPassesThroughEnv follows p one link at a time and reports whether
// any target on the way is named .env*. Every hop is resolved from the real
// directory that holds the link, with the parent folders resolved first, never
// by cleaning a path that still contains links. A path that is not a link, or a
// link whose next hop does not exist, ends the chain without error.
func linkChainPassesThroughEnv(ctx context.Context, p string) (bool, error) {
	current := p
	for range maxLinkHops {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		budget := maxLinkHops
		physical, err := physicalPath(ctx, current, &budget)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return false, nil
			}
			return false, err
		}
		info, err := os.Lstat(physical)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return false, nil
			}
			return false, err
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			return false, nil
		}
		target, err := os.Readlink(physical)
		if err != nil {
			return false, err
		}
		if isEnvFileName(filepath.Base(target)) {
			return true, nil
		}
		if filepath.IsAbs(target) {
			current = target
		} else {
			// Not cleaned: ".." must be applied after the links before it.
			current = filepath.Dir(physical) + string(filepath.Separator) + target
		}
	}
	return false, errors.New("too many levels of symbolic links")
}

// physicalPath resolves every folder in front of the last element of an
// absolute path, one component at a time, so ".." always applies to the real
// parent. The last element is returned as is (it may itself be a link).
func physicalPath(ctx context.Context, p string, budget *int) (string, error) {
	sep := string(filepath.Separator)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		volume := filepath.VolumeName(p)
		parts := strings.FieldsFunc(p[len(volume):], func(r rune) bool { return r == filepath.Separator })
		current := volume + sep
		if len(parts) == 0 {
			return current, nil
		}
		restart := false
		for i, part := range parts[:len(parts)-1] {
			switch part {
			case ".":
				continue
			case "..":
				current = filepath.Dir(current)
				continue
			}
			next := filepath.Join(current, part)
			info, err := os.Lstat(next)
			if err != nil {
				return "", err
			}
			if info.Mode()&fs.ModeSymlink == 0 {
				current = next
				continue
			}
			*budget--
			if *budget < 0 {
				return "", errors.New("too many levels of symbolic links")
			}
			target, err := os.Readlink(next)
			if err != nil {
				return "", err
			}
			if !filepath.IsAbs(target) {
				target = current + sep + target
			}
			p = target + sep + strings.Join(parts[i+1:], sep)
			restart = true
			break
		}
		if restart {
			continue
		}
		switch last := parts[len(parts)-1]; last {
		case ".":
			return current, nil
		case "..":
			return filepath.Dir(current), nil
		default:
			return filepath.Join(current, last), nil
		}
	}
}

// envVariableNames reads the .env* file at rel under projectPath and returns
// its variable names only. A file whose real location is outside the project is
// never opened. It is a strict allow-list that fails closed: a file gives names only when every
// line, comments included, passes plainText and every
// line that is not blank or a comment is a one-line assignment
// ("NAME=value" or "export NAME=value") whose value is either unquoted and made
// only of safe characters (see singleLineValue), or wrapped in single or double
// quotes that open and close on that line. One line
// outside that shape (a multi-line value, a continuation, a heredoc, a stray
// token) gives errUndelimitableValue and no names at all, so a value can never
// be read as a name. Anything but a regular file is refused without being opened.
func envVariableNames(ctx context.Context, projectPath, rel string) ([]string, error) {
	f, err := openInProject(ctx, projectPath, rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var names []string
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
		// Checked before comments are skipped: what ends a line for another
		// reader can hide the start of a quoted value inside one.
		if !plainText(text) {
			return nil, errUndelimitableValue
		}
		line := strings.TrimSpace(text)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "export"); ok && rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
			line = strings.TrimLeft(rest, " \t")
		}
		name, value, ok := strings.Cut(line, "=")
		// An empty assignment of a name with lower case may really be a bare
		// base64 line ending in one "=", such as a 32-byte key.
		emptyMixedCase := strings.TrimSpace(value) == "" && name != strings.ToUpper(name)
		if !ok || !validEnvName(name) || !singleLineValue(value) || emptyMixedCase {
			return nil, errUndelimitableValue
		}
		names = append(names, name)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return names, nil
}

// plainText reports whether a line, already split at "\n" or "\r\n", is valid
// UTF-8 with no control character but the tab and no U+2028 or U+2029. Readers
// of .env files do not agree on the rest: python-dotenv, for one, ends a line at
// a lone "\r".
func plainText(line string) bool {
	return utf8.ValidString(line) && !strings.ContainsFunc(line, func(r rune) bool {
		return r != '\t' && (unicode.IsControl(r) || r == '\u2028' || r == '\u2029')
	})
}

// openInProject opens the regular file at rel under projectPath. Links are
// resolved first, because os.Root refuses every absolute link, including one
// that stays inside the project; the resolved path is then opened through the
// root, so a file outside it cannot be reached even if a link changes meanwhile.
func openInProject(ctx context.Context, projectPath, rel string) (*os.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	realProject, err := filepath.EvalSymlinks(projectPath)
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(projectPath, filepath.FromSlash(rel)))
	if err != nil {
		return nil, err
	}
	inside, err := pathInProject(ctx, realProject, resolved)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(realProject)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	info, err := root.Stat(inside)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return root.Open(inside)
}

// pathInProject returns resolved relative to the project folder. EvalSymlinks
// keeps the spelling a link used, so on a volume that ignores case a target
// inside the project can look outside it; the project folder is then searched
// for among the target's ancestors by identity. A target that is really outside
// keeps its ".." path, which os.Root refuses.
func pathInProject(ctx context.Context, realProject, resolved string) (string, error) {
	inside, err := filepath.Rel(realProject, resolved)
	if err == nil && filepath.IsLocal(inside) {
		return inside, nil
	}
	project, statErr := os.Stat(realProject)
	if statErr != nil {
		return "", statErr
	}
	for dir := filepath.Dir(resolved); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		info, statErr := os.Stat(dir)
		if statErr != nil {
			return "", statErr
		}
		if os.SameFile(project, info) {
			return filepath.Rel(dir, resolved)
		}
	}
	return inside, err
}

// errUndelimitableValue means a line is outside the strict shape
// envVariableNames accepts. The file is then listed with its header only:
// losing names beats leaking a value.
var errUndelimitableValue = errors.New("a line cannot be read safely as NAME=value")

// singleLineValue reports whether value is a complete one-line value. An
// unquoted value is checked against an allow-list of characters
// (letters, digits and _ . / : @ % + , = -) and may not start with "=", which
// is how a bare base64 line ("YWJjZA==") looks; anything else, including a space,
// a parenthesis, "$", a quote, a backtick, a backslash, "<", ";", "&", "|", a
// brace or "#", is refused. A quoted value must open and close its quote on
// the same line and may not hold a backslash; a double-quoted one may not hold
// "$" or a backtick either. Only
// a space or tab then "#" may follow the closing quote (a comment).
func singleLineValue(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return true
	}
	if q := value[0]; q == '"' || q == '\'' {
		// No escape is honoured when looking for the closing quote: a quoted
		// value with a backslash is refused below.
		end := strings.IndexByte(value[1:], q)
		if end < 0 {
			return false
		}
		inner := value[1 : 1+end]
		// In double quotes "$" starts expansions ($(..), ${..:-"..."}) that can
		// hide quotes and newlines, so neither it nor the backtick is accepted.
		// A backslash escapes the closing quote, in single quotes too
		// (python-dotenv), so it is refused in both.
		if strings.ContainsRune(inner, '\\') || (q == '"' && strings.ContainsAny(inner, "$`")) {
			return false
		}
		// A "#" glued to the closing quote belongs to the value, so only a
		// space or tab in front of it starts a comment.
		rest := value[1+end+1:]
		if rest == "" {
			return true
		}
		return (rest[0] == ' ' || rest[0] == '\t') && strings.HasPrefix(strings.TrimSpace(rest), "#")
	}
	if value[0] == '=' {
		return false
	}
	for _, r := range value {
		allowed := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("_./:@%+,=-", r)
		if !allowed {
			return false
		}
	}
	return true
}

func validEnvName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		letter := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		digit := r >= '0' && r <= '9'
		if !letter && (!digit || i == 0) {
			return false
		}
	}
	return true
}

// oneLine keeps a path on its header line: a line break in a name would leave a
// line that isEnvNamesListing does not recognise. The backslash is escaped too,
// so two different paths never share a header.
var oneLine = strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`)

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
	out.WriteString(envNamesHeader + "\n")
	for _, rel := range blocked {
		if err := ctx.Err(); err != nil {
			return err
		}
		names, err := envVariableNames(ctx, project.Path, rel)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			// An unreadable blocked path (broken link, folder, pipe, target
			// outside the project) stays blocked; the worker only sees its header.
			logger.Warn("cannot read names of a blocked .env* path; listing it without names", "path", rel)
			names = nil
		}
		fmt.Fprintf(&out, "\n# %s\n", oneLine.Replace(rel))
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
		own, ownErr := isEnvNamesListing(ctx, root)
		if ownErr != nil {
			return fmt.Errorf(".env names: %w", ownErr)
		}
		if !own {
			return fmt.Errorf(".env names: %s: %w (it is not a listing Delegient wrote); move it so the names file can be created", envNamesFile, errEnvNamesConflict)
		}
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

// isEnvNamesListing reports whether the file at envNamesFile is a listing
// Delegient wrote: its header on the first line, then only blank lines,
// "# <path>" headers and variable names.
func isEnvNamesListing(ctx context.Context, root *os.Root) (bool, error) {
	f, err := root.Open(envNamesFile)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	first := true
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		line := scanner.Text()
		if first {
			if line != envNamesHeader {
				return false, nil
			}
			first = false
			continue
		}
		if line != "" && !strings.HasPrefix(line, "# ") && !validEnvName(line) {
			return false, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return false, err
	}
	return !first, nil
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
