package parser

import (
	"encoding/base64"
	"fmt"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

func TestParseURIList(t *testing.T) {
	vmess := base64.RawStdEncoding.EncodeToString([]byte(`{"v":"2","ps":"HK VMess","add":"edge.example.com","port":"443","id":"00000000-0000-0000-0000-000000000001","net":"ws","tls":"tls"}`))
	legacySS := base64.RawStdEncoding.EncodeToString([]byte("aes-256-gcm:secret@ss.example.com:8388"))
	content := fmt.Sprintf("vmess://%s\nss://%s#Legacy\nvless://00000000-0000-0000-0000-000000000002@vless.example.com:443?tls=tls#VLESS\ntrojan://secret@trojan.example.com:443#Trojan\nhysteria2://secret@hy.example.com:443#HY2\ntuic://00000000-0000-0000-0000-000000000003:secret@tuic.example.com:443#TUIC", vmess, legacySS)
	nodes, err := Parse([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 6 {
		t.Fatalf("got %d nodes, want 6", len(nodes))
	}
	for _, node := range nodes {
		if err := node.Validate(); err != nil {
			t.Fatalf("%s: %v", node.Name, err)
		}
	}
}

func TestCleanTextDecodesGB18030NodeNames(t *testing.T) {
	encoded, _, err := transform.String(simplifiedchinese.GB18030.NewEncoder(), "香港节点")
	if err != nil {
		t.Fatal(err)
	}
	if got := cleanText(encoded); got != "香港节点" {
		t.Fatalf("cleanText = %q", got)
	}
}

func TestParseClashAndSingBox(t *testing.T) {
	clash := []byte("proxies:\n  - name: HK\n    type: vless\n    server: hk.example.com\n    port: 443\n    uuid: test\n")
	if nodes, err := Parse(clash); err != nil || len(nodes) != 1 {
		t.Fatalf("clash: nodes=%d err=%v", len(nodes), err)
	}
	singbox := []byte(`{"outbounds":[{"type":"trojan","tag":"SG","server":"sg.example.com","server_port":443,"password":"secret"}]}`)
	if nodes, err := Parse(singbox); err != nil || len(nodes) != 1 {
		t.Fatalf("sing-box: nodes=%d err=%v", len(nodes), err)
	}
}

func TestHysteria2AliasesAuthenticationAndDefaultPort(t *testing.T) {
	for _, scheme := range []string{"hysteria2", "hy2", "h2"} {
		nodes, err := Parse([]byte(scheme + "://user:p%40ss@edge.example.com?sni=tls.example.com#Node"))
		if err != nil || len(nodes) != 1 {
			t.Fatalf("%s: %+v, %v", scheme, nodes, err)
		}
		if nodes[0].Protocol != "hysteria2" || nodes[0].Port != 443 || nodes[0].Options["password"] != "user:p@ss" {
			t.Fatalf("authentication/default port lost: %+v", nodes[0])
		}
		uri, err := nodes[0].URI()
		if err != nil {
			t.Fatal(err)
		}
		roundTrip, err := Parse([]byte(uri))
		if err != nil || len(roundTrip) != 1 || roundTrip[0].Options["password"] != "user:p@ss" {
			t.Fatalf("URI round-trip lost authentication: %+v, %v", roundTrip, err)
		}
	}
	if nodes, err := Parse([]byte("hy2://edge.example.com#WithoutAuth")); err != nil || len(nodes) != 1 {
		t.Fatalf("optional Hysteria2 auth rejected: %+v, %v", nodes, err)
	}
}

func TestRejectMissingRequiredCredentials(t *testing.T) {
	for _, uri := range []string{"vless://edge.example.com:443#NoUUID", "trojan://edge.example.com:443#NoPassword", "tuic://id@edge.example.com:443#NoPassword"} {
		if _, err := Parse([]byte(uri)); err == nil {
			t.Fatalf("accepted missing credentials: %s", uri)
		}
	}
}
