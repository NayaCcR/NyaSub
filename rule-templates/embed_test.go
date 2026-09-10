package ruletemplates_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/nayaccr/nyasub/internal/rules"
	ruletemplates "github.com/nayaccr/nyasub/rule-templates"
)

func TestBundledCatalogAndPayloads(t *testing.T) {
	raw, err := ruletemplates.Files.ReadFile("catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Version   int `json:"version"`
		Templates []struct {
			ID         string `json:"id"`
			PayloadURL string `json:"payload_url"`
			ConfigURL  string `json:"config_url"`
			RuleCount  int    `json:"rule_count"`
			GroupCount int    `json:"group_count"`
		} `json:"templates"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil || catalog.Version != 1 {
		t.Fatalf("invalid catalog: %v", err)
	}
	seen := map[string]bool{}
	local := 0
	for _, entry := range catalog.Templates {
		if entry.ID == "" || seen[entry.ID] {
			t.Fatalf("duplicate/empty id %q", entry.ID)
		}
		seen[entry.ID] = true
		if entry.PayloadURL == "" {
			continue
		}
		local++
		payload, err := ruletemplates.Files.ReadFile(strings.TrimPrefix(entry.PayloadURL, "./"))
		if err != nil {
			t.Fatal(err)
		}
		if err := rules.ValidateRoutingPayload(payload); err != nil {
			t.Fatalf("%s: %v", entry.ID, err)
		}
		parsed, err := rules.ParseRoutingPayload(payload)
		if err != nil || parsed == nil {
			t.Fatalf("%s: invalid payload", entry.ID)
		}
		if len(parsed.Rules) != entry.RuleCount || len(parsed.Groups) != entry.GroupCount {
			t.Fatalf("%s: wrong metadata counts", entry.ID)
		}
		config, err := ruletemplates.Files.ReadFile(strings.TrimPrefix(entry.ConfigURL, "./"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(config), "[custom]") || strings.Count(string(config), "\nruleset=") > 64 || !reflect.DeepEqual(decodeINIRules(t, string(config)), parsed.Rules) {
			t.Fatalf("%s: missing ordered inline rules", entry.ID)
		}
		// The public payload schema is deliberately restricted to routing. This
		// rejects accidental exports of full source subscriptions and listeners.
		var object map[string]json.RawMessage
		_ = json.Unmarshal(payload, &object)
		for key := range object {
			if key != "format" && key != "rules" && key != "groups" && key != "provenance" {
				t.Fatalf("%s: unexpected public field %s", entry.ID, key)
			}
		}
	}
	if local != 4 || !seen["airport-default"] {
		t.Fatalf("expected four source templates including current default; got %d", local)
	}
}

func decodeINIRules(t *testing.T, config string) []string {
	t.Helper()
	var result []string
	for _, line := range strings.Split(config, "\n") {
		if !strings.HasPrefix(line, "ruleset=") {
			continue
		}
		policy, body, ok := strings.Cut(strings.TrimPrefix(line, "ruleset="), ",")
		if !ok {
			t.Fatal("invalid ruleset")
		}
		var unpacked []string
		if strings.HasPrefix(body, "[]") {
			unpacked = []string{strings.TrimPrefix(body, "[]")}
		} else {
			if !strings.HasPrefix(body, "data:text/plain;base64,") || !strings.HasSuffix(body, ",86400") {
				t.Fatal("unexpected ruleset dependency")
			}
			data, err := base64.RawURLEncoding.DecodeString(strings.TrimSuffix(strings.TrimPrefix(body, "data:text/plain;base64,"), ",86400"))
			if err != nil {
				t.Fatal(err)
			}
			unpacked = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		}
		for _, rule := range unpacked {
			if rule == "FINAL" {
				result = append(result, "MATCH,"+policy)
				continue
			}
			parts := strings.Split(rule, ",")
			if len(parts) < 2 || len(parts) > 3 {
				t.Fatal("invalid data ruleset rule")
			}
			normalized := parts[0] + "," + parts[1] + "," + policy
			if len(parts) == 3 {
				normalized += "," + parts[2]
			}
			result = append(result, normalized)
		}
	}
	return result
}

func TestPublicRulesHTTP(t *testing.T) {
	handler := ruletemplates.Handler()
	get := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Origin", "https://converter.example")
		handler.ServeHTTP(w, r)
		return w
	}
	w := get("GET", "/rules/catalog.json")
	if w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(w.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("public catalog unavailable: %d", w.Code)
	}
	if w.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatal("public rules must not allow cookies")
	}
	r := httptest.NewRequest("GET", "/rules/catalog.json", nil)
	r.Header.Set("If-None-Match", w.Header().Get("ETag"))
	cached := httptest.NewRecorder()
	handler.ServeHTTP(cached, r)
	if cached.Code != http.StatusNotModified {
		t.Fatal("missing cache revalidation")
	}
	for _, path := range []string{"/rules/", "/rules/payloads", "/rules/missing.json", "/rules/../data/nyasub.db", "/rules/embed.go"} {
		if w := get("GET", path); w.Code != 404 {
			t.Fatalf("unexpected asset %s: %d", path, w.Code)
		}
	}
	if w := get("HEAD", "/rules/catalog.json"); w.Code != 200 || w.Body.Len() != 0 {
		t.Fatal("HEAD should have no body")
	}
	if w := get("OPTIONS", "/rules/catalog.json"); w.Code != 204 {
		t.Fatal("preflight failed")
	}
	if w := get("POST", "/rules/catalog.json"); w.Code != 405 {
		t.Fatal("public catalog is read-only")
	}
}
