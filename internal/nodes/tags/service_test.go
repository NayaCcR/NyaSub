package tags

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/nayaccr/nyasub/internal/database"
)

func TestReplacePersistsTagsAndInvalidatesSourceVersion(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "nyasub.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	statements := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users(id,username,password_hash,role,status) VALUES($1,$2,$3,'super_admin','active')`, []any{"user-1", "tester", "hash"}},
		{`INSERT INTO organizations(id,name,owner_id) VALUES($1,$2,$3)`, []any{"org-1", "Test", "user-1"}},
		{`INSERT INTO subscription_sources(id,organization_id,name,url_ciphertext,url_nonce,url_fingerprint) VALUES($1,$2,$3,$4,$5,$6)`, []any{"source-1", "org-1", "Source", []byte{1}, []byte{2}, []byte{3}}},
		{`INSERT INTO source_nodes(id,source_id,name,protocol,fingerprint,payload_ciphertext,payload_nonce,source_version) VALUES($1,$2,$3,$4,$5,$6,$7,0)`, []any{"node-1", "source-1", "Tokyo", "vless", []byte{4}, []byte{5}, []byte{6}}},
	}
	for _, statement := range statements {
		if _, err := db.Exec(ctx, statement.query, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	service := &Service{DB: db}
	if err := service.Replace(ctx, "org-1", "node-1", []Input{{Key: "用途", Value: "AI"}, {Key: "线路", Value: "IEPL"}}); err != nil {
		t.Fatal(err)
	}
	var relations int
	var version int64
	if err := db.QueryRow(ctx, `SELECT count(*) FROM node_tag_relations WHERE node_id=$1`, "node-1").Scan(&relations); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT content_version FROM subscription_sources WHERE id=$1`, "source-1").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if relations != 2 || version != 1 {
		t.Fatalf("relations=%d version=%d, want 2 and 1", relations, version)
	}
}
