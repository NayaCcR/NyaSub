package rules

import (
	"encoding/json"
	"testing"

	"github.com/nayaccr/nyasub/internal/source/normalize"
)

func TestApplyFiltersTransformsAndDedupes(t *testing.T) {
	template := Template{Enabled: true, NodeFilter: json.RawMessage(`[{"action":"include","field":"protocol","pattern":"^(vless|trojan)$"},{"action":"exclude","field":"name","pattern":"过期"}]`), NodeTransform: json.RawMessage(`[{"type":"prefix","value":"Nya / "},{"type":"add_tag","value":"default"},{"type":"dedupe"}]`)}
	nodes := []normalize.Node{{Name: "香港", Protocol: "vless", Server: "one.example.com", Port: 443, Options: map[string]any{"uuid": "1"}}, {Name: "香港复制", Protocol: "vless", Server: "one.example.com", Port: 443, Options: map[string]any{"uuid": "1"}}, {Name: "过期", Protocol: "trojan", Server: "two.example.com", Port: 443, Options: map[string]any{"password": "x"}}, {Name: "SS", Protocol: "ss", Server: "three.example.com", Port: 443, Options: map[string]any{"cipher": "aes-256-gcm", "password": "x"}}}
	result, err := Apply(template, nodes)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 {
		t.Fatalf("got %d nodes", len(result))
	}
	if result[0].Name != "Nya / 香港" || len(result[0].Tags) != 1 {
		t.Fatalf("unexpected transform: %+v", result[0])
	}
}
