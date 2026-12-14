package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nayaccr/nyasub/internal/setup"
)

func TestSPAFallbackAndStaticHosting(t *testing.T) {
	webRoot := t.TempDir()
	assetsDir := filepath.Join(webRoot, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatalf("mkdir assets: %v", err)
	}
	const spaHTML = "<!doctype html><html><body><div id=\"root\">NyaSub SPA</div></body></html>"
	if err := os.WriteFile(filepath.Join(webRoot, "index.html"), []byte(spaHTML), 0o644); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	if err := os.WriteFile(filepath.Join(assetsDir, "app-hash.js"), []byte("console.log('nya');"), 0o644); err != nil {
		t.Fatalf("write asset: %v", err)
	}

	srv := &Server{
		WebRoot:       webRoot,
		PublicBaseURL: "http://127.0.0.1:8080",
	}
	handler := srv.Handler()

	spaRoutes := []string{
		"/",
		"/setup",
		"/login",
		"/subscription",
		"/nodes",
		"/rules",
		"/admin",
		"/admin/sources",
		"/admin/rules",
		"/admin/profiles",
		"/admin/providers",
		"/admin/integrations",
		"/admin/users",
		"/admin/sync",
		"/admin/audit",
		"/admin/settings",
	}

	for _, route := range spaRoutes {
		req := httptest.NewRequest(http.MethodGet, route, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", route, rec.Code)
		}
		body, _ := io.ReadAll(rec.Result().Body)
		if string(body) != spaHTML {
			t.Fatalf("GET %s expected SPA index.html, got %q", route, string(body))
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Fatalf("GET %s expected Cache-Control no-cache, got %q", route, got)
		}
	}

	// Static hashed asset under /assets/* returns immutable cache header.
	assetReq := httptest.NewRequest(http.MethodGet, "/assets/app-hash.js", nil)
	assetRec := httptest.NewRecorder()
	handler.ServeHTTP(assetRec, assetReq)
	if assetRec.Code != http.StatusOK {
		t.Fatalf("GET /assets/app-hash.js expected 200, got %d", assetRec.Code)
	}
	if got := assetRec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Fatalf("expected immutable Cache-Control on /assets/*, got %q", got)
	}

	// Public rule catalog under /rules/* remains intact and does not fall back to SPA HTML.
	catReq := httptest.NewRequest(http.MethodGet, "/rules/catalog.json", nil)
	catRec := httptest.NewRecorder()
	handler.ServeHTTP(catRec, catReq)
	if catRec.Code != http.StatusOK {
		t.Fatalf("GET /rules/catalog.json expected 200, got %d", catRec.Code)
	}
	if got := catRec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("GET /rules/catalog.json expected CORS *, got %q", got)
	}

	missingRuleReq := httptest.NewRequest(http.MethodGet, "/rules/does-not-exist.json", nil)
	missingRuleRec := httptest.NewRecorder()
	handler.ServeHTTP(missingRuleRec, missingRuleReq)
	if missingRuleRec.Code != http.StatusNotFound {
		t.Fatalf("GET /rules/does-not-exist.json expected 404, got %d", missingRuleRec.Code)
	}

	// Setup API remains 410 Gone when initialized, while unknown /api/* returns JSON 404 (never HTML).
	setupStatusReq := httptest.NewRequest(http.MethodGet, "/api/v1/setup/status", nil)
	setupStatusRec := httptest.NewRecorder()
	handler.ServeHTTP(setupStatusRec, setupStatusReq)
	if setupStatusRec.Code != http.StatusGone {
		t.Fatalf("GET /api/v1/setup/status expected 410, got %d", setupStatusRec.Code)
	}

	unknownAPIReq := httptest.NewRequest(http.MethodGet, "/api/unknown", nil)
	unknownAPIRec := httptest.NewRecorder()
	handler.ServeHTTP(unknownAPIRec, unknownAPIReq)
	if unknownAPIRec.Code != http.StatusNotFound {
		t.Fatalf("GET /api/unknown expected 404, got %d", unknownAPIRec.Code)
	}
	if ct := unknownAPIRec.Header().Get("Content-Type"); !strings.Contains(ct, "problem+json") {
		t.Fatalf("GET /api/unknown expected problem+json, got %q", ct)
	}
}

func TestSetupServerSPAAndStaticAssets(t *testing.T) {
	webRoot := t.TempDir()
	assetsDir := filepath.Join(webRoot, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatalf("mkdir assets: %v", err)
	}
	const spaHTML = "<!doctype html><html><body>Setup SPA</body></html>"
	if err := os.WriteFile(filepath.Join(webRoot, "index.html"), []byte(spaHTML), 0o644); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	if err := os.WriteFile(filepath.Join(assetsDir, "setup.js"), []byte("export default 1;"), 0o644); err != nil {
		t.Fatalf("write setup.js: %v", err)
	}

	setupSrv := &setup.Server{WebRoot: webRoot}
	h := setupSrv.Handler()

	for _, path := range []string{"/", "/setup", "/login"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("setup GET %s expected 200, got %d", path, rec.Code)
		}
		if rec.Body.String() != spaHTML {
			t.Fatalf("setup GET %s expected SPA HTML, got %q", path, rec.Body.String())
		}
	}

	assetRec := httptest.NewRecorder()
	h.ServeHTTP(assetRec, httptest.NewRequest(http.MethodGet, "/assets/setup.js", nil))
	if assetRec.Code != http.StatusOK {
		t.Fatalf("setup GET /assets/setup.js expected 200, got %d", assetRec.Code)
	}

	sessionRec := httptest.NewRecorder()
	h.ServeHTTP(sessionRec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil))
	if sessionRec.Code != http.StatusNotFound {
		t.Fatalf("setup GET /api/v1/auth/session expected 404, got %d", sessionRec.Code)
	}
}
