package subconverter

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/provider"
	"github.com/nayaccr/nyasub/internal/source/normalize"
)

func testRoutingRequest() provider.Request {
	return provider.Request{
		TargetFormat: "clash",
		Nodes:        []normalize.Node{{Name: "HK [1]+", Protocol: "ss", Server: "node.example.test", Port: 443, Options: map[string]any{"cipher": "aes-128-gcm", "password": "test-node-password"}}},
		RulePayload:  json.RawMessage(`{"format":"clash","rules":["DOMAIN-SUFFIX,example.org,Proxy","IP-CIDR,192.168.0.0/16,DIRECT,no-resolve","MATCH,Proxy"]}`),
		Groups:       json.RawMessage("[{\"name\":\"Proxy\",\"type\":\"select\",\"nodes\":[\"Auto\",\"HK [1]+\",\"DIRECT\"]},{\"name\":\"Auto\",\"type\":\"url-test\",\"nodes\":[\"HK [1]+\"],\"url\":\"https://www.gstatic.com/generate_204\",\"interval\":300,\"tolerance\":50}]"),
		Parameters:   json.RawMessage(`{"udp":"true"}`),
	}
}

const convertedRouting = `proxies:
  - {name: "HK [1]+", type: ss, server: node.example.test, port: 443, cipher: aes-128-gcm, password: test-node-password}
proxy-groups:
  - {name: Proxy, type: select, proxies: [Auto, "HK [1]+", DIRECT]}
  - {name: Auto, type: url-test, proxies: ["HK [1]+"], url: "https://www.gstatic.com/generate_204", interval: 300, tolerance: 50}
rules:
  - DOMAIN-SUFFIX,example.org,Proxy
  - IP-CIDR,192.168.0.0/16,DIRECT,no-resolve
  - MATCH,Proxy
`

func TestImportedRoutingConfigPreservesOrderAndEscapesNodeMatchers(t *testing.T) {
	routing, err := buildImportedRouting(testRoutingRequest())
	if err != nil {
		t.Fatal(err)
	}
	want := "[custom]\nenable_rule_generator=true\noverwrite_original_rules=true\n" +
		"add_emoji=false\nremove_old_emoji=false\nrename=^(.+)$@$1\n" +
		"custom_proxy_group=Proxy`select`[]Auto`^HK \\[1\\]\\+$`[]DIRECT\n" +
		"custom_proxy_group=Auto`url-test`^HK \\[1\\]\\+$`https://www.gstatic.com/generate_204`300,,50\n" +
		"ruleset=Proxy,[]DOMAIN-SUFFIX,example.org\n" +
		"ruleset=DIRECT,[]IP-CIDR,192.168.0.0/16,no-resolve\n" +
		"ruleset=Proxy,[]FINAL\n"
	if string(routing.config) != want {
		t.Fatalf("unexpected external config:\n%s", routing.config)
	}
	if err := routing.validateResponse("clash", []byte(convertedRouting)); err != nil {
		t.Fatal(err)
	}
}

func TestImportedRoutingHandlesFullAirportRuleCount(t *testing.T) {
	input := testRoutingRequest()
	rules := make([]string, 9816)
	for i := range rules {
		policy := []string{"Proxy", "DIRECT", "REJECT"}[(i/1024)%3]
		rules[i] = fmt.Sprintf("DOMAIN,site-%d.example,%s", i, policy)
	}
	rules[1023] = "IP-CIDR,192.168.0.0/16,Proxy,no-resolve"
	rules[1024] = "IP-CIDR6,fc00::/7,DIRECT,no-resolve"
	rules[len(rules)-1] = "MATCH,Proxy"
	input.RulePayload, _ = json.Marshal(map[string]any{"format": "clash", "rules": rules})
	routing, err := buildImportedRouting(input)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(routing.config), "\nruleset=") != 11 || !strings.HasSuffix(string(routing.config), "ruleset=Proxy,[]FINAL\n") {
		t.Fatal("large imported template was truncated or reordered")
	}
	if decoded := decodeImportedRulesets(t, routing.config); !reflect.DeepEqual(decoded, rules) {
		t.Fatal("packed rules changed order, policy or no-resolve")
	}
	if !reflect.DeepEqual(routing.rules, rules) {
		t.Fatal("packing changed semantic rules used to validate the response")
	}
	base := strings.Split(convertedRouting, "\nrules:")[0]
	output := base + "\nrules:\n  - " + strings.Join(rules, "\n  - ") + "\n"
	if err := routing.validateResponse("clash", []byte(output)); err != nil {
		t.Fatal(err)
	}
	if err := routing.validateResponse("clash", []byte(strings.Replace(output, "  - "+rules[1023]+"\n", "", 1))); err == nil {
		t.Fatal("truncated packed response was accepted")
	}
}

