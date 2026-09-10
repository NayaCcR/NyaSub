package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nayaccr/nyasub/internal/auth"
	"github.com/nayaccr/nyasub/internal/database"
)

type rulePatchSnapshot struct {
	Name, Description, Filter, Transform, Payload string
	Priority, Revision                            int
	Enabled                                       bool
}

func rulePatchFixture(t *testing.T) (*database.DB, func(string, string, any) *httptest.ResponseRecorder, func(string) rulePatchSnapshot) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "rule-patch.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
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
	const payload = `{"format":"clash","groups":[{"name":"Proxy","type":"select","proxies":["DIRECT"],"include_all_nodes":true}],"rules":["DOMAIN-SUFFIX,example.com,Proxy","MATCH,DIRECT"]}`
	exec(`INSERT INTO rule_templates(id,organization_id,name,description,node_filter,node_transform,rule_payload,priority,revision,enabled) VALUES('r','o','Existing','Keep this description',$1,$2,$3,17,9,true)`, `[{"action":"include","field":"protocol","pattern":"vless"}]`, `[{"type":"prefix","value":"Nya "}]`, payload)
	exec(`INSERT INTO rule_templates(id,organization_id,name) VALUES('foreign','other','Foreign')`)
	s := &Server{DB: db}
	call := func(id, role string, payload any) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/rules/"+id, bytes.NewReader(raw))
		r.SetPathValue("id", id)
		r = r.WithContext(context.WithValue(ctx, userKey, auth.User{ID: "u", Role: role}))
		w := httptest.NewRecorder()
		s.adminRulesUpdate(w, r)
		return w
	}
	read := func(id string) rulePatchSnapshot {
		t.Helper()
		var state rulePatchSnapshot
		err := db.QueryRow(ctx, `SELECT name,description,node_filter,node_transform,rule_payload,priority,revision,enabled FROM rule_templates WHERE id=$1`, id).Scan(&state.Name, &state.Description, &state.Filter, &state.Transform, &state.Payload, &state.Priority, &state.Revision, &state.Enabled)
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	return db, call, read
}

func TestRulePatchPreservesOmittedFieldsAndExplicitClearsSQLite(t *testing.T) {
	_, call, read := rulePatchFixture(t)
	want := read("r")
	w := call("r", "admin", map[string]any{"name": " Renamed "})
	if w.Code != http.StatusNoContent {
		t.Fatalf("rename: %d %s", w.Code, w.Body.String())
	}
	want.Name = "Renamed"
	want.Revision++
	if got := read("r"); got != want {
		t.Fatalf("rename changed omitted fields:\ngot %#v\nwant %#v", got, want)
	}
	w = call("r", "admin", map[string]any{"enabled": false})
	if w.Code != http.StatusNoContent {
		t.Fatalf("disable: %d %s", w.Code, w.Body.String())
	}
	want.Enabled = false
	want.Revision++
	if got := read("r"); got != want {
		t.Fatalf("disable changed omitted fields:\ngot %#v\nwant %#v", got, want)
	}
	w = call("r", "admin", map[string]any{
		"description": "", "node_filter": []any{}, "node_transform": []any{},
		"rule_payload": map[string]any{}, "priority": 0, "enabled": true,
	})
	if w.Code != http.StatusNoContent {
		t.Fatalf("explicit clear: %d %s", w.Code, w.Body.String())
	}
	want.Description, want.Filter, want.Transform, want.Payload = "", "[]", "[]", "{}"
	want.Priority, want.Enabled = 0, true
	want.Revision++
	if got := read("r"); got != want {
		t.Fatalf("explicit clear not saved:\ngot %#v\nwant %#v", got, want)
	}
}

func TestRulePatchValidationAndScopeSQLite(t *testing.T) {
	db, call, read := rulePatchFixture(t)
	before := read("r")
	foreign := read("foreign")
	cases := []struct {
		name, id, role string
		body           any
		status         int
	}{
		{"member", "r", "member", map[string]any{"name": "Forbidden"}, http.StatusForbidden},
		{"foreign organization", "foreign", "admin", map[string]any{"name": "Forbidden"}, http.StatusNotFound},
		{"missing template", "missing", "admin", map[string]any{"name": "Missing"}, http.StatusNotFound},
		{"empty name", "r", "admin", map[string]any{"name": " "}, http.StatusBadRequest},
		{"empty Clash rules", "r", "admin", map[string]any{"rule_payload": map[string]any{"format": "clash", "rules": []any{}}}, http.StatusBadRequest},
		{"missing target", "r", "admin", map[string]any{"rule_payload": map[string]any{"format": "clash", "rules": []string{"MATCH,Missing"}}}, http.StatusBadRequest},
		{"cyclic groups", "r", "admin", map[string]any{"rule_payload": json.RawMessage(`{"format":"clash","rules":["MATCH,A"],"groups":[{"name":"A","type":"select","proxies":["B"]},{"name":"B","type":"select","proxies":["A"]}]}`)}, http.StatusBadRequest},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			w := call(test.id, test.role, test.body)
			if w.Code != test.status {
				t.Fatalf("status: %d %s", w.Code, w.Body.String())
			}
			if read("r") != before || read("foreign") != foreign {
				t.Fatal("rejected edit changed rule data or revision")
			}
		})
	}
	var audits int
	if err := db.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE action='rule.update'`).Scan(&audits); err != nil || audits != 0 {
		t.Fatalf("rejected edits logged successful updates: %d %v", audits, err)
	}
}

func TestRulePatchPreservesRoutingOrderSQLite(t *testing.T) {
	_, call, read := rulePatchFixture(t)
	// The editor may warn that rules after MATCH are unreachable. The API must
	// preserve the supplied order instead of changing the user's routing policy.
	ordered := []string{"DOMAIN-SUFFIX,first.example,DIRECT", "MATCH,REJECT", "DOMAIN-SUFFIX,last.example,DIRECT"}
	w := call("r", "admin", map[string]any{"rule_payload": map[string]any{"format": "clash", "rules": ordered, "groups": []any{}}})
	if w.Code != http.StatusNoContent {
		t.Fatalf("routing edit: %d %s", w.Code, w.Body.String())
	}
	var stored struct {
		Rules []string `json:"rules"`
	}
	if err := json.Unmarshal([]byte(read("r").Payload), &stored); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stored.Rules, ordered) {
		t.Fatalf("rule order changed: %v", stored.Rules)
	}
}
