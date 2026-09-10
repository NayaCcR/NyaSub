package normalize

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func TestURIPreservesScalarOptions(t *testing.T) {
	node := Node{Name: "Node", Protocol: "hysteria2", Server: "edge.example.com", Port: 443, Options: map[string]any{"password": "secret", "insecure": true, "upmbps": float64(25), "downmbps": 50}}
	raw, err := node.URI()
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Query().Get("insecure") != "true" || u.Query().Get("upmbps") != "25" || u.Query().Get("downmbps") != "50" {
		t.Fatalf("scalar options dropped from URI: %s", raw)
	}
}

func TestVMessStructuredTLSDoesNotConfuseEncryptionWithSecurity(t *testing.T) {
	node := Node{Name: "VMess", Protocol: "vmess", Server: "edge.example", Port: 443, Options: map[string]any{
		"uuid": "test", "security": "auto", "alter_id": 0,
		"tls":       map[string]any{"enabled": true, "server_name": "tls.example"},
		"transport": map[string]any{"type": "ws", "path": "/socket"},
	}}
	raw, err := node.URI()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(raw, "vmess://"))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["tls"] != "tls" || fields["scy"] != "auto" || fields["net"] != "ws" || fields["sni"] != "tls.example" {
		t.Fatalf("invalid VMess sharing fields: %s", payload)
	}
}

func TestURIFlattensStructuredRealityAndWebSocket(t *testing.T) {
	for _, options := range []map[string]any{
		{"uuid": "test", "tls": true, "servername": "sni.example", "client-fingerprint": "chrome", "alpn": []any{"h2", "http/1.1"},
			"reality-opts": map[string]any{"public-key": "public-key", "short-id": "1234"},
			"network":      "ws", "ws-opts": map[string]any{"path": "/socket", "headers": map[string]any{"Host": "cdn.example"}}},
		{"uuid": "test", "tls": map[string]any{"enabled": true, "server_name": "sni.example", "alpn": []any{"h2", "http/1.1"},
			"utls": map[string]any{"enabled": true, "fingerprint": "chrome"}, "reality": map[string]any{"enabled": true, "public_key": "public-key", "short_id": "1234"}},
			"transport": map[string]any{"type": "ws", "path": "/socket", "headers": map[string]any{"Host": "cdn.example"}}},
	} {
		node := Node{Name: "Node", Protocol: "vless", Server: "edge.example", Port: 443, Options: options}
		raw, err := node.URI()
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		for key, want := range map[string]string{"security": "reality", "sni": "sni.example", "fp": "chrome", "pbk": "public-key", "sid": "1234", "alpn": "h2,http/1.1", "type": "ws", "path": "/socket", "host": "cdn.example"} {
			if got := u.Query().Get(key); got != want {
				t.Fatalf("%s=%q, want %q, in %s", key, got, want, raw)
			}
		}
	}
}
