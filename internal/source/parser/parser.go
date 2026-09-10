package parser

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/nayaccr/nyasub/internal/source/normalize"
	"github.com/nayaccr/nyasub/internal/textutil"
	"gopkg.in/yaml.v3"
)

func Parse(content []byte) ([]normalize.Node, error) {
	text := strings.TrimSpace(string(content))
	if text == "" {
		return nil, errors.New("empty subscription")
	}
	if strings.HasPrefix(text, "{") {
		if nodes, err := parseSingBox([]byte(text)); err == nil && len(nodes) > 0 {
			return nodes, nil
		}
	}
	if strings.Contains(text, "proxies:") {
		if nodes, err := parseClash([]byte(text)); err == nil && len(nodes) > 0 {
			return nodes, nil
		}
	}
	if !strings.Contains(text, "://") {
		if decoded, ok := decodeBase64(text); ok {
			text = strings.TrimSpace(string(decoded))
		}
	}
	var nodes []normalize.Node
	var parseErrors []error
	for _, line := range strings.Fields(text) {
		if !strings.Contains(line, "://") {
			continue
		}
		node, err := parseURI(strings.TrimSpace(line))
		if err != nil {
			parseErrors = append(parseErrors, err)
			continue
		}
		nodes = append(nodes, node)
	}
	if len(nodes) == 0 {
		if len(parseErrors) > 0 {
			return nil, fmt.Errorf("no supported nodes: %w", parseErrors[0])
		}
		return nil, errors.New("no supported nodes")
	}
	return normalize.Dedupe(nodes), nil
}

