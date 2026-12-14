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
	"time"

	"github.com/nayaccr/nyasub/internal/auth"
	"github.com/nayaccr/nyasub/internal/config"
	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/integration/shlink"
	"github.com/nayaccr/nyasub/internal/provider"
)

func TestAdminEnhancementsSQLite(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(tmpDir, "enhancements.db"), 1)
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
	adminHash, err := auth.HashPassword("initial-password-1")
	if err != nil {
		t.Fatal(err)
	}
	memberHash, err := auth.HashPassword("member-password-1")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(id,username,password_hash,role,status) VALUES('u-admin','admin',$1,'admin','active'),('u-member','member',$2,'member','active')`, adminHash, memberHash)
	exec(`INSERT INTO organizations(id,name) VALUES('org-1','Org1'),('org-2','Org2')`)
	exec(`INSERT INTO organization_members(organization_id,user_id,role) VALUES('org-1','u-admin','admin'),('org-1','u-member','member')`)
	exec(`INSERT INTO converter_providers(id,organization_id,name,type,endpoint,visibility) VALUES('p-org1','org-1','Local','custom_http','https://p1.example','organization'),('p-org2','org-2','Foreign','custom_http','https://p2.example','organization')`)

	shlinkStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"pass"}`))
	}))
	defer shlinkStub.Close()

	cfgPath := filepath.Join(tmpDir, "config.yaml")
	cfg := config.Config{
		HTTP:     config.HTTP{Address: ":8080", PublicBaseURL: "http://127.0.0.1:8080"},
		Database: config.Database{Driver: "sqlite", URL: "sqlite://./test.db"},
		Security: config.Security{MasterKey: "01234567890123456789012345678901", CookieKey: "abcdef"},
		Sync:     config.Sync{Cron: "0 0 * * *", Timezone: "UTC", Concurrent: 2},
		Cache:    config.Cache{FreshFor: 10 * time.Minute, StaleFor: 72 * time.Hour},
		Probe:    config.Probe{CorePath: "/usr/bin/mihomo", WorkDir: "data/probes"},
	}
	sessions := &auth.Sessions{DB: db, Box: box}
	server := &Server{
		DB:            db,
		Box:           box,
		Sessions:      sessions,
		Providers:     provider.NewRegistry(),
		Shlink:        shlink.New(),
		PublicBaseURL: cfg.HTTP.PublicBaseURL,
		Config:        cfg,
		ConfigPath:    cfgPath,
	}

	call := func(handler http.HandlerFunc, method, id string, user auth.User, payload any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		var body *bytes.Reader
		if payload != nil {
			raw, _ := json.Marshal(payload)
			body = bytes.NewReader(raw)
		} else {
			body = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, "/api/v1/test", body)
		req.SetPathValue("id", id)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		req = req.WithContext(context.WithValue(ctx, userKey, user))
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec
	}

	adminUser := auth.User{ID: "u-admin", Username: "admin", Role: "admin", Status: "active"}
	memberUser := auth.User{ID: "u-member", Username: "member", Role: "member", Status: "active"}

	// 1. User update on SQLite (verifies ::user_role / ::user_status and UPDATE rewrite) + session revocation
	memberCookie, _, err := sessions.Login(ctx, "member", "member-password-1")
	if err != nil {
		t.Fatalf("member login failed: %v", err)
	}
	// Self-disable should be rejected
	res := call(server.adminUsersUpdate, "PATCH", "u-admin", adminUser, map[string]any{"status": "disabled"})
	if res.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when disabling self, got %d %s", res.Code, res.Body.String())
	}
	// Updating member role & disabling revokes active sessions
	res = call(server.adminUsersUpdate, "PATCH", "u-member", adminUser, map[string]any{"role": "guest", "status": "disabled"})
	if res.Code != http.StatusNoContent {
		t.Fatalf("adminUsersUpdate on sqlite failed: %d %s", res.Code, res.Body.String())
	}
	if _, err := sessions.Resolve(ctx, memberCookie); err == nil {
		t.Fatal("expected disabled user's session to be revoked")
	}

	// 2. Self-service password change keeps current session and revokes other sessions
	adminCookieKeep, _, err := sessions.Login(ctx, "admin", "initial-password-1")
	if err != nil {
		t.Fatal(err)
	}
	adminCookieDrop, _, err := sessions.Login(ctx, "admin", "initial-password-1")
	if err != nil {
		t.Fatal(err)
	}
	// Wrong current password rejected
	res = call(server.changePassword, "POST", "", adminUser, map[string]any{"current_password": "wrong", "new_password": "new-password-2"}, &http.Cookie{Name: sessionCookie, Value: adminCookieKeep})
	if res.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for wrong current password, got %d", res.Code)
	}
	// Valid password change succeeds
	res = call(server.changePassword, "POST", "", adminUser, map[string]any{"current_password": "initial-password-1", "new_password": "new-password-2"}, &http.Cookie{Name: sessionCookie, Value: adminCookieKeep})
	if res.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for password change, got %d %s", res.Code, res.Body.String())
	}
	if _, err := sessions.Resolve(ctx, adminCookieKeep); err != nil {
		t.Fatalf("expected current session to remain valid: %v", err)
	}
	if _, err := sessions.Resolve(ctx, adminCookieDrop); err == nil {
		t.Fatal("expected other session to be revoked after password change")
	}
	if _, _, err := sessions.Login(ctx, "admin", "new-password-2"); err != nil {
		t.Fatalf("expected login with new password to succeed: %v", err)
	}

	// 3. Provider list reports accurate api_key_configured, cross-org test blocked, delete disables
	res = call(server.adminProvidersList, "GET", "", adminUser, nil)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"api_key_configured":false`) {
		t.Fatalf("expected api_key_configured:false for keyless provider, got %d %s", res.Code, res.Body.String())
	}
	res = call(server.adminProvidersTest, "POST", "p-org2", adminUser, nil)
	if res.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when testing foreign org provider, got %d %s", res.Code, res.Body.String())
	}
	res = call(server.adminProvidersDelete, "DELETE", "p-org1", adminUser, nil)
	if res.Code != http.StatusNoContent {
		t.Fatalf("expected 204 when disabling provider, got %d %s", res.Code, res.Body.String())
	}
	var providerEnabled bool
	if err := db.QueryRow(ctx, `SELECT enabled FROM converter_providers WHERE id='p-org1'`).Scan(&providerEnabled); err != nil || providerEnabled {
		t.Fatalf("expected provider to be disabled, enabled=%v err=%v", providerEnabled, err)
	}

	// 4. Shlink full CRUD + testing disabled integration
	disabled := false
	res = call(server.adminShortlinksCreate, "POST", "", adminUser, map[string]any{
		"name": "Shlink", "endpoint": shlinkStub.URL, "api_key": "secret-key", "enabled": &disabled,
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("shortlink create failed: %d %s", res.Code, res.Body.String())
	}
	var createdShlink struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &createdShlink); err != nil {
		t.Fatal(err)
	}
	// Can test disabled shortlink in same org
	res = call(server.adminShortlinksTest, "POST", createdShlink.Data.ID, adminUser, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200 testing disabled shortlink, got %d %s", res.Code, res.Body.String())
	}
	// Update shortlink
	enabled := true
	res = call(server.adminShortlinksUpdate, "PATCH", createdShlink.Data.ID, adminUser, map[string]any{
		"name": "Shlink Updated", "enabled": &enabled,
	})
	if res.Code != http.StatusNoContent {
		t.Fatalf("shortlink update failed: %d %s", res.Code, res.Body.String())
	}
	// Delete shortlink
	res = call(server.adminShortlinksDelete, "DELETE", createdShlink.Data.ID, adminUser, nil)
	if res.Code != http.StatusNoContent {
		t.Fatalf("shortlink delete failed: %d %s", res.Code, res.Body.String())
	}

	// 5. Settings GET/PATCH validation + audit redaction of redis_url
	res = call(server.adminSettings, "GET", "", adminUser, nil)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"probe"`) || !strings.Contains(res.Body.String(), `"secure_cookies"`) {
		t.Fatalf("settings GET missing probe/security: %d %s", res.Code, res.Body.String())
	}
	res = call(server.adminSettingsUpdate, "PATCH", "", adminUser, map[string]any{"public_base_url": "ftp://bad.example"})
	if res.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid URL scheme, got %d", res.Code)
	}
	res = call(server.adminSettingsUpdate, "PATCH", "", adminUser, map[string]any{"concurrent": 99})
	if res.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for out-of-range concurrent, got %d", res.Code)
	}
	redisOn := true
	res = call(server.adminSettingsUpdate, "PATCH", "", adminUser, map[string]any{
		"public_base_url": "https://sub.example.com/",
		"concurrent":      4,
		"timezone":        "UTC",
		"fresh_for":       "15m",
		"stale_for":       "48h",
		"redis_enabled":   &redisOn,
		"redis_url":       "redis://:super-secret-redis-pass@127.0.0.1:6379/0",
	})
	if res.Code != http.StatusOK {
		t.Fatalf("settings update failed: %d %s", res.Code, res.Body.String())
	}
	var auditMeta string
	if err := db.QueryRow(ctx, `SELECT metadata FROM audit_logs WHERE action='settings.update' ORDER BY occurred_at DESC LIMIT 1`).Scan(&auditMeta); err != nil {
		t.Fatalf("audit log query failed: %v", err)
	}
	if strings.Contains(auditMeta, "super-secret-redis-pass") {
		t.Fatalf("redis secret leaked into audit log: %s", auditMeta)
	}
	// Member cannot access admin settings
	res = call(server.adminSettings, "GET", "", memberUser, nil)
	if res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member settings access, got %d", res.Code)
	}
}
