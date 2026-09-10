package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nayaccr/nyasub/internal/auth"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/rules"
)

func TestRuleImportDefaultAndProfileBindingSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "rules.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(id,username,password_hash,role) VALUES('u','admin','hash','admin')`)
	exec(`INSERT INTO organizations(id,name) VALUES('o','Org'),('other','Other')`)
	exec(`INSERT INTO organization_members(organization_id,user_id,role) VALUES('o','u','admin')`)
	exec(`INSERT INTO converter_providers(id,organization_id,name,type,endpoint) VALUES('p','o','Provider','custom_http','https://converter.example')`)
	exec(`INSERT INTO rule_templates(id,organization_id,name) VALUES('old','o','Existing'),('foreign','other','Foreign')`)
	s := &Server{DB: db}
	call := func(handler http.HandlerFunc, method, id, role string, payload any) *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(payload)
		r := httptest.NewRequest(method, "/api/v1/test", bytes.NewReader(raw))
		r.SetPathValue("id", id)
		r = r.WithContext(context.WithValue(ctx, userKey, auth.User{ID: "u", Role: role}))
		w := httptest.NewRecorder()
		handler(w, r)
		return w
	}
	const content = `port: 7890
secret: controller-secret-not-copied
dns: {enable: true, nameserver: [private-dns.example]}
proxies:
  - {name: 香港 Original, type: ss, server: private-node.example, port: 443, password: private-password}
proxy-groups:
  - {name: Main, type: select, proxies: [香港 Original, DIRECT]}
rules:
  - DOMAIN-SUFFIX,example.com,Main
  - MATCH,DIRECT
`
	in := map[string]any{"content": content, "name": "Airport default", "make_default": true}
	w := call(s.adminRulesImportPreview, "POST", "", "member", in)
	if w.Code != 403 {
		t.Fatal("member could preview imports")
	}
	w = call(s.adminRulesImport, "POST", "", "member", in)
	if w.Code != 403 {
		t.Fatal("member could import rules")
	}
	w = call(s.adminRulesImportPreview, "POST", "", "admin", in)
	if w.Code != 200 {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	for _, secret := range []string{"controller-secret", "private-dns", "private-node", "private-password", "香港 Original"} {
		if bytes.Contains(w.Body.Bytes(), []byte(secret)) {
			t.Fatalf("import preview leaked %s", secret)
		}
	}
	var preview struct {
		Data rules.ImportResult `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Data.Summary.RuleCount != 2 || preview.Data.Summary.GroupCount != 1 || preview.Data.Summary.RemovedNodeCount != 1 {
		t.Fatal("wrong import summary")
	}
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM rule_templates`).Scan(&count); err != nil || count != 2 {
		t.Fatal("preview mutated rules", err)
	}
	w = call(s.adminRulesImport, "POST", "", "admin", in)
	if w.Code != 201 {
		t.Fatalf("import: %d %s", w.Code, w.Body.String())
	}
	var saved struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	store := &rules.Store{DB: db}
	if id, err := store.DefaultID(ctx, "o"); err != nil || id != saved.Data.ID {
		t.Fatal("import not default", err)
	}
	w = call(s.adminRulesList, "GET", "", "admin", nil)
	var list struct {
		Data []struct {
			ID      string `json:"id"`
			Default bool   `json:"is_default"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Data) != 2 || !list.Data[0].Default || list.Data[1].Default {
		t.Fatalf("default list: %s %v", w.Body.String(), err)
	}
	profile := map[string]any{"name": "New", "provider_id": "p", "target_format": "clash-meta"}
	w = call(s.adminProfilesCreate, "POST", "", "admin", profile)
	if w.Code != 201 {
		t.Fatalf("implicit profile default: %d %s", w.Code, w.Body.String())
	}
	var bound string
	if err := db.QueryRow(ctx, `SELECT rule_template_id FROM converter_profiles WHERE name='New'`).Scan(&bound); err != nil || bound != saved.Data.ID {
		t.Fatal("profile not bound to default", err)
	}
	w = call(s.adminRulesSetDefault, "POST", "foreign", "admin", nil)
	if w.Code != 404 {
		t.Fatal("cross-org default accepted")
	}
	w = call(s.adminRulesSetDefault, "POST", "old", "member", nil)
	if w.Code != 403 {
		t.Fatal("member could change default")
	}
	exec(`UPDATE rule_templates SET enabled=false WHERE id='old'`)
	w = call(s.adminRulesSetDefault, "POST", "old", "admin", nil)
	if w.Code != 204 {
		t.Fatalf("set default: %d %s", w.Code, w.Body.String())
	}
	if id, err := store.DefaultID(ctx, "o"); err != nil || id != "old" {
		t.Fatal("set default didn't enable template", err)
	}
	if err := db.QueryRow(ctx, `SELECT rule_template_id FROM converter_profiles WHERE name='New'`).Scan(&bound); err != nil || bound != saved.Data.ID {
		t.Fatal("existing profile binding changed", err)
	}
	in["name"] = "A non-default"
	in["make_default"] = false
	w = call(s.adminRulesImport, "POST", "", "admin", in)
	if w.Code != 201 {
		t.Fatalf("non-default import: %d %s", w.Code, w.Body.String())
	}
	if id, err := store.DefaultID(ctx, "o"); err != nil || id != "old" {
		t.Fatal("unchecked import displaced default", err)
	}
	exec(`UPDATE rule_templates SET enabled=false WHERE id='old'`)
	if id, err := store.DefaultID(ctx, "o"); err != nil || id != saved.Data.ID {
		t.Fatal("disabled default didn't fall back", err)
	}
	in["content"] = "rules: [MATCH,missing]"
	w = call(s.adminRulesImport, "POST", "", "admin", in)
	if w.Code != 400 {
		t.Fatal("invalid import accepted")
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM rule_templates`).Scan(&count); err != nil || count != 4 {
		t.Fatal("invalid import mutated rules", err)
	}
	// Successful large imports must still be editable through the regular API.
	large, err := rules.ImportClash([]byte("rules:\n" + strings.Repeat("  - DOMAIN-SUFFIX,large-example.com,DIRECT\n", 35000) + "  - MATCH,DIRECT\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(large.RulePayload) <= 1<<20 {
		t.Fatal("fixture must exercise the former 1 MiB limit")
	}
	w = call(s.adminRulesUpdate, "PATCH", saved.Data.ID, "admin", map[string]any{"name": "Large editable template", "rule_payload": large.RulePayload})
	if w.Code != 204 {
		t.Fatalf("large template edit: %d %s", w.Code, w.Body.String())
	}
}
