package claudecode

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

var _ ports.AgentHistoryRemover = (*Plugin)(nil)

// Claude Code truncates a longer folder name and appends a hash of the path.
const maxHistoryFolderName = 200

// historyFolderName is the folder below <config>/projects where Claude Code
// keeps the conversations started in dir: every character that is not an ASCII
// letter or digit becomes a dash, one per UTF-16 unit.
func historyFolderName(dir string) string {
	var name strings.Builder
	for _, r := range dir {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			name.WriteRune(r)
		case r > 0xFFFF:
			name.WriteString("--")
		default:
			name.WriteByte('-')
		}
	}
	return name.String()
}

// RemoveHistories implements ports.AgentHistoryRemover. Several paths share one
// folder name, so a conversation is removed only when it records one of
// workDirs as where it started. It follows no link and leaves everything else
// in the folder, Claude Code's memory included.
func (p *Plugin) RemoveHistories(configDirs, workDirs []string, remove bool) ([]string, error) {
	var kept []string
	var failures []error
	for _, workDir := range workDirs {
		forms := []string{filepath.Clean(workDir), resolvedPath(workDir)}
		var names []string
		for _, form := range forms {
			if name := historyFolderName(form); !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		for _, config := range configDirs {
			projects := filepath.Join(config, "projects")
			for _, name := range names {
				if len(name) > maxHistoryFolderName {
					if _, err := os.Stat(projects); err == nil {
						kept = append(kept, workDir)
					}
					continue
				}
				left, err := removeHistoryFolder(filepath.Join(projects, name), forms, remove)
				kept = append(kept, left...)
				failures = append(failures, err)
			}
		}
	}
	slices.Sort(kept)
	return slices.Compact(kept), errors.Join(failures...)
}

func removeHistoryFolder(folder string, workDirs []string, remove bool) ([]string, error) {
	info, err := os.Lstat(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claude-code: read history: %w", err)
	}
	if !info.IsDir() {
		return []string{folder}, nil
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, fmt.Errorf("claude-code: read history: %w", err)
	}
	var kept []string
	for _, entry := range entries {
		id, isTranscript := strings.CutSuffix(entry.Name(), ".jsonl")
		if !isTranscript {
			continue
		}
		file := filepath.Join(folder, entry.Name())
		if !entry.Type().IsRegular() || !slices.Contains(workDirs, startedIn(file)) {
			kept = append(kept, file)
			continue
		}
		if !remove {
			continue
		}
		// The conversation's subagents and tool results sit beside it. The
		// transcript goes last, so a retry can still verify them.
		beside := filepath.Join(folder, id)
		if info, err := os.Lstat(beside); err == nil && info.IsDir() {
			if err := os.RemoveAll(beside); err != nil {
				return kept, fmt.Errorf("claude-code: remove history: %w", err)
			}
		}
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return kept, fmt.Errorf("claude-code: remove history: %w", err)
		}
	}
	if remove {
		_ = os.Remove(folder) // only succeeds once it is empty
	}
	return kept, nil
}

// startedIn is the first working directory a transcript records, empty when it
// records none or cannot be read.
func startedIn(file string) string {
	f, err := os.Open(file) //nolint:gosec // a regular file listed in the history folder
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadBytes('\n')
		var entry struct {
			Cwd string `json:"cwd"`
		}
		if json.Unmarshal(line, &entry) == nil && entry.Cwd != "" {
			return filepath.Clean(entry.Cwd)
		}
		if err != nil {
			return ""
		}
	}
}

// resolvedPath is path with links resolved, as Claude Code records it, also
// when the directory itself is already gone.
func resolvedPath(path string) string {
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(resolvedPath(parent), filepath.Base(path))
}
