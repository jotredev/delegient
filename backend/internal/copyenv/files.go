package copyenv

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// envFiles are the development .env files, lowest precedence first (Next.js
// order; Vite ranks .env.development above .env.local).
var envFiles = []string{".env", ".env.development", ".env.local", ".env.development.local"}

// Reasons a .env file is left out.
const (
	ReasonNotFile = "not_a_file"
	ReasonTooBig  = "too_large"
	ReasonOutside = "outside_project"
	ReasonUnread  = "unreadable"
)

// Problem is a .env file that was skipped.
type Problem struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

const (
	maxFileSize = 1 << 20
	maxDepth    = 4
	maxDirs     = 5000
)

var skippedDirs = map[string]bool{
	"node_modules": true, "vendor": true, "dist": true, "build": true, "out": true,
	"target": true, "venv": true, "__pycache__": true, "coverage": true,
}

// envPaths returns the slash paths, relative to root, of the development .env
// files in root and its subfolders. Hidden folders, dependency and build
// output and linked folders are not entered.
func envPaths(ctx context.Context, root string) []string {
	var found []string
	dirs := 0
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return fs.SkipAll
		}
		if err != nil {
			return nil //nolint:nilerr // an unreadable folder is passed over, not a failure
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil //nolint:nilerr // a path outside root is passed over
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "." {
				return nil
			}
			dirs++
			if dirs > maxDirs || strings.HasPrefix(d.Name(), ".") || skippedDirs[d.Name()] || strings.Count(rel, "/") >= maxDepth {
				return fs.SkipDir
			}
			return nil
		}
		for _, name := range envFiles {
			if d.Name() == name {
				found = append(found, rel)
			}
		}
		return nil
	})
	sort.Strings(found)
	return found
}

// readEnvFile reads rel under root without ever blocking: a .env may be a named
// pipe (1Password) or a link somewhere else, and only a regular file inside
// root is read.
func readEnvFile(ctx context.Context, root, rel string) (data, reason string) {
	if ctx.Err() != nil {
		return "", ReasonUnread
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", ReasonUnread
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return "", ReasonUnread
	}
	inside, err := filepath.Rel(realRoot, resolved)
	if err != nil || !filepath.IsLocal(inside) {
		return "", ReasonOutside
	}
	dir, err := os.OpenRoot(realRoot)
	if err != nil {
		return "", ReasonUnread
	}
	defer func() { _ = dir.Close() }()
	info, err := dir.Stat(inside)
	if err != nil {
		return "", ReasonUnread
	}
	if !info.Mode().IsRegular() {
		return "", ReasonNotFile
	}
	file, err := dir.OpenFile(inside, os.O_RDONLY|openNonBlocking, 0)
	if err != nil {
		return "", ReasonUnread
	}
	defer func() { _ = file.Close() }()
	if info, err = file.Stat(); err != nil || !info.Mode().IsRegular() {
		return "", ReasonNotFile
	}
	raw, err := io.ReadAll(io.LimitReader(contextReader{ctx, file}, maxFileSize+1))
	if err != nil {
		return "", ReasonUnread
	}
	if len(raw) > maxFileSize {
		return "", ReasonTooBig
	}
	text := string(raw)
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return "", ReasonUnread
	}
	return text, ""
}

// contextReader stops a read once the request is gone.
type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// folder is the merged assignments of one folder's .env files.
type folder struct {
	dir    string
	values map[string]value
}

// load reads the main folder's .env files. Where the copy has its own file at
// the same path, the copy's is read instead.
func load(ctx context.Context, mainRoot, copyRoot string) ([]folder, []Problem) {
	source := map[string]string{}
	for _, rel := range envPaths(ctx, mainRoot) {
		source[rel] = mainRoot
	}
	if copyRoot != "" {
		for _, rel := range envPaths(ctx, copyRoot) {
			source[rel] = copyRoot
		}
	}
	byDir := map[string]map[string]string{}
	for rel, root := range source {
		dir, name := "", rel
		if i := strings.LastIndexByte(rel, '/'); i >= 0 {
			dir, name = rel[:i], rel[i+1:]
		}
		if byDir[dir] == nil {
			byDir[dir] = map[string]string{}
		}
		byDir[dir][name] = root
	}
	dirs := make([]string, 0, len(byDir))
	for dir := range byDir {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	folders := make([]folder, 0, len(dirs))
	var problems []Problem
	for _, dir := range dirs {
		merged := map[string]value{}
		for _, name := range envFiles {
			root, ok := byDir[dir][name]
			if !ok {
				continue
			}
			rel := name
			if dir != "" {
				rel = dir + "/" + name
			}
			data, reason := readEnvFile(ctx, root, rel)
			if reason != "" {
				problems = append(problems, Problem{Path: rel, Reason: reason})
				continue
			}
			for key, v := range parseDotenv(data) {
				v.file = rel
				merged[key] = v
			}
		}
		folders = append(folders, folder{dir: dir, values: merged})
	}
	return folders, problems
}
