package subscription

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/source/normalize"
	"github.com/nayaccr/nyasub/internal/source/parser"
)

func TestTrafficHeadersUseOnlyExportedSourcesSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "traffic.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`INSERT INTO users(id,username,password_hash) VALUES('user','user','hash')`,
		`INSERT INTO organizations(id,name) VALUES('org','Org')`,
		`INSERT INTO subscription_sources(id,organization_id,name,url_ciphertext,url_nonce,url_fingerprint) VALUES('a','org','A',X'00',X'00',X'00'),('b','org','B',X'00',X'00',X'00'),('manual','org','Manual',X'00',X'00',X'00')`,
		`UPDATE subscription_sources SET source_type='manual' WHERE id='manual'`,
		`INSERT INTO user_source_assignments(user_id,source_id) VALUES('user','a'),('user','b'),('user','manual')`,
		`INSERT INTO subscription_stats(source_id,upload,download,total) VALUES('a',10,20,100),('b',30,40,200)`,
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	expiry := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := db.Exec(ctx, `UPDATE subscription_stats SET expire_at=$2 WHERE source_id=$1`, "a", expiry); err != nil {
		t.Fatal(err)
	}
	service := &Service{DB: db}
	cached := Result{Headers: map[string]string{"subscription-userinfo": "total=9999", "Profile-Update-Interval": "24"}, Body: []byte("cached config")}
	result, err := service.applyTrafficHeaders(ctx, "user", []normalize.Node{{SourceID: "a"}, {SourceID: "a"}, {SourceID: "b"}}, cached)
	if err != nil {
		t.Fatal(err)
	}
	info, err := parser.ParseUserInfo(result.Headers["Subscription-Userinfo"])
	if err != nil || info.Remaining() == nil || *info.Remaining() != 200 || info.Expire == nil || !info.Expire.Equal(expiry) {
		t.Fatalf("aggregate header: %+v, %v", result.Headers, err)
	}
	if result.Headers["Profile-Update-Interval"] != "24" || cached.Headers["subscription-userinfo"] != "total=9999" {
		t.Fatal("conversion metadata was mutated")
	}
	result, err = service.applyTrafficHeaders(ctx, "user", []normalize.Node{{SourceID: "b"}}, cached)
	if err != nil || result.Headers["Subscription-Userinfo"] != "upload=30; download=40; total=200" {
		t.Fatalf("excluded source leaked into quota: %+v, %v", result.Headers, err)
	}
	result, err = service.applyTrafficHeaders(ctx, "user", []normalize.Node{{SourceID: "a"}, {SourceID: "manual"}}, cached)
	if err != nil || result.Headers["Subscription-Userinfo"] != "" || result.Headers["subscription-userinfo"] != "" || result.Headers["X-NyaSub-Traffic"] != "partial" {
		t.Fatalf("unknown manual quota should not be advertised as complete: %+v, %v", result.Headers, err)
	}
}
