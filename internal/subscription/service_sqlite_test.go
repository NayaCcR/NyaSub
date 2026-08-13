package subscription

import (
	"context"
	"path/filepath"
	"testing"

	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
)

func TestListWorksWithSQLiteAndMissingToken(t *testing.T) {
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
	const userID = "user-1"
	const orgID = "org-1"
	const providerID = "provider-1"
	const ruleID = "rule-1"
	const profileID = "profile-1"
	if _, err = db.Exec(ctx, `INSERT INTO users(id,username,password_hash,role,status) VALUES($1,$2,$3,'super_admin','active')`, userID, "tester", "hash"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO organizations(id,name,owner_id) VALUES($1,$2,$3)`, orgID, "Test", userID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO converter_providers(id,organization_id,name,type,endpoint) VALUES($1,$2,$3,'custom_http',$4)`, providerID, orgID, "Provider", "https://converter.example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO rule_templates(id,organization_id,name) VALUES($1,$2,$3)`, ruleID, orgID, "Default"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO converter_profiles(id,organization_id,name,provider_id,rule_template_id,target_format) VALUES($1,$2,$3,$4,$5,$6)`, profileID, orgID, "Mobile", providerID, ruleID, "clash-meta"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO user_profile_assignments(user_id,profile_id) VALUES($1,$2)`, userID, profileID); err != nil {
		t.Fatal(err)
	}

	service := &Service{DB: db, Box: box, PublicURL: "https://sub.example.com"}
	items, err := service.List(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].URL != "" || items[0].TokenPrefix != "" {
		t.Fatalf("missing-token profile was not returned safely: %#v", items)
	}
}
