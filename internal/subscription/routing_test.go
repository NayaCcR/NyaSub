package subscription

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/nayaccr/nyasub/internal/rules"
	"github.com/nayaccr/nyasub/internal/source/normalize"
)

func TestImportedRoutingUsesCurrentNodesAndKeepsManualGroups(t *testing.T) {
	imported, err := rules.ImportClash([]byte(`proxies:
  - {name: 香港 Airport}
  - {name: 日本 Airport}
proxy-groups:
  - {name: Main, type: select, proxies: [香港 Airport, 日本 Airport, DIRECT]}
  - {name: Streaming, type: select, proxies: [DIRECT, 香港 Airport, Main]}
rules:
  - DOMAIN-SUFFIX,example.com,Streaming
  - MATCH,Main
`))
	if err != nil {
		t.Fatal(err)
	}
	nodes := []normalize.Node{{Name: "香港 Self hosted", Tags: []string{"group=Personal", "group=Main"}}, {Name: "美国 Another source", Tags: []string{"group=Personal"}}}
	raw, err := distributionGroups(imported.RulePayload, nodes)
	if err != nil {
		t.Fatal(err)
	}
	var groups []struct {
		Name  string   `json:"name"`
		Nodes []string `json:"nodes"`
	}
	if err := json.Unmarshal(raw, &groups); err != nil {
		t.Fatal(err)
	}
	if len(groups) != 3 || groups[2].Name != "Personal" {
		t.Fatalf("missing/duplicate group: %s", raw)
	}
	if !reflect.DeepEqual(groups[0].Nodes, []string{"香港 Self hosted", "美国 Another source", "DIRECT"}) {
		t.Fatalf("main didn't use current pool: %s", raw)
	}
	if !reflect.DeepEqual(groups[1].Nodes, []string{"DIRECT", "香港 Self hosted", "Main"}) {
		t.Fatalf("region or preference order wrong: %s", raw)
	}
	if !reflect.DeepEqual(groups[2].Nodes, []string{"香港 Self hosted", "美国 Another source"}) {
		t.Fatalf("manual group lost: %s", raw)
	}
}
