package setup

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/rules"
)

func TestNewOrganizationGetsBundledDefaultOnlyOnce(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "setup.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	if err := createAdmin(ctx, db, "admin", "isolated-test-password"); err != nil {
		t.Fatal(err)
	}
	var id, payload string
	if err := db.QueryRow(ctx, `SELECT id,rule_payload FROM rule_templates`).Scan(&id, &payload); err != nil {
		t.Fatal(err)
	}
	p, err := rules.ParseRoutingPayload([]byte(payload))
	if err != nil || p == nil || len(p.Rules) != 9816 || len(p.Groups) != 11 {
		t.Fatalf("wrong initial template: %v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE rule_templates SET name='My edited default',rule_payload='{}',enabled=false WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if err := createAdmin(ctx, db, "admin", "isolated-new-password"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM rule_templates WHERE id=$1 AND name='My edited default' AND NOT enabled`, id).Scan(&count); err != nil || count != 1 {
		t.Fatal("existing default changed", err)
	}
	if _, err := db.Exec(ctx, `DELETE FROM rule_templates`); err != nil {
		t.Fatal(err)
	}
	if err := createAdmin(ctx, db, "admin", "isolated-third-password"); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM rule_templates`).Scan(&count); err != nil || count != 0 {
		t.Fatal("deleted template restored", err)
	}
}
