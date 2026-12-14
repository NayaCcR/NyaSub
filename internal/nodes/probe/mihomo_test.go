package probe

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/nayaccr/nyasub/internal/source/normalize"
	"github.com/nayaccr/nyasub/internal/source/parser"
	"gopkg.in/yaml.v3"
)

func TestMihomoMapsURIAndSingBoxWithoutMutatingSource(t *testing.T) {
	nodes, err := parser.Parse([]byte("vless://00000000-0000-0000-0000-000000000001@edge.example:443?encryption=none&security=reality&sni=cdn.example&fp=chrome&pbk=public&sid=abcd&type=ws&path=%2Fsocket&host=cdn.example&allowInsecure=1#test"))
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := mihomoProxy(nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	if proxy["tls"] != true || proxy["skip-cert-verify"] != true || proxy["servername"] != "cdn.example" || proxy["network"] != "ws" || proxy["name"] != "nyasub-probe-node" {
		t.Fatalf("bad VLESS mapping: %+v", proxy)
	}
	if proxy["reality-opts"].(map[string]any)["public-key"] != "public" || proxy["ws-opts"].(map[string]any)["path"] != "/socket" {
		t.Fatal("missing transport/reality settings")
	}
	if _, ok := proxy["encryption"]; ok {
		t.Fatal("none encryption sent to core")
	}
	if nodes[0].Options["allowInsecure"] != "1" {
		t.Fatal("mutated source options")
	}
	node := normalize.Node{Name: "singbox", Protocol: "vless", Server: "edge.example", Port: 443, Options: map[string]any{
		"uuid":      "00000000-0000-0000-0000-000000000001",
		"tls":       map[string]any{"enabled": true, "server_name": "cdn.example", "alpn": []any{"h2"}, "reality": map[string]any{"enabled": true, "public_key": "key", "short_id": "1234"}},
		"transport": map[string]any{"type": "grpc", "service_name": "my-service"},
	}}
	proxy, err = mihomoProxy(node)
	if err != nil {
		t.Fatal(err)
	}
	if proxy["network"] != "grpc" || proxy["grpc-opts"].(map[string]any)["grpc-service-name"] != "my-service" || proxy["tls"] != true {
		t.Fatalf("bad sing-box mapping: %+v", proxy)
	}
	if !reflect.DeepEqual(node.Options["tls"].(map[string]any)["alpn"], []any{"h2"}) {
		t.Fatal("mutated nested source")
	}
}

func TestMihomoMapsAllSupportedProtocolsAndBlocksAlternateRoutes(t *testing.T) {
	for _, test := range []struct {
		protocol string
		opts     map[string]any
	}{
		{"ss", map[string]any{"method": "aes-128-gcm", "password": "test", "plugin": "obfs-local;obfs=http;obfs-host=cdn.example"}},
		{"vmess", map[string]any{"uuid": "00000000-0000-0000-0000-000000000001", "alter_id": "0", "security": "auto", "transport": "ws", "tls": "tls"}},
		{"trojan", map[string]any{"password": "test", "sni": "cdn.example"}},
		{"hysteria2", map[string]any{"password": "test", "insecure": "1", "up_mbps": 50, "down_mbps": 100, "obfs": map[string]any{"type": "salamander", "password": "obfs-secret"}}},
		{"tuic", map[string]any{"uuid": "00000000-0000-0000-0000-000000000001", "password": "test", "congestion_control": "bbr", "udp_relay_mode": "native", "zero_rtt_handshake": false}},
	} {
		t.Run(test.protocol, func(t *testing.T) {
			node := normalize.Node{Name: "test", Protocol: test.protocol, Server: "edge.example", Port: 443, Options: test.opts}
			proxy, err := mihomoProxy(node)
			if err != nil {
				t.Fatal(err)
			}
			if proxy["type"] != test.protocol {
				t.Fatal("protocol changed")
			}
			if test.protocol == "hysteria2" && proxy["skip-cert-verify"] != true {
				t.Fatal("HY2 insecure alias dropped")
			}
			if test.protocol == "ss" && proxy["plugin"] != "obfs" {
				t.Fatal("SS plugin alias dropped")
			}
			if core := os.Getenv("NYASUB_TEST_MIHOMO_PATH"); core != "" {
				dir := t.TempDir()
				config := map[string]any{"mode": "rule", "log-level": "silent", "proxies": []any{proxy}, "rules": []string{"MATCH,nyasub-probe-node"}, "dns": map[string]any{"enable": false}}
				raw, err := yaml.Marshal(config)
				if err != nil {
					t.Fatal(err)
				}
				file := filepath.Join(dir, "config.yaml")
				if err = os.WriteFile(file, raw, 0600); err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, core, "-t", "-d", dir, "-f", file)
				hideCommandWindow(cmd)
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("actual core rejected synthetic %s config: %v: %s", test.protocol, err, output)
				}
			}
		})
	}
	for _, key := range []string{"dialer-proxy", "detour", "certificate", "private-key", "realm-opts"} {
		node := testProbeNode()
		node.Options[key] = "unsafe"
		if _, err := mihomoProxy(node); err == nil {
			t.Errorf("accepted unsafe %s", key)
		}
	}
	node := testProbeNode()
	node.Options["type"] = "xhttp"
	if _, err := mihomoProxy(node); err == nil {
		t.Error("silently accepted unsupported transport")
	}
}
