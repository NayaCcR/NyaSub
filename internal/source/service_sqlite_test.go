package source

import (
	"context"
	"path/filepath"
	"testing"

	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
)

func TestCreateAssignsCreatorWithSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "nyasub.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	box, err := appcrypto.NewBox("01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO users(id,username,password_hash,role,status) VALUES($1,$2,$3,'super_admin','active')`, "user-1", "tester", "hash"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO organizations(id,name,owner_id) VALUES($1,$2,$3)`, "org-1", "Test", "user-1"); err != nil {
		t.Fatal(err)
	}
	id, err := NewService(db, box).Create(ctx, CreateInput{OrganizationID: "org-1", CreatorID: "user-1", Name: "Example", URL: "https://example.com/sub"})
	if err != nil {
		t.Fatal(err)
	}
	var assigned int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM user_source_assignments WHERE user_id=$1 AND source_id=$2`, "user-1", id).Scan(&assigned); err != nil {
		t.Fatal(err)
	}
	if assigned != 1 {
		t.Fatalf("expected source creator to be assigned, got %d assignments", assigned)
	}
}
