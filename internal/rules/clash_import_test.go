package rules

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/nayaccr/nyasub/internal/source/normalize"
)

const exampleClash = `port: 7890
secret: private-controller-key
dns:
  nameserver: [https://private-dns.example/query]
proxies:
  - {name: 香港 A, type: trojan, server: private-server.example, password: private-node-key, port: 443}
  - {name: 日本 B, type: vless, server: private-server-b.example, uuid: private-uuid, port: 443}
  - {name: 专线 C, type: ss, server: private-server-c.example, password: other-private-key, port: 443}
proxy-groups:
  - name: 全球
    type: select
    proxies: [自动, 香港 A, 日本 B, 专线 C, DIRECT]
  - name: 自动
    type: url-test
    proxies: [香港 A, 日本 B, 专线 C]
    url: https://www.gstatic.com/generate_204
    interval: 300
    tolerance: 50
  - name: 日本服务
    type: select
    proxies: [日本 B, 全球, DIRECT]
  - name: 不明线路
    type: select
    proxies: [专线 C, 全球]
rules:
  - DOMAIN,example.com,日本服务
  - AND,((NETWORK,UDP),(DST-PORT,443)),REJECT
  - IP-CIDR,10.0.0.0/8,DIRECT,no-resolve
  - MATCH,全球
`

func TestImportClashExtractsPortableRulesAndDynamicGroups(t *testing.T) {
	result, err := ImportClash([]byte(exampleClash))
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary.RuleCount != 4 || result.Summary.GroupCount != 4 || result.Summary.RemovedNodeCount != 3 {
		t.Fatalf("wrong summary: %+v", result.Summary)
	}
	if string(result.NodeFilter) != "[]" || string(result.NodeTransform) != "[]" {
		t.Fatal("import unexpectedly filters/renames nodes")
	}
	for _, secret := range []string{"private-", "other-private-key", "香港 A", "日本 B", "专线 C", "nameserver", "secret", "7890"} {
		if strings.Contains(string(result.RulePayload), secret) {
			t.Errorf("template leaked source data %q", secret)
		}
	}
	payload, err := ParseRoutingPayload(result.RulePayload)
	if err != nil {
		t.Fatal(err)
	}
	if payload == nil {
		t.Fatal("payload was not recognized")
	}
	if !payload.Groups[0].IncludeAllNodes || !payload.Groups[1].IncludeAllNodes {
		t.Fatal("whole-airport lists must become dynamic all-node groups")
	}
	if !reflect.DeepEqual(payload.Groups[2].Regions, []string{"JP"}) || payload.Groups[2].IncludeAllNodes {
		t.Fatal("Japanese subset was widened to all nodes")
	}
	if payload.Groups[3].IncludeAllNodes || len(payload.Groups[3].Regions) != 0 || len(result.Warnings) < 2 {
		t.Fatal("unknown subset was widened or not reported")
	}
	wantedRules := []string{"DOMAIN,example.com,日本服务", "AND,((NETWORK,UDP),(DST-PORT,443)),REJECT", "IP-CIDR,10.0.0.0/8,DIRECT,no-resolve", "MATCH,全球"}
	if !reflect.DeepEqual(payload.Rules, wantedRules) {
		t.Fatalf("rules changed: %#v", payload.Rules)
	}
	if payload.Groups[0].NodesPosition == nil || *payload.Groups[0].NodesPosition != 1 {
		t.Fatal("static default choice was reordered")
	}
}

