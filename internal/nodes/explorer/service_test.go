package explorer_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/nodes/explorer"
	"github.com/nayaccr/nyasub/internal/nodes/tags"
	"github.com/nayaccr/nyasub/internal/source/normalize"
)

func TestListAssignedNodesWithTags(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "nyasub.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	box, err := appcrypto.NewBox("01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	node := normalize.Node{Name: "🇯🇵 Tokyo-01", Protocol: "vless", Server: "tokyo.example.com", Port: 443, Options: map[string]any{"uuid": "secret"}}
	raw, _ := json.Marshal(node)
	cipher, nonce, err := box.Encrypt(raw, []byte("source-node:source-1"))
	if err != nil {
		t.Fatal(err)
	}
	statements := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users(id,username,password_hash,role,status) VALUES($1,$2,$3,'member','active')`, []any{"user-1", "tester", "hash"}},
		{`INSERT INTO organizations(id,name,owner_id) VALUES($1,$2,$3)`, []any{"org-1", "Test", "user-1"}},
		{`INSERT INTO subscription_sources(id,organization_id,name,url_ciphertext,url_nonce,url_fingerprint,content_version) VALUES($1,$2,$3,$4,$5,$6,1)`, []any{"source-1", "org-1", "閬ラ仴棰嗗厛", []byte{1}, []byte{2}, []byte{3}}},
		{`INSERT INTO source_nodes(id,source_id,name,protocol,fingerprint,payload_ciphertext,payload_nonce,source_version) VALUES($1,$2,$3,$4,$5,$6,$7,1)`, []any{"node-1", "source-1", node.Name, node.Protocol, node.Fingerprint(), cipher, nonce}},
		{`INSERT INTO user_source_assignments(user_id,source_id) VALUES($1,$2)`, []any{"user-1", "source-1"}},
	}
	for _, statement := range statements {
		if _, err := db.Exec(ctx, statement.query, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := (&tags.Service{DB: db}).Replace(ctx, "org-1", "node-1", []tags.Input{{Key: "用途", Value: "AI"}}); err != nil {
		t.Fatal(err)
	}
	page, err := (&explorer.Service{DB: db, Box: box}).List(ctx, explorer.Scope{UserID: "user-1", OrganizationID: "org-1"}, explorer.Query{Tag: "AI"})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("total=%d items=%d", page.Total, len(page.Items))
	}
	item := page.Items[0]
	if item.SourceName != "遥遥领先" || item.RegionCode != "JP" || item.Server != "tokyo.example.com" || len(item.Tags) != 1 {
		t.Fatalf("unexpected node: %+v", item)
	}
}
