package database

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLiteOpenAndMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nyasub.db")
	db, err := Open(context.Background(), "sqlite", "file:"+path, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := Migrate(context.Background(), db, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(context.Background(), `SELECT privacy_level FROM converter_providers`); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateRepairsLegacyProviderColumn(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "legacy.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	directory := filepath.Join("..", "..", "migrations")
	if err := Migrate(ctx, db, directory); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `ALTER TABLE converter_providers RENAME COLUMN privacy_level TO text`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO users(id,username,password_hash) VALUES('u','test','hash')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO organizations(id,name,owner_id) VALUES('o','test','u')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO converter_providers(id,organization_id,name,type,endpoint,text) VALUES('p','o','test','custom_http','https://example.com','local')`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db, directory); err != nil {
		t.Fatal(err)
	}
	var privacy string
	if err := db.QueryRow(ctx, `SELECT privacy_level FROM converter_providers WHERE id='p'`).Scan(&privacy); err != nil || privacy != "local" {
		t.Fatalf("privacy=%q err=%v", privacy, err)
	}
	if err := Migrate(ctx, db, directory); err != nil {
		t.Fatal(err)
	}
}

func TestSQLiteUsesOneConnection(t *testing.T) {
	db, err := Open(context.Background(), "sqlite", "file:"+filepath.Join(t.TempDir(), "nyasub.db"), 10)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if got := db.Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("SQLite max connections = %d, want 1", got)
	}
}

func TestSQLiteQueryRebinding(t *testing.T) {
	query := bind(`SELECT gen_random_uuid()::text, GREATEST(total-used,0) FROM x WHERE created_at>now()-interval '24 hours' AND expires_at<=now()+interval '7 days' AND id=$1 FOR UPDATE SKIP LOCKED`, "sqlite")
	for _, unwanted := range []string{"gen_random_uuid", "GREATEST", "interval", "::", "$1", "FOR UPDATE", "SKIP LOCKED"} {
		if strings.Contains(query, unwanted) {
			t.Fatalf("sqlite query retained %q: %s", unwanted, query)
		}
	}
}

func TestSQLiteReordersNumberedArguments(t *testing.T) {
	db, err := Open(context.Background(), "sqlite", ":memory:", 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(context.Background(), `CREATE TABLE values_test (id text PRIMARY KEY, value text)`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(context.Background(), `INSERT INTO values_test(id,value) VALUES($1,$2)`, "row-1", "before"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(context.Background(), `UPDATE values_test SET value=$2 WHERE id=$1`, "row-1", "after"); err != nil {
		t.Fatal(err)
	}
	var value string
	if err = db.QueryRow(context.Background(), `SELECT value FROM values_test WHERE id=$1`, "row-1").Scan(&value); err != nil {
		t.Fatal(err)
	}
	if value != "after" {
		t.Fatalf("value = %q, want after", value)
	}
}

func TestMySQLReordersRepeatedNumberedArguments(t *testing.T) {
	query, args := bindArgs(`UPDATE x SET first=$2,second=$1 WHERE id=$2`, "mysql", []any{"one", "two"})
	if query != `UPDATE x SET first=?,second=? WHERE id=?` {
		t.Fatalf("query = %q", query)
	}
	want := []any{"two", "one", "two"}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("args[%d] = %v, want %v", i, args[i], want[i])
		}
	}
}
