package normalize

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

type Node struct {
	SourceID string         `json:"source_id,omitempty"`
	Name     string         `json:"name"`
	Protocol string         `json:"protocol"`
	Server   string         `json:"server"`
	Port     int            `json:"port"`
	Tags     []string       `json:"tags,omitempty"`
	Options  map[string]any `json:"options,omitempty"`
}

func (n Node) Validate() error {
	switch n.Protocol {
	case "ss", "vmess", "vless", "trojan", "hysteria2", "tuic":
	default:
		return fmt.Errorf("unsupported protocol %q", n.Protocol)
	}
	if strings.TrimSpace(n.Server) == "" {
		return fmt.Errorf("node server is required")
	}
	if n.Port < 1 || n.Port > 65535 {
		return fmt.Errorf("invalid node port %d", n.Port)
	}
	if strings.TrimSpace(n.Name) == "" {
		return fmt.Errorf("node name is required")
	}
	return nil
}

func (n Node) Fingerprint() []byte {
	copyNode := n
	copyNode.Name = ""
	copyNode.Tags = nil
	copyNode.SourceID = ""
	raw, _ := json.Marshal(copyNode)
	sum := sha256.Sum256(raw)
	return sum[:]
}

func Dedupe(nodes []Node) []Node {
	seen := make(map[string]struct{}, len(nodes))
	result := make([]Node, 0, len(nodes))
	for _, node := range nodes {
		key := string(node.Fingerprint())
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, node)
	}
	return result
}

// URI emits a provider-neutral URI subscription for pull-style converters.
func (n Node) URI() (string, error) {
	if err := n.Validate(); err != nil {
		return "", err
	}
	switch n.Protocol {
	case "vmess":
		payload := map[string]any{
			"v": "2", "ps": n.Name, "add": n.Server, "port": strconv.Itoa(n.Port),
			"id": stringOption(n.Options, "uuid"), "aid": stringOption(n.Options, "alter_id"),
			"net": stringOption(n.Options, "transport"), "type": stringOption(n.Options, "header_type"),
			"host": stringOption(n.Options, "host"), "path": stringOption(n.Options, "path"),
			"tls": stringOption(n.Options, "tls"), "sni": stringOption(n.Options, "sni"),
		}
		raw, _ := json.Marshal(payload)
		return "vmess://" + base64.RawStdEncoding.EncodeToString(raw), nil
	case "ss":
		user := stringOption(n.Options, "cipher") + ":" + stringOption(n.Options, "password")
		u := &url.URL{Scheme: "ss", User: url.User(base64.RawURLEncoding.EncodeToString([]byte(user))), Host: net.JoinHostPort(n.Server, strconv.Itoa(n.Port)), Fragment: n.Name}
		q := url.Values{}
		if plugin := stringOption(n.Options, "plugin"); plugin != "" {
			q.Set("plugin", plugin)
		}
		u.RawQuery = q.Encode()
		return u.String(), nil
	default:
		credential := stringOption(n.Options, "uuid")
		if credential == "" {
			credential = stringOption(n.Options, "password")
		}
		userInfo := url.User(credential)
		if n.Protocol == "tuic" && stringOption(n.Options, "password") != "" {
			userInfo = url.UserPassword(credential, stringOption(n.Options, "password"))
		}
		u := &url.URL{Scheme: n.Protocol, User: userInfo, Host: net.JoinHostPort(n.Server, strconv.Itoa(n.Port)), Fragment: n.Name}
		q := url.Values{}
		keys := make([]string, 0, len(n.Options))
		for key := range n.Options {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if key == "uuid" || key == "password" {
				continue
			}
			if value, ok := n.Options[key].(string); ok && value != "" {
				q.Set(key, value)
			}
		}
		u.RawQuery = q.Encode()
		return u.String(), nil
	}
}

func stringOption(options map[string]any, key string) string {
	if value, ok := options[key]; ok {
		return fmt.Sprint(value)
	}
	return ""
}