func parseURI(raw string) (normalize.Node, error) {
	if strings.HasPrefix(strings.ToLower(raw), "vmess://") {
		return parseVMess(raw)
	}
	if strings.HasPrefix(strings.ToLower(raw), "ss://") {
		base := strings.TrimPrefix(raw, "ss://")
		payload := strings.SplitN(base, "#", 2)[0]
		if !strings.Contains(payload, "@") {
			if decoded, ok := decodeBase64(payload); ok && strings.Contains(string(decoded), "@") {
				fragment := ""
				if parts := strings.SplitN(base, "#", 2); len(parts) == 2 {
					fragment = "#" + parts[1]
				}
				raw = "ss://" + string(decoded) + fragment
			}
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return normalize.Node{}, err
	}
	protocol := strings.ToLower(u.Scheme)
	if protocol == "hy2" || protocol == "h2" {
		protocol = "hysteria2"
	}
	if protocol != "ss" && protocol != "vless" && protocol != "trojan" && protocol != "hysteria2" && protocol != "tuic" {
		return normalize.Node{}, fmt.Errorf("unsupported URI scheme %q", protocol)
	}
	host := u.Hostname()
	rawPort := u.Port()
	if rawPort == "" && protocol == "hysteria2" {
		rawPort = "443"
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil {
		return normalize.Node{}, fmt.Errorf("%s port: %w", protocol, err)
	}
	name, _ := url.PathUnescape(u.Fragment)
	name = cleanText(name)
	if name == "" {
		name = host
	}
	options := map[string]any{}
	for key, values := range u.Query() {
		if len(values) > 0 {
			options[key] = values[0]
		}
	}
	if protocol == "ss" {
		userinfo := ""
		if u.User != nil {
			userinfo = u.User.Username()
			if password, present := u.User.Password(); present {
				userinfo += ":" + password
			}
		}
		if !strings.Contains(userinfo, ":") {
			if decoded, ok := decodeBase64(userinfo); ok {
				userinfo = string(decoded)
			}
		}
		parts := strings.SplitN(userinfo, ":", 2)
		if len(parts) != 2 {
			return normalize.Node{}, errors.New("invalid shadowsocks credentials")
		}
		options["cipher"], options["password"] = parts[0], parts[1]
	} else if u.User != nil {
		credential := u.User.Username()
		if protocol == "vless" || protocol == "tuic" {
			options["uuid"] = credential
		} else {
			options["password"] = credential
		}
		if password, present := u.User.Password(); present {
			if protocol == "hysteria2" {
				options["password"] = credential + ":" + password
			} else {
				options["password"] = password
			}
		}
	}
	node := normalize.Node{Name: cleanText(name), Protocol: protocol, Server: cleanText(host), Port: port, Options: options}
	return node, node.Validate()
}

func parseVMess(raw string) (normalize.Node, error) {
	payload := strings.TrimPrefix(raw, "vmess://")
	decoded, ok := decodeBase64(payload)
	if !ok {
		return normalize.Node{}, errors.New("invalid vmess base64")
	}
	var value map[string]any
	if err := json.Unmarshal(decoded, &value); err != nil {
		return normalize.Node{}, fmt.Errorf("invalid vmess JSON: %w", err)
	}
	port, _ := strconv.Atoi(fmt.Sprint(value["port"]))
	options := map[string]any{
		"uuid": mapString(value, "id"), "alter_id": mapString(value, "aid"),
		"transport": mapString(value, "net"), "header_type": mapString(value, "type"),
		"host": mapString(value, "host"), "path": mapString(value, "path"),
		"tls": mapString(value, "tls"), "sni": mapString(value, "sni"),
	}
	for field, key := range map[string]string{"alpn": "alpn", "fp": "fp", "scy": "security"} {
		if text := mapString(value, field); text != "" {
			options[key] = text
		}
	}
	node := normalize.Node{Name: cleanText(mapString(value, "ps")), Protocol: "vmess", Server: cleanText(mapString(value, "add")), Port: port, Options: options}
	return node, node.Validate()
}

type singBox struct {
	Outbounds []map[string]any `json:"outbounds"`
}

func parseSingBox(raw []byte) ([]normalize.Node, error) {
	var doc singBox
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	var nodes []normalize.Node
	for _, outbound := range doc.Outbounds {
		protocol := strings.ToLower(fmt.Sprint(outbound["type"]))
		if protocol == "shadowsocks" {
			protocol = "ss"
		}
		port, _ := strconv.Atoi(fmt.Sprint(outbound["server_port"]))
		options := map[string]any{}
		for key, value := range outbound {
			if key != "type" && key != "tag" && key != "server" && key != "server_port" {
				options[key] = value
			}
		}
		node := normalize.Node{Name: cleanText(fmt.Sprint(outbound["tag"])), Protocol: protocol, Server: cleanText(fmt.Sprint(outbound["server"])), Port: port, Options: options}
		if node.Validate() == nil {
			nodes = append(nodes, node)
		}
	}
	return normalize.Dedupe(nodes), nil
}

type clashDoc struct {
	Proxies []map[string]any `yaml:"proxies"`
}

func parseClash(raw []byte) ([]normalize.Node, error) {
	var doc clashDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	var nodes []normalize.Node
	for _, proxy := range doc.Proxies {
		protocol := strings.ToLower(fmt.Sprint(proxy["type"]))
		if protocol == "hy2" || protocol == "h2" {
			protocol = "hysteria2"
		}
		port, _ := strconv.Atoi(fmt.Sprint(proxy["port"]))
		options := map[string]any{}
		for key, value := range proxy {
			if key != "type" && key != "name" && key != "server" && key != "port" {
				options[key] = value
			}
		}
		node := normalize.Node{Name: cleanText(fmt.Sprint(proxy["name"])), Protocol: protocol, Server: cleanText(fmt.Sprint(proxy["server"])), Port: port, Options: options}
		if node.Validate() == nil {
			nodes = append(nodes, node)
		}
	}
	return normalize.Dedupe(nodes), nil
}

func decodeBase64(value string) ([]byte, bool) {
	value = strings.TrimSpace(value)
	encodings := []*base64.Encoding{base64.RawStdEncoding, base64.StdEncoding, base64.RawURLEncoding, base64.URLEncoding}
	for _, encoding := range encodings {
		if raw, err := encoding.DecodeString(value); err == nil {
			return raw, true
		}
	}
	return nil, false
}

func mapString(value map[string]any, key string) string {
	if item, ok := value[key]; ok && item != nil {
		return fmt.Sprint(item)
	}
	return ""
}

func cleanText(value string) string {
	return textutil.Clean(value)
}

func SplitHostPort(value string) (string, int, error) {
	host, rawPort, err := net.SplitHostPort(value)
	if err != nil {
		return "", 0, err
	}
	port, err := strconv.Atoi(rawPort)
	return host, port, err
}
