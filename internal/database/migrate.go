package database

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func Migrate(ctx context.Context, db *DB, directory string) error {
	create := `CREATE TABLE IF NOT EXISTS nyasub_schema_migrations(version text PRIMARY KEY, applied_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP)`
	if _, err := db.Exec(ctx, create); err != nil {
		return err
	}
	path := filepath.Join(directory, db.Dialect)
	if _, err := os.Stat(path); err != nil {
		path = directory
	}
	files, err := filepath.Glob(filepath.Join(path, "*.sql"))
	if err != nil {
		return err
	}
	if len(files) == 0 && path != directory {
		path = directory
		files, err = filepath.Glob(filepath.Join(path, "*.sql"))
		if err != nil {
			return err
		}
	}
	sort.Strings(files)
	for _, file := range files {
		version := filepath.Base(file)
		var found string
		applied := db.QueryRow(ctx, `SELECT version FROM nyasub_schema_migrations WHERE version=$1`, version).Scan(&found) == nil
		if applied {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		sqlText := string(raw)
		if index := strings.Index(sqlText, "-- +goose Down"); index >= 0 {
			sqlText = sqlText[:index]
		}
		sqlText = strings.ReplaceAll(sqlText, "-- +goose Up", "")
		sqlText = TransformMigration(sqlText, db.Dialect)
		tx, err := db.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, sqlText); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("apply %s: %w", version, err)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO nyasub_schema_migrations(version) VALUES($1)`, version); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err = tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

func isNoRows(err error) bool { return err == ErrNoRows }
