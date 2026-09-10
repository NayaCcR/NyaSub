package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/nayaccr/nyasub/internal/auth"
	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/jobs"
	"github.com/nayaccr/nyasub/internal/source"
)

func TestPanelSourceImportAndProfileSelectionSQLite(t *testing.T) {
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
	exec(`INSERT INTO users(id,username,password_hash,role) VALUES('u','admin','hash','admin')`)
	exec(`INSERT INTO organizations(id,name) VALUES('o','Org'),('other','Other')`)
	exec(`INSERT INTO organization_members(organization_id,user_id,role) VALUES('o','u','admin')`)
	exec(`INSERT INTO converter_providers(id,organization_id,name,type,endpoint) VALUES('p','o','Provider','custom_http','https://converter.example')`)
	exec(`INSERT INTO rule_templates(id,organization_id,name) VALUES('r','o','Default'),('foreign','other','Foreign')`)
	server := &Server{DB: db, Box: box, Sources: source.NewService(db, box), Jobs: &jobs.Service{DB: db}}
	call := func(handler http.HandlerFunc, method, id, role string, payload any) *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(payload)
		request := httptest.NewRequest(method, "/api/v1/test", bytes.NewReader(raw))
		request.SetPathValue("id", id)
		request = request.WithContext(context.WithValue(ctx, userKey, auth.User{ID: "u", Role: role}))
		response := httptest.NewRecorder()
		handler(response, request)
		return response
	}
	response := call(server.adminSourcesCreate, "POST", "", "admin", map[string]any{"name": "Remote", "url": "https://source.example/sub", "type": "auto"})
	if response.Code != 201 {
		t.Fatalf("source import: %d %s", response.Code, response.Body.String())
	}
	var created struct {
		Data struct {
			ID         string `json:"id"`
			JobID      string `json:"job_id"`
			SyncStatus string `json:"sync_status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Data.JobID == "" || created.Data.SyncStatus != "pending" {
		t.Fatalf("import not queued: %s", response.Body.String())
	}
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM user_source_assignments WHERE user_id='u' AND source_id=$1`, created.Data.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("import not assigned to creator", err)
	}
	profile := map[string]any{"name": "Japan", "provider_id": "p", "rule_template_id": "r", "target_format": "clash-meta", "parameters": map[string]any{}, "selection": map[string]any{"source_ids": []string{created.Data.ID}, "groups": []string{"JP"}}}
	response = call(server.adminProfilesCreate, "POST", "", "admin", profile)
	if response.Code != 201 {
		t.Fatalf("profile create: %d %s", response.Code, response.Body.String())
	}
	var profileID struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(response.Body.Bytes(), &profileID)
	response = call(server.adminProfilesList, "GET", "", "admin", nil)
	if response.Code != 200 || !bytes.Contains(response.Body.Bytes(), []byte(`"JP"`)) {
		t.Fatalf("profile list selection: %d %s", response.Code, response.Body.String())
	}
	exec(`UPDATE converter_profiles SET parameters=$2,short_link_enabled=true WHERE id=$1`, profileID.Data.ID, []byte(`{"udp":true}`))
	// PATCH omission preserves selection, converter parameters and short links.
	response = call(server.adminProfilesUpdate, "PATCH", profileID.Data.ID, "admin", map[string]any{"name": "Renamed"})
	if response.Code != 204 {
		t.Fatalf("profile patch: %d %s", response.Code, response.Body.String())
	}
	var selection []byte
	if err := db.QueryRow(ctx, `SELECT selection FROM converter_profiles WHERE id=$1`, profileID.Data.ID).Scan(&selection); err != nil || !bytes.Contains(selection, []byte("JP")) {
		t.Fatalf("selection lost: %s %v", selection, err)
	}
	var parameters []byte
	var shortLink bool
	if err := db.QueryRow(ctx, `SELECT parameters,short_link_enabled FROM converter_profiles WHERE id=$1`, profileID.Data.ID).Scan(&parameters, &shortLink); err != nil || !shortLink || !bytes.Contains(parameters, []byte("udp")) {
		t.Fatalf("omitted configuration lost: params=%s short=%v err=%v", parameters, shortLink, err)
	}
	response = call(server.adminProfilesUpdate, "PATCH", profileID.Data.ID, "admin", map[string]any{"rule_template_id": "foreign"})
	if response.Code != 400 {
		t.Fatal("cross-organization rule accepted")
	}
	response = call(server.adminProfilesUpdate, "PATCH", profileID.Data.ID, "admin", map[string]any{"selection": map[string]any{"source_ids": []string{"missing"}}})
	if response.Code != 400 {
		t.Fatal("missing source accepted")
	}
	response = call(server.adminNodesCreate, "POST", "", "member", map[string]any{})
	if response.Code != 403 {
		t.Fatal("member can manage credentials")
	}
	if _, err := server.loadProvider(ctx, "p"); err != nil {
		t.Fatalf("SQLite provider details unavailable: %v", err)
	}
}
