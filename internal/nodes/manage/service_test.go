package manage_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/nodes/explorer"
	"github.com/nayaccr/nyasub/internal/nodes/manage"
	"github.com/nayaccr/nyasub/internal/nodes/tags"
	"github.com/nayaccr/nyasub/internal/source"
	"github.com/nayaccr/nyasub/internal/source/normalize"
)

func newService(t *testing.T) *manage.Service {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "nodes.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	box, err := appcrypto.NewBox("01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one", "two"} {
		for _, statement := range []struct {
			query string
			args  []any
		}{
			{`INSERT INTO users(id,username,password_hash,role,status) VALUES($1,$1,'hash','admin','active')`, []any{"user-" + name}},
			{`INSERT INTO organizations(id,name,owner_id) VALUES($1,$1,$2)`, []any{"org-" + name, "user-" + name}},
			{`INSERT INTO organization_members(organization_id,user_id,role) VALUES($1,$2,'admin')`, []any{"org-" + name, "user-" + name}},
		} {
			if _, err := db.Exec(ctx, statement.query, statement.args...); err != nil {
				t.Fatal(err)
			}
		}
	}
	return &manage.Service{DB: db, Box: box}
}

func pointer[T any](value T) *T { return &value }

func TestManualNodesLifecycleGroupsAndVisibility(t *testing.T) {
	ctx := context.Background()
	service := newService(t)
	detail, err := service.Create(ctx, "org-one", "user-one", manage.Input{
		URI: pointer("h2://user:secret@edge.example.com#Tokyo"), Groups: pointer([]string{"日本", "AI", "日本"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if detail.SourceType != "manual" || detail.SourceName != "独立节点" || detail.Node.Protocol != "hysteria2" || detail.Node.Port != 443 || detail.Node.Options["password"] != "user:secret" || !detail.Enabled || detail.Overridden || len(detail.Groups) != 2 || detail.SourceVersion != 1 {
		t.Fatalf("unexpected manual node: %+v", detail)
	}
	var ciphertext []byte
	if err := service.DB.QueryRow(ctx, `SELECT payload_ciphertext FROM source_nodes WHERE id=$1`, detail.ID).Scan(&ciphertext); err != nil || bytes.Contains(ciphertext, []byte("secret")) {
		t.Fatalf("node credentials were not encrypted: %v", err)
	}
	explore := &explorer.Service{DB: service.DB, Box: service.Box}
	page, err := explore.List(ctx, explorer.Scope{OrganizationID: "org-one", UserID: "user-one"}, explorer.Query{Group: "AI"})
	if err != nil || page.Total != 1 || len(page.Groups) != 2 {
		t.Fatalf("creator assignment/group filter: %+v, %v", page, err)
	}
	encoded, _ := json.Marshal(page.Items[0])
	if bytes.Contains(encoded, []byte("secret")) || !bytes.Contains(encoded, []byte(`"key":"group"`)) || bytes.Contains(encoded, []byte(`"Key"`)) {
		t.Fatalf("explorer exposed credentials or wrong tag casing: %s", encoded)
	}
	if err := (&tags.Service{DB: service.DB}).Replace(ctx, "org-one", detail.ID, []tags.Input{{Key: "用途", Value: "开发"}}); err != nil {
		t.Fatal(err)
	}
	detail, err = service.Update(ctx, "org-one", detail.ID, manage.Input{Groups: pointer([]string{"香港"}), Enabled: pointer(false)})
	if err != nil || len(detail.Groups) != 1 || detail.Groups[0] != "香港" || detail.Enabled || detail.SourceVersion != 3 {
		t.Fatalf("update: %+v, %v", detail, err)
	}
	page, err = explore.List(ctx, explorer.Scope{OrganizationID: "org-one", UserID: "user-one"}, explorer.Query{})
	if err != nil || page.Total != 0 {
		t.Fatalf("disabled node visible to subscriber: %+v, %v", page, err)
	}
	page, err = explore.List(ctx, explorer.Scope{OrganizationID: "org-one", Admin: true}, explorer.Query{Tag: "开发"})
	if err != nil || page.Total != 1 || len(page.Items[0].Tags) != 2 || page.Items[0].Enabled {
		t.Fatalf("group replacement lost unrelated tags or disabled admin visibility: %+v, %v", page, err)
	}
	groups, err := service.Groups(ctx, "org-one")
	if err != nil || len(groups) != 1 || groups[0].Name != "香港" || groups[0].NodeCount != 1 {
		t.Fatalf("groups: %+v, %v", groups, err)
	}
	second, err := service.Create(ctx, "org-one", "user-one", manage.Input{URI: pointer("vless://test@second.example.com:443#Second")})
	if err != nil || second.SourceID != detail.SourceID {
		t.Fatalf("manual source not reused: %+v, %v", second, err)
	}
	if err := service.Delete(ctx, "org-one", detail.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(ctx, "org-one", detail.ID); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("deleted node still returned: %v", err)
	}
	var remains int
	if err := service.DB.QueryRow(ctx, `SELECT count(*) FROM node_tag_relations WHERE node_id=$1`, detail.ID).Scan(&remains); err != nil || remains != 0 {
		t.Fatalf("deleted node tags remain: %d, %v", remains, err)
	}
	second, err = service.Get(ctx, "org-one", second.ID)
	if err != nil || second.SourceVersion != 5 {
		t.Fatalf("delete did not invalidate source content: %+v, %v", second, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestUpstreamOverrideSurvivesRefreshAndResets(t *testing.T) {
	ctx := context.Background()
	service := newService(t)
	sources := source.NewService(service.DB, service.Box)
	id, err := sources.Create(ctx, source.CreateInput{OrganizationID: "org-one", CreatorID: "user-one", Name: "Upstream", URL: "https://example.com/sub"})
	if err != nil {
		t.Fatal(err)
	}
	name := "Original"
	sources.HTTP = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("vless://upstream@edge.example.com:443#" + name))}, nil
	})}
	if _, err := sources.Sync(ctx, id); err != nil {
		t.Fatal(err)
	}
	var nodeID string
	var fingerprint []byte
	if err := service.DB.QueryRow(ctx, `SELECT id,fingerprint FROM source_nodes WHERE source_id=$1`, id).Scan(&nodeID, &fingerprint); err != nil {
		t.Fatal(err)
	}
	custom := normalize.Node{Name: "Edited", Protocol: "trojan", Server: "custom.example.com", Port: 8443, Options: map[string]any{"password": "admin-secret"}}
	detail, err := service.Update(ctx, "org-one", nodeID, manage.Input{Node: &custom, Enabled: pointer(false), Groups: pointer([]string{"常用"})})
	if err != nil || !detail.Overridden || detail.Enabled {
		t.Fatalf("override: %+v, %v", detail, err)
	}
	name = "UpstreamRenamed"
	if _, err := sources.Sync(ctx, id); err != nil {
		t.Fatal(err)
	}
	detail, err = service.Get(ctx, "org-one", nodeID)
	if err != nil || detail.Node.Name != "Edited" || detail.Node.Options["password"] != "admin-secret" || detail.Enabled || !detail.Overridden || len(detail.Groups) != 1 {
		t.Fatalf("refresh overwrote override: %+v, %v", detail, err)
	}
	var afterFingerprint []byte
	if err := service.DB.QueryRow(ctx, `SELECT fingerprint FROM source_nodes WHERE id=$1`, nodeID).Scan(&afterFingerprint); err != nil || !bytes.Equal(fingerprint, afterFingerprint) {
		t.Fatalf("override changed upstream fingerprint: %v", err)
	}
	if err := service.Delete(ctx, "org-one", nodeID); err == nil {
		t.Fatal("upstream deletion should require disable instead")
	}
	if err := service.ResetOverride(ctx, "org-one", nodeID); err != nil {
		t.Fatal(err)
	}
	detail, err = service.Get(ctx, "org-one", nodeID)
	if err != nil || detail.Node.Name != name || detail.Node.Protocol != "vless" || detail.Overridden || !detail.Enabled || len(detail.Groups) != 1 {
		t.Fatalf("reset did not restore current upstream snapshot: %+v, %v", detail, err)
	}
}

func TestOrganizationIsolationAndInvalidInput(t *testing.T) {
	ctx := context.Background()
	service := newService(t)
	detail, err := service.Create(ctx, "org-one", "user-one", manage.Input{URI: pointer("vless://test@edge.example.com:443#Test")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(ctx, "org-two", detail.ID); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("cross-organization read: %v", err)
	}
	if _, err := service.Update(ctx, "org-two", detail.ID, manage.Input{Enabled: pointer(false)}); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("cross-organization update: %v", err)
	}
	if err := service.Delete(ctx, "org-two", detail.ID); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("cross-organization delete: %v", err)
	}
	if err := service.ResetOverride(ctx, "org-two", detail.ID); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("cross-organization reset: %v", err)
	}
	if _, err := service.Create(ctx, "org-two", "user-two", manage.Input{SourceID: detail.SourceID, URI: pointer("trojan://test@other.example.com:443#Other")}); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("cross-organization source import: %v", err)
	}
	if _, err := service.Create(ctx, "org-one", "user-two", manage.Input{URI: pointer("trojan://test@other.example.com:443#Other")}); !errors.Is(err, database.ErrNoRows) {
		t.Fatalf("cross-organization creator assignment: %v", err)
	}
	for _, input := range []manage.Input{
		{}, {URI: pointer("vless://edge.example.com:443#MissingCredential")},
		{URI: pointer("h2://password@edge.example.com:123-456#Hopping")},
		{URI: pointer("trojan://test@edge.example.com:443#One\ntrojan://test@second.example.com:443#Two")},
		{URI: pointer("trojan://test@edge.example.com:443#One"), Groups: pointer([]string{""})},
		{Node: &normalize.Node{Name: "No password", Protocol: "ss", Server: "edge.example.com", Port: 443}},
	} {
		if _, err := service.Create(ctx, "org-one", "user-one", input); err == nil {
			t.Fatalf("invalid node accepted: %+v", input)
		}
	}
	after, err := service.Get(ctx, "org-one", detail.ID)
	if err != nil || after.SourceVersion != detail.SourceVersion || !after.Enabled {
		t.Fatalf("rejected writes changed node or source version: %+v, %v", after, err)
	}
}