// Decode using the backend's first-comma/last-comma INI binding. This catches a
// missing interval that would silently remove the actual base64 content.
func decodeImportedRulesets(t *testing.T, config []byte) []string {
	t.Helper()
	var rules []string
	for _, line := range strings.Split(string(config), "\n") {
		if !strings.HasPrefix(line, "ruleset=") {
			continue
		}
		policy, value, _ := strings.Cut(strings.TrimPrefix(line, "ruleset="), ",")
		var content string
		if strings.HasPrefix(value, "[]") {
			content = strings.TrimPrefix(value, "[]")
		} else {
			last := strings.LastIndex(value, ",")
			if last < 0 || value[last+1:] != "86400" {
				t.Fatal("data ruleset is missing explicit interval")
			}
			const prefix = "data:text/plain;base64,"
			if !strings.HasPrefix(value[:last], prefix) {
				t.Fatal("packed rules would trigger an external fetch")
			}
			decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(value[:last], prefix))
			if err != nil {
				t.Fatal(err)
			}
			content = strings.TrimSuffix(string(decoded), "\n")
		}
		for _, rule := range strings.Split(content, "\n") {
			if rule == "FINAL" {
				rules = append(rules, "MATCH,"+policy)
				continue
			}
			parts := strings.Split(rule, ",")
			if len(parts) < 2 || len(parts) > 3 || len(parts) == 3 && parts[2] != "no-resolve" {
				t.Fatalf("invalid packed basic rule: %q", rule)
			}
			result := parts[0] + "," + parts[1] + "," + policy
			if len(parts) == 3 {
				result += ",no-resolve"
			}
			rules = append(rules, result)
		}
	}
	return rules
}

func TestImportedRoutingPackingPreservesPolicyBoundariesAndFinal(t *testing.T) {
	for _, count := range []int{64, 65, 130} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			input := testRoutingRequest()
			rules := make([]string, count)
			for i := range rules {
				policy := []string{"Proxy", "DIRECT"}[i%2]
				rules[i] = fmt.Sprintf("DOMAIN,rule-%d.example,%s", i, policy)
			}
			// A FINAL rule must remain separate even in the middle of a run.
			rules[count/2] = "FINAL,Proxy"
			input.RulePayload, _ = json.Marshal(map[string]any{"format": "clash", "rules": rules})
			routing, err := buildImportedRouting(input)
			if err != nil {
				t.Fatal(err)
			}
			rules[count/2] = "MATCH,Proxy"
			if !reflect.DeepEqual(decodeImportedRulesets(t, routing.config), rules) || !reflect.DeepEqual(routing.rules, rules) {
				t.Fatal("nonadjacent policies or FINAL were reordered")
			}
			packed := strings.Contains(string(routing.config), "data:text/plain;base64,")
			if packed != (count > 64) {
				t.Fatal("packing threshold changed")
			}
		})
	}
}

func TestImportedRoutingRejectsUnsupportedAndUnsafeData(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*provider.Request)
	}{
		{"rule provider", func(r *provider.Request) {
			r.RulePayload = json.RawMessage(`{"format":"clash","rules":["MATCH,DIRECT"],"rule-providers":{"private":{"url":"https://upstream.invalid/token"}}}`)
		}},
		{"rule set", func(r *provider.Request) {
			r.RulePayload = json.RawMessage(`{"format":"clash","rules":["RULE-SET,private,Proxy"]}`)
		}},
		{"logical rule", func(r *provider.Request) {
			r.RulePayload = json.RawMessage(`{"format":"clash","rules":["AND,((DOMAIN,a.example),(DOMAIN,b.example)),Proxy"]}`)
		}},
		{"empty rules", func(r *provider.Request) { r.RulePayload = json.RawMessage(`{"format":"clash","rules":[]}`) }},
		{"unknown policy", func(r *provider.Request) {
			r.RulePayload = json.RawMessage(`{"format":"clash","rules":["MATCH,Missing"]}`)
		}},
		{"newline", func(r *provider.Request) { r.Nodes[0].Name = "HK\nclash_rule_base=other" }},
		{"backtick", func(r *provider.Request) { r.Nodes[0].Name = "HK`[]REJECT" }},
		{"template expression", func(r *provider.Request) { r.Nodes[0].Name = "{{ local.value }}" }},
		{"import directive", func(r *provider.Request) {
			r.Groups = json.RawMessage("[{\"name\":\"!!import:https://private.invalid\",\"type\":\"select\",\"nodes\":[\"DIRECT\"]}]")
		}},
		{"missing member", func(r *provider.Request) {
			r.Groups = json.RawMessage(`[{"name":"Proxy","type":"select","nodes":["Unavailable"]}]`)
		}},
		{"self reference", func(r *provider.Request) {
			r.Groups = json.RawMessage(`[{"name":"Proxy","type":"select","nodes":["Proxy"]}]`)
		}},
		{"empty member list", func(r *provider.Request) { r.Groups = json.RawMessage(`[{"name":"Proxy","type":"select","nodes":[]}]`) }},
		{"name collision", func(r *provider.Request) { r.Nodes = append(r.Nodes, r.Nodes[0]) }},
		{"unsupported option", func(r *provider.Request) {
			r.RulePayload = json.RawMessage(`{"format":"clash","rules":["IP-CIDR,10.0.0.0/8,DIRECT,src"]}`)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := testRoutingRequest()
			test.change(&input)
			if _, err := buildImportedRouting(input); err == nil {
				t.Fatal("unsafe or unsupported template was accepted")
			}
		})
	}
}

