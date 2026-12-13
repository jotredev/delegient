// Package statemigrate updates absolute paths persisted before the Delegient
// state directory rename.
package statemigrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LegacyPathsMigrationMarker is the file, under the data directory, whose
// presence records that the legacy path rewrite already ran.
const LegacyPathsMigrationMarker = ".legacy-paths-migrated-v1"

// stateJSONFiles is the complete allowlist of app-owned JSON state files
// whose values can contain absolute paths. app-state.json records the bundle's
// absolute appPath; update-settings.json contains only update preferences.
var stateJSONFiles = []string{"app-state.json"}

// MigrateLegacyPathsOnce rewrites old state paths and writes a persistent
// marker only after SQLite and every selected state file have been processed.
func MigrateLegacyPathsOnce(ctx context.Context, db *sql.DB, dataDir string, stateRoots []string, oldRoot, newRoot string) error {
	marker := filepath.Join(dataDir, LegacyPathsMigrationMarker)
	if _, err := os.Stat(marker); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect legacy path migration marker: %w", err)
	}

	dbHasPaths, err := databaseHasLegacyPaths(ctx, db, oldRoot)
	if err != nil {
		return err
	}
	stateHasPaths, err := stateFilesHaveLegacyPaths(stateRoots, oldRoot)
	if err != nil {
		return err
	}
	if dbHasPaths {
		if err := RewriteDatabasePaths(ctx, db, oldRoot, newRoot); err != nil {
			return err
		}
	}
	worktreePaths, err := persistedWorktreePaths(ctx, db)
	if err != nil {
		return err
	}
	gitHasPaths, err := worktreeGitMetadataHasLegacyPaths(worktreePaths, oldRoot)
	if err != nil {
		return err
	}
	if stateHasPaths {
		for _, root := range stateRoots {
			if err := RewriteStateFiles(root, oldRoot, newRoot); err != nil {
				return err
			}
		}
	}
	if gitHasPaths {
		if err := rewriteWorktreeGitMetadata(worktreePaths, oldRoot, newRoot); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("create state path migration marker directory: %w", err)
	}
	tmp, err := os.CreateTemp(dataDir, ".legacy-paths-migrated-*")
	if err != nil {
		return fmt.Errorf("create state path migration marker: %w", err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.WriteString("v1\n"); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write state path migration marker: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close state path migration marker: %w", err)
	}
	if err := os.Rename(tmpName, marker); err != nil {
		return fmt.Errorf("install state path migration marker: %w", err)
	}
	return nil
}

func databaseHasLegacyPaths(ctx context.Context, db *sql.DB, oldRoot string) (bool, error) {
	oldPrefix := filepath.Clean(oldRoot) + string(os.PathSeparator)
	tables, err := listRewritableTables(ctx, db)
	if err != nil {
		return false, fmt.Errorf("list SQLite tables for path detection: %w", err)
	}
	for _, table := range tables {
		columns, err := listTableColumns(ctx, db, table)
		if err != nil {
			return false, err
		}
		for _, column := range columns {
			if !isTextAffinity(column.dataType) {
				continue
			}
			var exists int
			query := `SELECT EXISTS(SELECT 1 FROM ` + quoteIdentifier(table) + ` WHERE instr(` + quoteIdentifier(column.name) + `, ?) > 0)`
			if err := db.QueryRowContext(ctx, query, oldPrefix).Scan(&exists); err != nil {
				return false, err
			}
			if exists != 0 {
				return true, nil
			}
		}
	}
	return false, nil
}

func persistedWorktreePaths(ctx context.Context, db *sql.DB) ([]string, error) {
	var paths []string
	for _, query := range []string{
		`SELECT workspace_path FROM sessions WHERE workspace_path <> ''`,
		`SELECT worktree_path FROM session_worktrees WHERE worktree_path <> ''`,
	} {
		found, err := queryPaths(ctx, db, query)
		if err != nil {
			return nil, err
		}
		paths = append(paths, found...)
	}
	return paths, nil
}

