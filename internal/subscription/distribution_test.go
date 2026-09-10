package subscription

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/nodes/manage"
	"github.com/nayaccr/nyasub/internal/provider"
	"github.com/nayaccr/nyasub/internal/source/normalize"
)

type recordingConverter struct {
	calls   int
	request provider.Request
}

func TestDuplicateNamesRemainUnambiguousInGroups(t *testing.T) {
	nodes := []normalize.Node{{Name: "HK", Tags: []string{"group=A"}}, {Name: "HK", Tags: []string{"group=B"}}, {Name: "HK (2)", Tags: []string{"group=B"}}}
	unique := uniqueNodeNames(nodes)
	if unique[0].Name != "HK" || unique[1].Name != "HK (3)" || unique[2].Name != "HK (2)" || nodes[1].Name != "HK" {
		t.Fatalf("unexpected names: %+v", unique)
	}
	var groups []struct {
		Name  string   `json:"name"`
		Nodes []string `json:"nodes"`
	}
	if err := json.Unmarshal(nodeGroups(unique), &groups); err != nil || len(groups) != 2 || groups[1].Nodes[0] != "HK (3)" {
		t.Fatalf("ambiguous membership: %+v %v", groups, err)
	}
}

func (c *recordingConverter) Convert(_ context.Context, _ provider.Provider, request provider.Request) (provider.Response, error) {
	c.calls++
	c.request = request
	return provider.Response{Body: []byte("configuration"), ContentType: "text/plain", Headers: map[string]string{"Subscription-Userinfo": "total=999999"}}, nil
}
func (c *recordingConverter) Test(context.Context, provider.Provider) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func TestDistributionSelectionOverridesGroupsCacheAndAccess(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "panel.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	box, _ := appcrypto.NewBox("01234567890123456789012345678901")
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(id,username,password_hash,role,status) VALUES('user','admin','hash','admin','active')`)
	exec(`INSERT INTO organizations(id,name,owner_id) VALUES('org','Test','user')`)
	exec(`INSERT INTO organization_members(organization_id,user_id,role) VALUES('org','user','admin')`)
	exec(`INSERT INTO converter_providers(id,organization_id,name,type,endpoint,status) VALUES('provider','org','Test','custom_http','https://converter.example','healthy')`)
	exec(`INSERT INTO rule_templates(id,organization_id,name,node_transform) VALUES('rule','org','Default',$1)`, []byte(`[{"type":"prefix","value":"Delivered · "}]`))
	exec(`INSERT INTO converter_profiles(id,organization_id,name,provider_id,rule_template_id,target_format,selection) VALUES('profile','org','Mobile','provider','rule','clash-meta',$1)`, []byte(`{"groups":["自建"]}`))
	exec(`INSERT INTO user_profile_assignments(user_id,profile_id) VALUES('user','profile')`)
	manager := &manage.Service{DB: db, Box: box}
	groups := []string{"自建"}
	one, err := manager.Create(ctx, "org", "user", manage.Input{SourceName: "My nodes", Node: &normalize.Node{Name: "JP", Protocol: "vless", Server: "jp.example", Port: 443, Options: map[string]any{"uuid": "test", "security": "reality", "pbk": "public-key"}}, Groups: &groups})
	if err != nil {
		t.Fatal(err)
	}
	two, err := manager.Create(ctx, "org", "user", manage.Input{SourceID: one.SourceID, Node: &normalize.Node{Name: "US", Protocol: "hysteria2", Server: "us.example", Port: 443, Options: map[string]any{"password": "secret"}}})
	if err != nil {
		t.Fatal(err)
	}
	converter := &recordingConverter{}
	registry := provider.NewRegistry()
	registry.Register(provider.TypeCustomHTTP, converter)
	service := &Service{DB: db, Box: box, Providers: registry, FreshFor: time.Hour, StaleFor: 2 * time.Hour}
	token, err := service.EnsureToken(ctx, "user", "profile")
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Resolve(ctx, token, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(converter.request.Nodes) != 1 || converter.request.Nodes[0].Name != "Delivered · JP" {
		t.Fatalf("unexpected selection: %+v", converter.request.Nodes)
	}
	var exported []struct {
		Name  string   `json:"name"`
		Nodes []string `json:"nodes"`
	}
	if err := json.Unmarshal(converter.request.Groups, &exported); err != nil || len(exported) != 1 || exported[0].Name != "自建" || exported[0].Nodes[0] != "Delivered · JP" {
		t.Fatalf("group membership after rename: %s, %v", converter.request.Groups, err)
	}
	if result.Headers["Subscription-Userinfo"] != "" || result.Headers["X-NyaSub-Traffic"] != "unreported" {
		t.Fatalf("manual node falsely has quota: %v", result.Headers)
	}
	if _, err := service.Resolve(ctx, token, ""); err != nil || converter.calls != 1 {
		t.Fatalf("cache miss calls=%d err=%v", converter.calls, err)
	}
	// Updating groups must invalidate cached membership.
	if _, err := manager.Update(ctx, "org", two.ID, manage.Input{Groups: &groups}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Resolve(ctx, token, ""); err != nil || converter.calls != 2 || len(converter.request.Nodes) != 2 {
		t.Fatalf("group update not reflected: calls=%d nodes=%d err=%v", converter.calls, len(converter.request.Nodes), err)
	}
	// Model an upstream source and apply a persistent administrator override.
	exec(`UPDATE subscription_sources SET source_type='auto' WHERE id=$1`, one.SourceID)
	changed := one.Node
	changed.Server = "override.example"
	if _, err := manager.Update(ctx, "org", one.ID, manage.Input{Node: &changed}); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO subscription_stats(source_id,upload,download,total) VALUES($1,10,20,100)`, one.SourceID)
	result, err = service.Resolve(ctx, token, "")
	if err != nil {
		t.Fatal(err)
	}
	if converter.request.Nodes[0].Server != "override.example" {
		t.Fatal("override did not reach converter")
	}
	if result.Headers["Subscription-Userinfo"] != "upload=10; download=20; total=100" {
		t.Fatalf("wrong quota: %v", result.Headers)
	}
	// Quotas refresh independently from the cached configuration.
	calls := converter.calls
	exec(`UPDATE subscription_stats SET download=30 WHERE source_id=$1`, one.SourceID)
	result, err = service.Resolve(ctx, token, "")
	if err != nil || converter.calls != calls || result.Headers["Subscription-Userinfo"] != "upload=10; download=30; total=100" {
		t.Fatalf("cached quota stale: %v, %v", result.Headers, err)
	}
	enabled := false
	if _, err := manager.Update(ctx, "org", one.ID, manage.Input{Enabled: &enabled}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Resolve(ctx, token, ""); err != nil || len(converter.request.Nodes) != 1 || converter.request.Nodes[0].Server != "us.example" {
		t.Fatalf("disabled node distributed: %+v, %v", converter.request.Nodes, err)
	}
	// Revoking the source must invalidate access even with a warm cached token.
	exec(`DELETE FROM user_source_assignments WHERE user_id='user' AND source_id=$1`, one.SourceID)
	if _, err := service.Resolve(ctx, token, ""); err == nil {
		t.Fatal("source revocation served cached nodes")
	}
}