func TestResolveRoutingGroupsUsesOnlySelectedAuthorizedNodes(t *testing.T) {
	result, err := ImportClash([]byte(exampleClash))
	if err != nil {
		t.Fatal(err)
	}
	raw, warnings, err := ResolveRoutingGroups(result.RulePayload, []normalize.Node{{Name: "香港 self-hosted"}, {Name: "日本 self-hosted"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warning: %v", warnings)
	}
	var groups []struct {
		Name      string   `json:"name"`
		Proxies   []string `json:"nodes"`
		URL       string   `json:"url"`
		Interval  int      `json:"interval"`
		Tolerance int      `json:"tolerance"`
	}
	if err := json.Unmarshal(raw, &groups); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(groups[0].Proxies, []string{"自动", "香港 self-hosted", "日本 self-hosted", "DIRECT"}) {
		t.Fatalf("wrong all-node choices: %v", groups[0].Proxies)
	}
	if !reflect.DeepEqual(groups[2].Proxies, []string{"日本 self-hosted", "全球", "DIRECT"}) {
		t.Fatalf("wrong regional choices: %v", groups[2].Proxies)
	}
	if groups[1].URL != "https://www.gstatic.com/generate_204" || groups[1].Interval != 300 || groups[1].Tolerance != 50 {
		t.Fatal("health settings were lost")
	}
	if strings.Contains(string(raw), "regions") || strings.Contains(string(raw), "include_all_nodes") || strings.Contains(string(raw), "nodes_position") {
		t.Fatal("template directives leaked to converter groups")
	}
}

func TestResolveEmptyRegionKeepsFallbackOrRejects(t *testing.T) {
	payload := RoutingPayload{Format: "clash", Rules: []string{"MATCH,Japan"}, Groups: []RoutingGroup{
		{Name: "Japan", Type: "select", Regions: []string{"JP"}, Proxies: []string{"Backup"}},
		{Name: "Backup", Type: "url-test", Regions: []string{"US"}, Proxies: []string{}},
	}}
	raw, _ := json.Marshal(payload)
	resolved, warnings, err := ResolveRoutingGroups(raw, []normalize.Node{{Name: "香港 self-hosted"}})
	if err != nil {
		t.Fatal(err)
	}
	var groups []struct {
		Proxies []string `json:"nodes"`
	}
	if err := json.Unmarshal(resolved, &groups); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(groups[0].Proxies, []string{"Backup"}) || !reflect.DeepEqual(groups[1].Proxies, []string{"REJECT"}) {
		t.Fatalf("empty region was widened: %s", resolved)
	}
	if len(warnings) != 2 {
		t.Fatalf("missing fallback warnings: %v", warnings)
	}
}

func TestImportClashRejectsBrokenReferencesAndUnsupportedDependencies(t *testing.T) {
	cases := map[string]string{
		"missing group":      "rules: ['MATCH,missing']",
		"unknown node":       "proxy-groups: [{name: A, type: select, proxies: [missing]}]\nrules: ['MATCH,A']",
		"cycle":              "proxy-groups: [{name: A, type: select, proxies: [B]}, {name: B, type: select, proxies: [A]}]\nrules: ['MATCH,A']",
		"duplicate group":    "proxy-groups: [{name: A, type: select, proxies: [DIRECT]}, {name: A, type: select, proxies: [DIRECT]}]\nrules: ['MATCH,A']",
		"provider":           "rule-providers: {external: {url: https://private.example/token}}\nrules: ['RULE-SET,external,DIRECT']",
		"missing provider":   "rules: ['RULE-SET,external,DIRECT']",
		"multiple documents": "rules: ['MATCH,DIRECT']\n---\nsecret: dont-include-me",
		"invalid yaml":       "secret: [private-parse-error",
		"invalid rule":       "rules: ['DOMAIN,example.com']",
		"include all filter": "proxy-groups: [{name: A, type: select, include-all: true, filter: JP}]\nrules: ['MATCH,A']",
		"aliased filter":     "filter-value: &filter JP\nproxy-groups: [{name: A, type: select, include-all: true, filter: *filter}]\nrules: ['MATCH,A']",
		"exclude filter":     "proxy-groups: [{name: A, type: select, proxies: [DIRECT], exclude-filter: HK}]\nrules: ['MATCH,A']",
		"include type":       "proxy-groups: [{name: A, type: select, proxies: [DIRECT], include-type: vless}]\nrules: ['MATCH,A']",
		"exclude type":       "proxy-groups: [{name: A, type: select, proxies: [DIRECT], exclude-type: [ss]}]\nrules: ['MATCH,A']",
		"include providers":  "proxy-groups: [{name: A, type: select, include-all-providers: true}]\nrules: ['MATCH,A']",
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ImportClash([]byte(input))
			if err == nil {
				t.Fatal("invalid template accepted")
			}
			if strings.Contains(err.Error(), "private-") || strings.Contains(err.Error(), "dont-include-me") {
				t.Fatalf("parse error leaks source text: %v", err)
			}
		})
	}
	if _, err := ImportClash([]byte(strings.Repeat(" ", 4*1024*1024+1))); err == nil {
		t.Fatal("oversized input accepted")
	}
}

func TestImportClashPreservesMatchOrderAndWarns(t *testing.T) {
	result, err := ImportClash([]byte("rules: ['MATCH,DIRECT', 'DOMAIN,example.com,REJECT']"))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := ParseRoutingPayload(result.RulePayload)
	if payload.Rules[0] != "MATCH,DIRECT" || len(result.Warnings) == 0 {
		t.Fatal("MATCH changed or no unreachable-rule warning")
	}
	if raw, warnings, err := ResolveRoutingGroups(json.RawMessage(`{"provider_specific":true}`), nil); err != nil || raw != nil || warnings != nil {
		t.Fatal("legacy payload compatibility changed")
	}
}

func TestResolveRejectsNodeGroupNameCollision(t *testing.T) {
	result, err := ImportClash([]byte(exampleClash))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ResolveRoutingGroups(result.RulePayload, []normalize.Node{{Name: "全球"}}); err == nil {
		t.Fatal("node/group name collision accepted")
	}
}
