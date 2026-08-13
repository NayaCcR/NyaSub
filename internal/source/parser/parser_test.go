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