func TestImportedRoutingResponseRejectsIgnoredOrTruncatedTemplate(t *testing.T) {
	routing, err := buildImportedRouting(testRoutingRequest())
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		"proxies: []\nrules: [MATCH,DIRECT]",
		strings.Replace(convertedRouting, "  - IP-CIDR,192.168.0.0/16,DIRECT,no-resolve\n", "", 1),
		strings.Replace(convertedRouting, "DOMAIN-SUFFIX,example.org,Proxy", "DOMAIN-SUFFIX,example.org,DIRECT", 1),
		strings.Replace(convertedRouting, "name: Auto,", "name: Missing,", 1),
		strings.Replace(convertedRouting, `proxies: [Auto, "HK [1]+", DIRECT]`, `proxies: [DIRECT]`, 1),
		strings.Replace(convertedRouting, "interval: 300", "interval: 600", 1),
	} {
		if err := routing.validateResponse("clash", []byte(body)); err == nil {
			t.Fatal("ignored/modified imported routing template was accepted")
		}
	}
}

func TestImportedRoutingRejectsConflictingConfigBeforeCreatingTicket(t *testing.T) {
	for _, parameters := range []string{`{"config":"https://custom.example/config.ini"}`, `{"emoji":"true"}`, `{"append_type":"true"}`, `{"list":"true"}`, `{"rename":"a@b"}`} {
		input := testRoutingRequest()
		input.Parameters = json.RawMessage(parameters)
		configured := provider.Provider{ID: "test", Enabled: true, Endpoint: "https://converter.invalid", Visibility: "private", PrivacyLevel: "local"}
		// A conflict must be caught without accessing either network or DB.
		if _, err := (&Client{}).Convert(context.Background(), configured, input); err == nil || !strings.Contains(err.Error(), "conflicts") {
			t.Fatalf("expected conflict, received %v", err)
		}
	}
}

func TestImportedRoutingRejectsOtherTargetsBeforeCreatingTicket(t *testing.T) {
	for _, target := range []string{"singbox", "surge", "surfboard", "loon", "quan", "quanx", "mellow", "v2ray", "mixed", "auto"} {
		t.Run(target, func(t *testing.T) {
			input := testRoutingRequest()
			input.TargetFormat = target
			configured := provider.Provider{ID: "test", Enabled: true, Endpoint: "https://converter.invalid", Visibility: "private", PrivacyLevel: "local"}
			if _, err := (&Client{}).Convert(context.Background(), configured, input); err == nil || !strings.Contains(err.Error(), "only supports clash") {
				t.Fatalf("expected unsupported imported routing target, received %v", err)
			}
			// Target overrides cannot bypass the same validation.
			input.TargetFormat = "clash-meta"
			input.Parameters, _ = json.Marshal(map[string]string{"target": target})
			if _, err := (&Client{}).Convert(context.Background(), configured, input); err == nil || !strings.Contains(err.Error(), "only supports clash") {
				t.Fatalf("target parameter bypassed validation: %v", err)
			}
			routing, err := buildImportedRouting(input)
			if err != nil {
				t.Fatal(err)
			}
			if err := routing.validateResponse(target, []byte(convertedRouting)); err == nil {
				t.Fatal("unsupported target bypassed response validation")
			}
		})
	}
}