// queryPaths reads one string column; a table or column the current schema
// does not have yields no paths.
func queryPaths(ctx context.Context, db *sql.DB, query string) ([]string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such table") || strings.Contains(strings.ToLower(err.Error()), "no such column") {
			return nil, nil
		}
		return nil, fmt.Errorf("list persisted worktree paths: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var paths []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return paths, rows.Close()
}

func stateFilesHaveLegacyPaths(roots []string, oldRoot string) (bool, error) {
	needle := filepath.Clean(oldRoot) + string(os.PathSeparator)
	for _, root := range roots {
		for _, name := range stateJSONFiles {
			contents, err := os.ReadFile(filepath.Join(root, name))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return false, err
			}
			if strings.Contains(string(contents), needle) {
				return true, nil
			}
		}
	}
	return false, nil
}

func worktreeGitMetadataHasLegacyPaths(worktreePaths []string, oldRoot string) (bool, error) {
	needle := filepath.Clean(oldRoot) + string(os.PathSeparator)
	for _, path := range worktreePaths {
		gitdirFile, err := projectGitdirFile(path)
		if err == nil && gitdirFile == "" {
			continue
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		contents, err := os.ReadFile(gitdirFile)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if strings.Contains(string(contents), needle) {
			return true, nil
		}
	}
	return false, nil
}

func rewriteWorktreeGitMetadata(worktreePaths []string, oldRoot, newRoot string) error {
	for _, path := range worktreePaths {
		gitdirFile, err := projectGitdirFile(path)
		if err == nil && gitdirFile == "" {
			continue
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := rewriteGitMetadataFile(gitdirFile, oldRoot, newRoot); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func projectGitdirFile(worktreePath string) (string, error) {
	gitFile := filepath.Join(worktreePath, ".git")
	info, err := os.Stat(gitFile)
	if errors.Is(err, os.ErrNotExist) || (err == nil && info.IsDir()) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	contents, err := os.ReadFile(gitFile)
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(string(contents))
	gitDir, ok := strings.CutPrefix(line, "gitdir: ")
	if !ok {
		return "", nil
	}
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(worktreePath, gitDir)
	}
	gitDir = filepath.Clean(gitDir)
	parts := strings.Split(gitDir, string(os.PathSeparator))
	valid := false
	for i := 0; i+2 < len(parts); i++ {
		if parts[i] == ".git" && parts[i+1] == "worktrees" && parts[i+2] != "" {
			valid = true
		}
	}
	if !valid {
		return "", nil
	}
	return filepath.Join(gitDir, "gitdir"), nil
}

// RewriteDatabasePaths updates absolute paths stored in SQLite text columns.
// It inspects the current schema, so the rewrite remains compatible with older
// database versions and does not require a schema migration.
func RewriteDatabasePaths(ctx context.Context, db *sql.DB, oldRoot, newRoot string) error {
	oldRoot, newRoot = filepath.Clean(oldRoot), filepath.Clean(newRoot)
	oldPrefix := oldRoot + string(os.PathSeparator)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin state path rewrite: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	tables, err := listRewritableTables(ctx, tx)
	if err != nil {
		return fmt.Errorf("list SQLite tables for path rewrite: %w", err)
	}
	for _, table := range tables {
		columns, err := listTableColumns(ctx, tx, table)
		if err != nil {
			return fmt.Errorf("inspect SQLite table %q: %w", table, err)
		}
		for _, column := range columns {
			if !isTextAffinity(column.dataType) {
				continue
			}
			name := quoteIdentifier(column.name)
			// Identifiers come from sqlite_master and are quoted; the values are bound parameters.
			query := `UPDATE ` + quoteIdentifier(table) + ` SET ` + name + ` = replace(` + name + `, ?, ?) WHERE instr(` + name + `, ?) > 0` //nolint:gosec // G202: see the comment above.
			if _, err := tx.ExecContext(ctx, query, oldPrefix, newRoot+string(os.PathSeparator), oldPrefix); err != nil {
				return fmt.Errorf("rewrite SQLite paths in %s.%s: %w", table, column.name, err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit state path rewrite: %w", err)
	}
	return nil
}

// RewriteStateFiles updates only the known app-owned JSON files under root.
func RewriteStateFiles(root, oldRoot, newRoot string) error {
	root, oldRoot, newRoot = filepath.Clean(root), filepath.Clean(oldRoot), filepath.Clean(newRoot)
	for _, name := range stateJSONFiles {
		path := filepath.Join(root, name)
		if err := rewriteJSONFile(path, oldRoot, newRoot); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func rewriteGitMetadataFile(path, oldRoot, newRoot string) error {
	metadata, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read git worktree metadata %q: %w", path, err)
	}
	fixed := rewritePrefix(string(metadata), oldRoot, newRoot)
	if fixed != string(metadata) {
		if err := atomicWrite(path, []byte(fixed)); err != nil {
			return fmt.Errorf("rewrite git worktree metadata %q: %w", path, err)
		}
	}
	return nil
}

func rewriteJSONFile(path, oldRoot, newRoot string) error {
	contents, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read state JSON %q: %w", path, err)
	}
	if !strings.Contains(string(contents), oldRoot+string(os.PathSeparator)) {
		return nil
	}
	var value any
	if err := json.Unmarshal(contents, &value); err != nil {
		return fmt.Errorf("decode state JSON %q for path rewrite: %w", path, err)
	}
	changed := rewriteJSONValue(&value, oldRoot, newRoot)
	if !changed {
		return nil
	}
	updated, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state JSON %q after path rewrite: %w", path, err)
	}
	updated = append(updated, '\n')
	if err := atomicWrite(path, updated); err != nil {
		return fmt.Errorf("write migrated state JSON %q: %w", path, err)
	}
	return nil
}

func rewriteJSONValue(value *any, oldRoot, newRoot string) bool {
	switch item := (*value).(type) {
	case string:
		updated := rewritePrefix(item, oldRoot, newRoot)
		if updated != item {
			*value = updated
			return true
		}
	case []any:
		changed := false
		for i := range item {
			changed = rewriteJSONValue(&item[i], oldRoot, newRoot) || changed
		}
		return changed
	case map[string]any:
		changed := false
		for key := range item {
			child := item[key]
			if rewriteJSONValue(&child, oldRoot, newRoot) {
				item[key] = child
				changed = true
			}
		}
		return changed
	}
	return false
}

func rewritePrefix(value, oldRoot, newRoot string) string {
	oldPrefix := oldRoot + string(os.PathSeparator)
	if strings.HasPrefix(value, oldPrefix) {
		return newRoot + value[len(oldRoot):]
	}
	return value
}

// queryer is satisfied by both *sql.DB and *sql.Tx.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type columnInfo struct{ name, dataType string }

// listRewritableTables returns the names of the ordinary (non-virtual) tables.
func listRewritableTables(ctx context.Context, q queryer) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT name, sql FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND sql IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var tables []string
	for rows.Next() {
		var name, ddl string
		if err := rows.Scan(&name, &ddl); err != nil {
			return nil, err
		}
		if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(ddl)), "CREATE VIRTUAL TABLE") {
			tables = append(tables, name)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return tables, rows.Close()
}

// listTableColumns returns every column of table with its declared type.
func listTableColumns(ctx context.Context, q queryer, table string) ([]columnInfo, error) {
	rows, err := q.QueryContext(ctx, `PRAGMA table_info(`+quoteIdentifier(table)+`)`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var columns []columnInfo
	for rows.Next() {
		var cid, notNull, primaryKey int
		var column columnInfo
		var defaultValue any
		if err := rows.Scan(&cid, &column.name, &column.dataType, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, err
		}
		columns = append(columns, column)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return columns, rows.Close()
}

func isTextAffinity(dataType string) bool {
	dataType = strings.ToUpper(dataType)
	return strings.Contains(dataType, "CHAR") || strings.Contains(dataType, "TEXT") || strings.Contains(dataType, "CLOB")
}

func quoteIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

func atomicWrite(path string, contents []byte) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".delegient-migration-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err := tmp.Chmod(info.Mode().Perm()); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(contents); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
