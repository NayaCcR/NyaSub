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
	return repairProviderPrivacyColumn(ctx, db)
}

// Releases before the enum transformer fix created a column named "text".
// Inspect the schema so both existing and fresh installations migrate safely.
func repairProviderPrivacyColumn(ctx context.Context, db *DB) error {
	if db.Dialect == "postgres" {
		return nil
	}
	rows, err := db.Query(ctx, `SELECT * FROM converter_providers WHERE 1=0`)
	if err != nil {
		return err
	}
	columns, err := rows.Columns()
	rows.Close()
	if err != nil {
		return err
	}
	legacy := false
	for _, column := range columns {
		if column == "privacy_level" {
			return nil
		}
		legacy = legacy || column == "text"
	}
	if legacy {
		_, err = db.Exec(ctx, `ALTER TABLE converter_providers RENAME COLUMN text TO privacy_level`)
		if err != nil {
			return fmt.Errorf("repair provider privacy column: %w", err)
		}
	}
	return nil
}

func isNoRows(err error) bool { return err == ErrNoRows }
