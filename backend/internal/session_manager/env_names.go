package sessionmanager

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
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
// for a nested link; a cycle is visited once.
func envFilesUnder(projectPath, rel string) []string {
	var found []string
	collectEnvFiles(filepath.Join(projectPath, rel), filepath.ToSlash(rel), map[string]bool{}, &found)
	return found
}

func collectEnvFiles(path, rel string, visited map[string]bool, found *[]string) {
	named := isEnvFileName(filepath.Base(path))
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		// A broken link named .env* is still blocked.
		if named {
			*found = append(*found, rel)
		}
		return
	}
	info, err := os.Stat(resolved)
	if err != nil {
		if named {
			*found = append(*found, rel)
		}
		return
	}
	if named || (!info.IsDir() && isEnvFileName(filepath.Base(resolved))) {
		*found = append(*found, rel)
		return
	}
	if !info.IsDir() || visited[resolved] {
		return
	}
	visited[resolved] = true
	entries, err := os.ReadDir(resolved)
	if err != nil {
		return
	}
	for _, entry := range entries {
		collectEnvFiles(filepath.Join(path, entry.Name()), rel+"/"+entry.Name(), visited, found)
	}
}

// envVariableNames reads a .env* file and returns its variable names only.
// It accepts KEY=value, export KEY=value, comments and blank lines; any line
// that does not start with a valid name is dropped so no value can leak.
func envVariableNames(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var names []string
	// quote is the quote of a multi-line value still open; its lines hold
	// values only, so they are skipped until the closing quote.
	var quote byte
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if quote != 0 {
			if closesQuote(line, quote) {
				quote = 0
			}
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
		name = strings.TrimSpace(name)
		if !ok || !validEnvName(name) {
			continue
		}
		names = append(names, name)
		value = strings.TrimSpace(value)
		if value != "" && strings.ContainsRune("\"'`", rune(value[0])) && !closesQuote(value[1:], value[0]) {
			quote = value[0]
		}
	}
	return names, scanner.Err()
}

// closesQuote reports whether text holds the unescaped closing quote q.
func closesQuote(text string, q byte) bool {
	for i := 0; i < len(text); i++ {
		if text[i] == '\\' && q == '"' {
			i++
			continue
		}
		if text[i] == q {
			return true
		}
	}
	return false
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
// of Git and only created when something was blocked.
func writeEnvNames(ctx context.Context, project domain.ProjectRecord, workspacePath string, workspace ports.Workspace, blocked []string, logger *slog.Logger) error {
	blocked = uniqueSorted(blocked)
	if len(blocked) == 0 {
		return nil
	}
	if workspace == nil {
		return errors.New(".env names: workspace file protection is unavailable")
	}
	var out strings.Builder
	out.WriteString("# Variable names only. Delegient never copies or links .env* files, and never writes their values.\n")
	for _, rel := range blocked {
		names, err := envVariableNames(filepath.Join(project.Path, filepath.FromSlash(rel)))
		if err != nil {
			// An unreadable blocked path (broken link, folder) stays blocked;
			// the worker only sees its header.
			if logger == nil {
				logger = slog.Default()
			}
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
	target := filepath.Join(workspacePath, filepath.FromSlash(envNamesFile))
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return fmt.Errorf(".env names: %w", err)
	}
	if err := os.WriteFile(target, []byte(out.String()), 0o600); err != nil {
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

func warnEnvBlocked(logger *slog.Logger, via, path string) {
	if logger == nil {
		logger = slog.Default()
	}
	logger.Warn("not sharing .env* file with the worker; it only gets variable names", "via", via, "path", path)
}