func testConverterClient(t *testing.T) *Client {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "converter.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err = database.Migrate(ctx, db, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`INSERT INTO users(id,username,password_hash,role,status) VALUES('user','test','test','super_admin','active')`,
		`INSERT INTO organizations(id,name,owner_id) VALUES('org','Test','user')`,
		`INSERT INTO converter_providers(id,organization_id,name,type,endpoint) VALUES('converter','org','Test','subconverter','http://unused.invalid')`,
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	box, err := crypto.NewBox("01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	return New(db, box, "")
}

func TestConvertImportsRulesThroughBoundedSQLiteBridgeTickets(t *testing.T) {
	client := testConverterClient(t)
	bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		isRules := strings.HasPrefix(r.URL.Path, "/internal/converter-rules/")
		prefix := "/internal/converter-input/"
		if isRules {
			prefix = "/internal/converter-rules/"
		}
		body, err := client.Redeem(r.Context(), strings.TrimPrefix(r.URL.Path, prefix), isRules)
		if err != nil {
			http.Error(w, err.Error(), http.StatusGone)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write(body)
	}))
	defer bridge.Close()
	client.PublicBaseURL = bridge.URL
	var configURL string
	converter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		configURL = query.Get("config")
		if r.URL.Path != "/sub" || query.Get("udp") != "true" || query.Get("emoji") != "false" {
			t.Errorf("unexpected conversion request")
		}
		if query.Get("target") != "clash" || query.Get("new_name") != "true" {
			t.Errorf("clash-meta was not mapped to the official SubConverter target")
		}
		if strings.Contains(r.URL.RawQuery, "test-node-password") || strings.Contains(r.URL.RawQuery, "node.example.test") || r.Header.Get("Authorization") != "" {
			t.Error("conversion request leaked credentials instead of bridge URLs")
		}
		for _, item := range []struct{ link, prefix string }{{query.Get("url"), "/internal/converter-input/"}, {configURL, "/internal/converter-rules/"}} {
			if !strings.HasPrefix(item.link, bridge.URL+item.prefix) {
				t.Errorf("converter received an unexpected input URL")
				return
			}
			response, err := http.Get(item.link)
			if err != nil {
				t.Error(err)
				return
			}
			body, _ := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if response.StatusCode != http.StatusOK {
				t.Errorf("bridge status %d", response.StatusCode)
			}
			if item.prefix == "/internal/converter-rules/" {
				if !strings.HasPrefix(string(body), "[custom]\n") || !strings.Contains(string(body), "ruleset=DIRECT,[]IP-CIDR,192.168.0.0/16,no-resolve\n") || !strings.HasSuffix(string(body), "ruleset=Proxy,[]FINAL\n") {
					t.Error("bridge did not provide ordered SubConverter rules")
				}
			} else {
				decoded, err := base64.StdEncoding.DecodeString(string(body))
				if err != nil || !strings.HasPrefix(string(decoded), "ss://") {
					t.Error("bridge did not provide serialized nodes")
				}
			}
		}
		_, _ = io.WriteString(w, convertedRouting)
	}))
	defer converter.Close()
	configured := provider.Provider{ID: "converter", Endpoint: converter.URL, Enabled: true, Visibility: "private", PrivacyLevel: "local", APIKey: "must-not-expand-api-key-scope"}
	input := testRoutingRequest()
	input.TargetFormat = "clash-meta"
	result, err := client.Convert(context.Background(), configured, input)
	if err != nil {
		t.Fatal(err)
	}
	if string(result.Body) != convertedRouting {
		t.Fatal("unexpected converted subscription")
	}
	third, err := http.Get(configURL)
	if err != nil {
		t.Fatal(err)
	}
	_ = third.Body.Close()
	if third.StatusCode != http.StatusGone {
		t.Fatal("ticket was reusable after both converter inputs were consumed")
	}
}

func TestExistingTemplateKeepsExternalConfig(t *testing.T) {
	client := testConverterClient(t)
	client.PublicBaseURL = "https://nyasub.example.test"
	converter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("config") != "https://custom.example/config.ini" {
			t.Error("existing external config was changed")
		}
		if r.URL.Query().Get("target") != "clash" || r.URL.Query().Get("new_name") != "true" {
			t.Error("clash-meta alias was not mapped for an existing template")
		}
		_, _ = io.WriteString(w, "existing conversion result")
	}))
	defer converter.Close()
	input := testRoutingRequest()
	input.TargetFormat = "clash-meta"
	input.RulePayload = json.RawMessage(`{}`)
	input.Parameters = json.RawMessage(`{"config":"https://custom.example/config.ini"}`)
	configured := provider.Provider{ID: "converter", Endpoint: converter.URL, Enabled: true, Visibility: "private", PrivacyLevel: "local"}
	if _, err := client.Convert(context.Background(), configured, input); err != nil {
		t.Fatal(err)
	}
}
