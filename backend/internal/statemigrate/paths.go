// Package statemigrate updates absolute paths persisted before the Delegient
// state directory rename.
package statemigrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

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

	rows, err := tx.QueryContext(ctx, `SELECT name, sql FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND sql IS NOT NULL`)
	if err != nil {
		return fmt.Errorf("list SQLite tables for path rewrite: %w", err)
	}
	type tableInfo struct{ name, ddl string }
	var tables []tableInfo
	for rows.Next() {
		var table tableInfo
		if err := rows.Scan(&table.name, &table.ddl); err != nil {
			_ = rows.Close()
			return fmt.Errorf("read SQLite table for path rewrite: %w", err)
		}
		if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(table.ddl)), "CREATE VIRTUAL TABLE") {
			tables = append(tables, table)
		}
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close SQLite table list: %w", err)
	}
	for _, table := range tables {
		columns, err := tx.QueryContext(ctx, `PRAGMA table_info(`+quoteIdentifier(table.name)+`)`)
		if err != nil {
			return fmt.Errorf("inspect SQLite table %q: %w", table.name, err)
		}
		for columns.Next() {
			var cid int
			var name, dataType string
			var notNull, primaryKey int
			var defaultValue any
			if err := columns.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &primaryKey); err != nil {
				_ = columns.Close()
				return fmt.Errorf("inspect SQLite column in %q: %w", table.name, err)
			}
			if !isTextAffinity(dataType) {
				continue
			}
			query := `UPDATE ` + quoteIdentifier(table.name) + ` SET ` + quoteIdentifier(name) + ` = replace(` + quoteIdentifier(name) + `, ?, ?) WHERE instr(` + quoteIdentifier(name) + `, ?) > 0`
			if _, err := tx.ExecContext(ctx, query, oldPrefix, newRoot+string(os.PathSeparator), oldPrefix); err != nil {
				_ = columns.Close()
				return fmt.Errorf("rewrite SQLite paths in %s.%s: %w", table.name, name, err)
			}
		}
		if err := columns.Close(); err != nil {
			return fmt.Errorf("close SQLite columns for %q: %w", table.name, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit state path rewrite: %w", err)
	}
	return nil
}

// RewriteStateFiles updates JSON path values and git's linked-worktree pointers
// under root. Git stores a worktree's absolute location in the common repo's
// .git/worktrees/<name>/gitdir file, outside the moved worktree itself.
func RewriteStateFiles(root, oldRoot, newRoot string) error {
	root, oldRoot, newRoot = filepath.Clean(root), filepath.Clean(oldRoot), filepath.Clean(newRoot)
	if _, err := os.Stat(root); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("inspect state directory for path rewrite: %w", err)
	}
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("walk state paths at %q: %w", path, walkErr)
		}
		if entry.IsDir() {
			if entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Name() == ".git" {
			return rewriteWorktreePointer(path, oldRoot, newRoot)
		}
		if (entry.Name() == "gitdir" || entry.Name() == "commondir") && isGitWorktreeMetadata(root, path) {
			return rewriteGitMetadataFile(path, oldRoot, newRoot)
		}
		if !entry.Type().IsRegular() || filepath.Ext(path) != ".json" {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("locate state JSON %q: %w", path, err)
		}
		if first := strings.Split(rel, string(os.PathSeparator))[0]; first == "worktrees" {
			return nil
		}
		return rewriteJSONFile(path, oldRoot, newRoot)
	})
}

func rewriteWorktreePointer(path, oldRoot, newRoot string) error {
	contents, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read git worktree pointer %q: %w", path, err)
	}
	line := strings.TrimSuffix(string(contents), "\n")
	gitDir, ok := strings.CutPrefix(strings.TrimSuffix(line, "\r"), "gitdir: ")
	if !ok {
		return nil
	}
	updatedGitDir := rewritePrefix(gitDir, oldRoot, newRoot)
	updated := string(contents)
	if updatedGitDir != gitDir {
		updated = "gitdir: " + updatedGitDir + strings.TrimPrefix(string(contents), line)
	}
	if updated != string(contents) {
		if err := atomicWrite(path, []byte(updated)); err != nil {
			return fmt.Errorf("rewrite git worktree pointer %q: %w", path, err)
		}
		contents = []byte(updated)
	}
	gitDir = updatedGitDir
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(filepath.Dir(path), gitDir)
	}
	for _, name := range []string{"gitdir", "commondir"} {
		metadataPath := filepath.Join(gitDir, name)
		if err := rewriteGitMetadataFile(metadataPath, oldRoot, newRoot); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func isGitWorktreeMetadata(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	parts := strings.Split(rel, string(os.PathSeparator))
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == ".git" && parts[i+1] == "worktrees" {
			return true
		}
	}
	return false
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
	defer os.Remove(tmpName)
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
