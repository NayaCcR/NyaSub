package normalize

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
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
	credential := func(key string) bool {
		value, ok := n.Options[key].(string)
		return ok && strings.TrimSpace(value) != ""
	}
	switch n.Protocol {
	case "vless", "vmess":
		if !credential("uuid") {
			return fmt.Errorf("node UUID is required")
		}
	case "tuic":
		if !credential("uuid") || !credential("password") {
			return fmt.Errorf("TUIC UUID and password are required")
		}
	case "ss":
		if !credential("password") || (!credential("cipher") && !credential("method")) {
			return fmt.Errorf("Shadowsocks cipher and password are required")
		}
	case "trojan":
		if !credential("password") {
			return fmt.Errorf("node password is required")
		}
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
	inputOptions := n.Options
	if n.Protocol == "vmess" {
		// VMess's sing-box `security` is its AEAD cipher, not transport TLS.
		inputOptions = make(map[string]any, len(n.Options))
		for key, value := range n.Options {
			inputOptions[key] = value
		}
		if security := stringOption(inputOptions, "security"); security != "tls" && security != "reality" {
			delete(inputOptions, "security")
		}
	}
	options := uriOptions(inputOptions)
	switch n.Protocol {
	case "vmess":
		tls := options.Get("security")
		if tls != "tls" && tls != "reality" {
			tls = ""
		}
		payload := map[string]any{
			"v": "2", "ps": n.Name, "add": n.Server, "port": strconv.Itoa(n.Port),
			"id": stringOption(n.Options, "uuid"), "aid": stringOption(n.Options, "alter_id"),
			"net": options.Get("type"), "type": stringOption(n.Options, "header_type"),
			"host": options.Get("host"), "path": options.Get("path"),
			"tls": tls, "sni": options.Get("sni"), "alpn": options.Get("alpn"), "fp": options.Get("fp"),
		}
		if payload["aid"] == "" {
			payload["aid"] = stringOption(n.Options, "alterId")
		}
		if security := stringOption(n.Options, "security"); security != "tls" && security != "reality" && security != "" {
			payload["scy"] = security
		}
		raw, _ := json.Marshal(payload)
		return "vmess://" + base64.RawStdEncoding.EncodeToString(raw), nil
	case "ss":
		cipher := stringOption(n.Options, "cipher")
		if cipher == "" {
			cipher = stringOption(n.Options, "method")
		}
		user := cipher + ":" + stringOption(n.Options, "password")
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
		options.Del("uuid")
		options.Del("password")
		u.RawQuery = options.Encode()
		return u.String(), nil
	}
}

// uriOptions translates the common Clash and sing-box option structures into
// the share-link fields understood by pull-style subscription converters.
func uriOptions(options map[string]any) url.Values {
	values := url.Values{}
	for key, raw := range options {
		switch value := raw.(type) {
		case string:
			if value != "" {
				values.Set(key, value)
			}
		case bool, float64, float32, int, int64, int32, uint, uint64, json.Number:
			values.Set(key, fmt.Sprint(value))
		}
	}
	set := func(key string, value any) {
		if values.Get(key) != "" || value == nil {
			return
		}
		var text string
		switch v := value.(type) {
		case []string:
			text = strings.Join(v, ",")
		case []any:
			parts := []string{}
			for _, item := range v {
				if item != nil {
					parts = append(parts, fmt.Sprint(item))
				}
			}
			text = strings.Join(parts, ",")
		case string, bool, float64, float32, int, int64, int32, uint, uint64, json.Number:
			text = fmt.Sprint(v)
		}
		if text != "" {
			values.Set(key, text)
		}
	}
	for alias, canonical := range map[string]string{
		"servername": "sni", "server_name": "sni", "client-fingerprint": "fp",
		"skip-cert-verify": "insecure", "network": "type", "obfs-password": "obfs-password",
	} {
		set(canonical, options[alias])
		if alias != canonical {
			values.Del(alias)
		}
	}
	set("alpn", options["alpn"])
	set("type", options["transport"])
	if tls, ok := options["tls"].(map[string]any); ok {
		if tls["enabled"] == true {
			set("security", "tls")
		}
		set("sni", tls["server_name"])
		set("alpn", tls["alpn"])
		set("insecure", tls["insecure"])
		if utls, ok := tls["utls"].(map[string]any); ok && utls["enabled"] != false {
			set("fp", utls["fingerprint"])
		}
		if reality, ok := tls["reality"].(map[string]any); ok && reality["enabled"] != false {
			if values.Get("security") == "tls" {
				values.Set("security", "reality")
			}
			set("security", "reality")
			set("pbk", reality["public_key"])
			set("sid", reality["short_id"])
		}
	} else if options["tls"] == true || options["tls"] == "tls" || options["tls"] == "true" {
		set("security", "tls")
	}
	if reality, ok := options["reality-opts"].(map[string]any); ok {
		if values.Get("security") == "tls" {
			values.Set("security", "reality")
		}
		set("security", "reality")
		set("pbk", reality["public-key"])
		set("sid", reality["short-id"])
	}
	transport, _ := options["transport"].(map[string]any)
	set("type", transport["type"])
	set("path", transport["path"])
	set("host", transport["host"])
	set("serviceName", transport["service_name"])
	set("ed", transport["max_early_data"])
	set("eh", transport["early_data_header_name"])
	if headers, ok := transport["headers"].(map[string]any); ok {
		set("host", headers["Host"])
		set("host", headers["host"])
	}
	if ws, ok := options["ws-opts"].(map[string]any); ok {
		set("type", "ws")
		set("path", ws["path"])
		set("ed", ws["max-early-data"])
		set("eh", ws["early-data-header-name"])
		if headers, ok := ws["headers"].(map[string]any); ok {
			set("host", headers["Host"])
			set("host", headers["host"])
		}
	}
	if grpc, ok := options["grpc-opts"].(map[string]any); ok {
		set("type", "grpc")
		set("serviceName", grpc["grpc-service-name"])
	}
	if h2, ok := options["h2-opts"].(map[string]any); ok {
		set("type", "http")
		set("host", h2["host"])
		set("path", h2["path"])
	}
	if obfs, ok := options["obfs"].(map[string]any); ok {
		set("obfs", obfs["type"])
		set("obfs-password", obfs["password"])
	}
	if values.Get("type") == "h2" {
		values.Set("type", "http")
	}
	values.Del("tls")
	values.Del("transport")
	return values
}

func stringOption(options map[string]any, key string) string {
	if value, ok := options[key]; ok {
		return fmt.Sprint(value)
	}
	return ""
}
