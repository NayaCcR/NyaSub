package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

type DB struct {
	*sql.DB
	Dialect string
}
type Tx struct {
	*sql.Tx
	dialect string
}

var ErrNoRows = sql.ErrNoRows
var placeholder = regexp.MustCompile(`\$[0-9]+`)

func Open(ctx context.Context, driver, dsn string, maxConns int32) (*DB, error) {
	driver, dsn = normalize(driver, dsn)
	if driver == "sqlite" {
		if err := prepareSQLitePath(dsn); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if driver == "sqlite" {
		// SQLite serializes writers for a single database file. One shared
		// connection avoids lock contention between the job worker and requests.
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
	} else if maxConns > 0 {
		db.SetMaxOpenConns(int(maxConns))
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	dialect := driver
	if dialect == "pgx" {
		dialect = "postgres"
	}
	return &DB{DB: db, Dialect: dialect}, nil
}

func normalize(driver, dsn string) (string, string) {
	driver = strings.ToLower(strings.TrimSpace(driver))
	if driver == "postgres" || driver == "postgresql" || driver == "pgx" || driver == "" {
		return "pgx", dsn
	}
	if driver == "mysql" {
		return "mysql", strings.TrimPrefix(dsn, "mysql://")
	}
	if driver == "sqlite" || driver == "sqlite3" {
		return "sqlite", strings.TrimPrefix(dsn, "sqlite://")
	}
	return driver, dsn
}

func prepareSQLitePath(dsn string) error {
	if dsn == "" || dsn == ":memory:" {
		return nil
	}
	path := strings.TrimPrefix(dsn, "file:")
	if index := strings.Index(path, "?"); index >= 0 {
		path = path[:index]
	}
	dir := filepath.Dir(filepath.Clean(path))
	if dir == "." || dir == "" || dir == string(filepath.Separator) {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("prepare sqlite directory: %w", err)
	}
	return nil
}
func bind(q, dialect string) string {
	bound, _ := bindArgs(q, dialect, nil)
	return bound
}

func bindArgs(q, dialect string, args []any) (string, []any) {
	if dialect == "postgres" {
		return q, args
	}
	orderedArgs := make([]any, 0, len(args))
	q = placeholder.ReplaceAllStringFunc(q, func(marker string) string {
		if len(args) > 0 {
			position, err := strconv.Atoi(marker[1:])
			if err == nil && position > 0 && position <= len(args) {
				orderedArgs = append(orderedArgs, args[position-1])
			}
		}
		return "?"
	})
	q = strings.ReplaceAll(q, "now()", "CURRENT_TIMESTAMP")
	q = strings.ReplaceAll(q, "::uuid", "")
	q = strings.ReplaceAll(q, "::text", "")
	q = strings.ReplaceAll(q, "::jsonb", "")
	q = strings.ReplaceAll(q, "::user_role", "")
	q = strings.ReplaceAll(q, "::user_status", "")
	q = strings.ReplaceAll(q, "::provider_type", "")
	q = strings.ReplaceAll(q, "::provider_status", "")
	q = strings.ReplaceAll(q, "::privacy_level", "")
	q = strings.ReplaceAll(q, "::provider_visibility", "")
	q = strings.ReplaceAll(q, "::job_status", "")
	q = strings.ReplaceAll(q, "::interval", "")
	if dialect == "sqlite" {
		q = strings.ReplaceAll(q, " FOR UPDATE SKIP LOCKED", "")
		q = strings.ReplaceAll(q, "GREATEST(", "MAX(")
		q = strings.ReplaceAll(q, "gen_random_uuid()", "lower(hex(randomblob(16)))")
		q = strings.ReplaceAll(q, "CURRENT_TIMESTAMP+interval '7 days'", "datetime(CURRENT_TIMESTAMP,'+7 days')")
		q = strings.ReplaceAll(q, "CURRENT_TIMESTAMP + interval '7 days'", "datetime(CURRENT_TIMESTAMP,'+7 days')")
		q = strings.ReplaceAll(q, "CURRENT_TIMESTAMP-interval '24 hours'", "datetime(CURRENT_TIMESTAMP,'-24 hours')")
		q = strings.ReplaceAll(q, "CURRENT_TIMESTAMP - interval '24 hours'", "datetime(CURRENT_TIMESTAMP,'-24 hours')")
		q = strings.ReplaceAll(q, "CURRENT_TIMESTAMP-interval '5 minutes'", "datetime(CURRENT_TIMESTAMP,'-5 minutes')")
		q = strings.ReplaceAll(q, "CURRENT_TIMESTAMP+interval '2 minutes'", "datetime(CURRENT_TIMESTAMP,'+2 minutes')")
		q = strings.ReplaceAll(q, "CURRENT_TIMESTAMP + interval '2 minutes'", "datetime(CURRENT_TIMESTAMP,'+2 minutes')")
	}
	if dialect == "mysql" {
		q = strings.ReplaceAll(q, "gen_random_uuid()", "UUID()")
		q = strings.ReplaceAll(q, "CURRENT_TIMESTAMP+interval '7 days'", "DATE_ADD(CURRENT_TIMESTAMP, INTERVAL 7 DAY)")
		q = strings.ReplaceAll(q, "CURRENT_TIMESTAMP + interval '7 days'", "DATE_ADD(CURRENT_TIMESTAMP, INTERVAL 7 DAY)")
		q = strings.ReplaceAll(q, "CURRENT_TIMESTAMP-interval '24 hours'", "DATE_SUB(CURRENT_TIMESTAMP, INTERVAL 24 HOUR)")
		q = strings.ReplaceAll(q, "CURRENT_TIMESTAMP - interval '24 hours'", "DATE_SUB(CURRENT_TIMESTAMP, INTERVAL 24 HOUR)")
		q = strings.ReplaceAll(q, "CURRENT_TIMESTAMP-interval '5 minutes'", "DATE_SUB(CURRENT_TIMESTAMP, INTERVAL 5 MINUTE)")
		q = strings.ReplaceAll(q, "CURRENT_TIMESTAMP+interval '2 minutes'", "DATE_ADD(CURRENT_TIMESTAMP, INTERVAL 2 MINUTE)")
		q = strings.ReplaceAll(q, "CURRENT_TIMESTAMP + interval '2 minutes'", "DATE_ADD(CURRENT_TIMESTAMP, INTERVAL 2 MINUTE)")
	}
	return q, orderedArgs
}

func TransformMigration(raw, dialect string) string {
	if dialect == "postgres" {
		return raw
	}
	raw = strings.ReplaceAll(raw, "CREATE EXTENSION IF NOT EXISTS pgcrypto;", "")
	raw = strings.ReplaceAll(raw, "CREATE EXTENSION IF NOT EXISTS citext;", "")
	if dialect == "sqlite" {
		raw = strings.ReplaceAll(raw, "gen_random_uuid()", "(lower(hex(randomblob(16))))")
	}
	if dialect == "mysql" {
		raw = strings.ReplaceAll(raw, "gen_random_uuid()", "UUID()")
	}
	for _, typ := range []string{"timestamptz", "timestamp with time zone", "inet", "bytea", "jsonb", "uuid", "citext"} {
		replacement := "text"
		if typ == "bytea" {
			replacement = "blob"
		}
		if typ == "timestamptz" {
			replacement = "datetime"
		}
		raw = strings.ReplaceAll(raw, typ, replacement)
	}
	for _, typ := range []string{"user_role", "user_status", "provider_type", "provider_status", "provider_visibility", "privacy_level", "job_status"} {
		// Replace the type after a column name, never the name itself. In
		// particular, "privacy_level privacy_level" must retain its column.
		re := regexp.MustCompile(`(\b[A-Za-z_][A-Za-z0-9_]*\s+)` + typ + `\b`)
		raw = re.ReplaceAllString(raw, "${1}text")
	}
	raw = strings.ReplaceAll(raw, " WHERE deleted_at IS NULL", "")
	raw = strings.ReplaceAll(raw, " WHERE status IN ('pending','running')", "")
	start := raw
	for {
		i := strings.Index(start, "CREATE TYPE ")
		if i < 0 {
			break
		}
		j := strings.Index(start[i:], ";")
		if j < 0 {
			break
		}
		start = start[:i] + start[i+j+1:]
	}
	raw = start
	if dialect == "mysql" {
		raw = strings.ReplaceAll(raw, "DEFAULT CURRENT_TIMESTAMP", "DEFAULT CURRENT_TIMESTAMP")
	}
	return raw
}
func (db *DB) Exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	q, args = bindArgs(q, db.Dialect, args)
	return db.ExecContext(ctx, q, args...)
}
func (db *DB) Query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	q, args = bindArgs(q, db.Dialect, args)
	return db.QueryContext(ctx, q, args...)
}
func (db *DB) QueryRow(ctx context.Context, q string, args ...any) *sql.Row {
	q, args = bindArgs(q, db.Dialect, args)
	return db.QueryRowContext(ctx, q, args...)
}
func (db *DB) Begin(ctx context.Context) (*Tx, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &Tx{Tx: tx, dialect: db.Dialect}, nil
}
func (tx *Tx) Exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	q, args = bindArgs(q, tx.dialect, args)
	return tx.ExecContext(ctx, q, args...)
}
func (tx *Tx) Query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	q, args = bindArgs(q, tx.dialect, args)
	return tx.QueryContext(ctx, q, args...)
}
func (tx *Tx) QueryRow(ctx context.Context, q string, args ...any) *sql.Row {
	q, args = bindArgs(q, tx.dialect, args)
	return tx.QueryRowContext(ctx, q, args...)
}
func (tx *Tx) Rollback(context.Context) error { return tx.Tx.Rollback() }
func (tx *Tx) Commit(context.Context) error   { return tx.Tx.Commit() }
func (db *DB) Ping(ctx context.Context) error { return db.PingContext(ctx) }

func RowsAffected(result sql.Result) int64 { n, _ := result.RowsAffected(); return n }
