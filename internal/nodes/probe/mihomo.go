package probe

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nayaccr/nyasub/internal/source/normalize"
	"gopkg.in/yaml.v3"
)

type proxySession struct {
	address string
	auth    string
	cleanup func()
}

func (p *proxySession) close() {
	if p.cleanup != nil {
		p.cleanup()
	}
}

func (e *Engine) startMihomo(ctx context.Context, node normalize.Node) (*proxySession, error) {
	proxy, err := mihomoProxy(node)
	if err != nil {
		return nil, err
	}
	workDir := e.config.WorkDir
	if workDir != "" {
		if err := os.MkdirAll(workDir, 0700); err != nil {
			return nil, safeError("无法创建检测工作目录")
		}
	}
	dir, err := os.MkdirTemp(workDir, "nyasub-probe-")
	if err != nil {
		return nil, safeError("无法创建检测临时目录")
	}
	ownedBySession := false
	defer func() {
		if !ownedBySession {
			_ = os.RemoveAll(dir)
		}
	}()
	absoluteDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, safeError("无法定位检测临时目录")
	}
	dir = absoluteDir
	removeDir := func() { _ = os.RemoveAll(dir) }
	if err = secureProbeDirectory(dir); err != nil {
		return nil, safeError("无法保护检测临时目录的访问权限")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, safeError("无法分配本地检测端口")
	}
	port := listener.Addr().(*net.TCPAddr).Port
	address := listener.Addr().String()
	listener.Close()
	var random [24]byte
	if _, err = rand.Read(random[:]); err != nil {
		return nil, safeError("无法创建检测凭据")
	}
	credential := "nyasub:" + hex.EncodeToString(random[:])
	config := map[string]any{
		"mixed-port": port, "allow-lan": false, "bind-address": "127.0.0.1",
		"authentication": []string{credential}, "skip-auth-prefixes": []string{},
		"mode": "rule", "log-level": "silent", "ipv6": true,
		"find-process-mode": "off", "external-controller": "",
		"profile": map[string]any{"store-selected": false, "store-fake-ip": false},
		"dns":     map[string]any{"enable": false}, "sniffer": map[string]any{"enable": false},
		"tun": map[string]any{"enable": false}, "geo-auto-update": false,
		"proxies": []any{proxy}, "proxy-groups": []any{},
		"rules": []string{"MATCH,nyasub-probe-node"},
	}
	raw, err := yaml.Marshal(config)
	if err != nil {
		return nil, safeError("无法生成检测配置")
	}
	configFile := filepath.Join(dir, "config.yaml")
	if err = os.WriteFile(configFile, raw, 0600); err != nil {
		return nil, safeError("无法写入检测临时配置")
	}
	cmd := exec.CommandContext(ctx, e.corePath, "-d", dir, "-f", configFile)
	hideCommandWindow(cmd)
	cmd.Dir = dir
	// Configuration and errors may include node passwords. Discard output and
	// expose only stable diagnostic categories, never the core's raw logs.
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err = cmd.Start(); err != nil {
		return nil, safeError("Mihomo 启动失败，请检查服务器核心配置")
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	var once sync.Once
	cleanup := func() { once.Do(func() { _ = cmd.Process.Kill(); <-done; removeDir() }) }
	readyDeadline := time.NewTimer(8 * time.Second)
	defer readyDeadline.Stop()
	tick := time.NewTicker(40 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			cleanup()
			err = ctx.Err()
			return nil, err
		case <-done:
			cleanup()
			err = safeError("Mihomo 未能加载节点，请检查节点协议和参数")
			return nil, err
		case <-readyDeadline.C:
			cleanup()
			err = safeError("Mihomo 启动超时")
			return nil, err
		case <-tick.C:
			conn, dialErr := (&net.Dialer{Timeout: 100 * time.Millisecond}).DialContext(ctx, "tcp", address)
			if dialErr == nil {
				conn.Close()
				ownedBySession = true
				return &proxySession{address: address, auth: "Basic " + base64.StdEncoding.EncodeToString([]byte(credential)), cleanup: cleanup}, nil
			}
		}
	}
}

type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.reader.Read(p) }

func (p *proxySession) dialContext(guard *targetGuard) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, safeError("测试目标地址无效")
		}
		ip, err := guard.resolve(ctx, host)
		if err != nil {
			return nil, err
		}
		// Only the local core socket is dialled here. Both HTTP and HTTPS use
		// CONNECT to the vetted literal; neither can fall back to direct access.
		conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", p.address)
		if err != nil {
			return nil, safeError("无法连接本地检测代理")
		}
		stopCancel := context.AfterFunc(ctx, func() { conn.Close() })
		defer stopCancel()
		if deadline, ok := ctx.Deadline(); ok {
			_ = conn.SetDeadline(deadline)
		}
		target := net.JoinHostPort(ip.String(), port)
		request := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: target}, Host: target, Header: make(http.Header)}
		request.Header.Set("Proxy-Authorization", p.auth)
		if err = request.Write(conn); err != nil {
			conn.Close()
			return nil, err
		}
		reader := bufio.NewReaderSize(io.LimitReader(conn, 16<<10), 4096)
		response, err := http.ReadResponse(reader, request)
		if err != nil {
			conn.Close()
			return nil, safeError("节点未能建立代理连接")
		}
		if response.StatusCode != http.StatusOK {
			conn.Close()
			return nil, safeError("节点拒绝或未能建立代理连接")
		}
		// Replace the header bound with an unrestricted connection reader while
		// preserving any bytes already buffered after the CONNECT response.
		buffered := reader.Buffered()
		var prefix []byte
		if buffered > 0 {
			prefix = make([]byte, buffered)
			_, _ = io.ReadFull(reader, prefix)
		}
		_ = conn.SetDeadline(time.Time{})
		if len(prefix) > 0 {
			return &bufferedConn{Conn: conn, reader: bufio.NewReader(io.MultiReader(strings.NewReader(string(prefix)), conn))}, nil
		}
		return conn, nil
	}
}

func mihomoProxy(node normalize.Node) (map[string]any, error) {
	if err := node.Validate(); err != nil {
		return nil, safeError("节点配置缺少必要凭据或使用了不支持的协议")
	}
	if !validNodeHost(node.Server) {
		return nil, safeError("节点服务器地址无效")
	}
	// JSON round-trip detaches nested maps so probing cannot mutate saved node
	// options while normalizing aliases or URI strings.
	raw, err := json.Marshal(node.Options)
	if err != nil {
		return nil, safeError("节点参数格式无效")
	}
	opts := map[string]any{}
	if err := json.Unmarshal(raw, &opts); err != nil {
		return nil, safeError("节点参数格式无效")
	}
	for _, key := range []string{"dialer-proxy", "detour", "interface-name", "routing-mark", "certificate", "private-key", "ca", "ca_str", "certificate_path", "client_certificate_path", "client_key_path", "realm-opts"} {
		if nonempty(opts[key]) {
			return nil, unsupportedError{"该节点包含链式代理、本地证书或专用连接配置，当前检测核心适配暂不支持"}
		}
	}
	proxy := map[string]any{"name": "nyasub-probe-node", "type": node.Protocol, "server": node.Server, "port": node.Port}
	// Copy supported Clash-native options. No top-level config, provider,
	// inbound, local-file or alternate-route field is accepted from a node.
	for _, key := range strings.Fields("password uuid cipher alterId flow encryption packet-encoding udp tls servername sni alpn fingerprint client-fingerprint skip-cert-verify name-cert-verify network ws-opts h2-opts http-opts grpc-opts reality-opts smux plugin plugin-opts ports hop-interval up down obfs obfs-password obfs-min-packet-size obfs-max-packet-size congestion-controller udp-relay-mode reduce-rtt disable-sni heartbeat-interval request-timeout max-udp-relay-packet-size fast-open handshake-timeout initial-stream-receive-window max-stream-receive-window initial-connection-receive-window max-connection-receive-window") {
		if value, ok := opts[key]; ok {
			proxy[key] = value
		}
	}
	setAlias := func(to string, from ...string) {
		if nonempty(proxy[to]) {
			return
		}
		for _, key := range from {
			if nonempty(opts[key]) {
				proxy[to] = opts[key]
				return
			}
		}
	}
	setAlias("cipher", "method")
	setAlias("alterId", "alter_id")
	setAlias("client-fingerprint", "fp")
	setAlias("skip-cert-verify", "insecure", "allowInsecure", "allow_insecure")
	setAlias("sni", "server_name", "servername")
	setAlias("servername", "sni", "server_name")
	setAlias("up", "upmbps", "up_mbps")
	setAlias("down", "downmbps", "down_mbps")
	setAlias("ports", "mport", "server_ports")
	setAlias("congestion-controller", "congestion_control")
	setAlias("udp-relay-mode", "udp_relay_mode")
	setAlias("disable-sni", "disable_sni")
	setAlias("reduce-rtt", "zero_rtt_handshake")
	if node.Protocol == "vmess" {
		if !nonempty(proxy["cipher"]) {
			proxy["cipher"] = "auto"
		}
		if security := optionText(opts["security"]); security != "" && security != "tls" && security != "reality" {
			proxy["cipher"] = security
		}
		if !nonempty(proxy["alterId"]) {
			proxy["alterId"] = 0
		}
	}
	if node.Protocol == "trojan" || node.Protocol == "hysteria2" || node.Protocol == "tuic" {
		delete(proxy, "tls")
	}
	if tlsMap, ok := opts["tls"].(map[string]any); ok {
		for _, key := range []string{"certificate", "certificate_path", "client_certificate", "client_certificate_path", "client_key", "client_key_path", "ech"} {
			if nonempty(tlsMap[key]) {
				return nil, unsupportedError{"当前检测暂不支持该节点的自定义证书或 ECH 参数"}
			}
		}
		proxy["tls"] = tlsMap["enabled"] != false
		for from, to := range map[string]string{"server_name": "servername", "insecure": "skip-cert-verify", "alpn": "alpn"} {
			if value, ok := tlsMap[from]; ok {
				proxy[to] = value
			}
		}
		if value, ok := tlsMap["server_name"]; ok {
			proxy["sni"] = value
		}
		if utls, ok := tlsMap["utls"].(map[string]any); ok && utls["enabled"] != false {
			if value, ok := utls["fingerprint"]; ok {
				proxy["client-fingerprint"] = value
			}
		}
		if reality, ok := tlsMap["reality"].(map[string]any); ok && reality["enabled"] != false {
			proxy["reality-opts"] = map[string]any{"public-key": reality["public_key"], "short-id": reality["short_id"]}
		}
	} else if security := optionText(opts["security"]); security == "tls" || security == "reality" {
		proxy["tls"] = true
	}
	if nonempty(opts["pbk"]) || nonempty(opts["public-key"]) {
		publicKey := opts["pbk"]
		if !nonempty(publicKey) {
			publicKey = opts["public-key"]
		}
		shortID := opts["sid"]
		if !nonempty(shortID) {
			shortID = opts["short-id"]
		}
		proxy["reality-opts"] = map[string]any{"public-key": publicKey, "short-id": shortID}
		proxy["tls"] = true
	}
	if obfs, ok := opts["obfs"].(map[string]any); ok {
		proxy["obfs"], proxy["obfs-password"] = obfs["type"], obfs["password"]
	}
	if err := normalizeTransport(proxy, opts); err != nil {
		return nil, err
	}
	if plugin, ok := proxy["plugin"].(string); ok && strings.Contains(plugin, ";") {
		parts := strings.Split(plugin, ";")
		proxy["plugin"] = parts[0]
		pluginOpts := map[string]any{}
		for _, pair := range parts[1:] {
			kv := strings.SplitN(pair, "=", 2)
			if len(kv) == 2 {
				pluginOpts[kv[0]] = kv[1]
			} else {
				pluginOpts[kv[0]] = true
			}
		}
		if value, ok := pluginOpts["obfs"]; ok {
			pluginOpts["mode"] = value
			delete(pluginOpts, "obfs")
		}
		if value, ok := pluginOpts["obfs-host"]; ok {
			pluginOpts["host"] = value
			delete(pluginOpts, "obfs-host")
		}
		proxy["plugin-opts"] = pluginOpts
	}
	if plugin := optionText(proxy["plugin"]); plugin != "" {
		if plugin == "obfs-local" || plugin == "simple-obfs" {
			proxy["plugin"] = "obfs"
		} else if plugin != "obfs" && plugin != "v2ray-plugin" {
			return nil, unsupportedError{"当前检测暂不支持该 Shadowsocks 插件"}
		}
	}
	for _, key := range strings.Fields("udp tls skip-cert-verify reduce-rtt disable-sni fast-open") {
		if value, ok := proxy[key].(string); ok {
			if value == "" || value == "none" {
				delete(proxy, key)
				continue
			}
			if value == "tls" {
				value = "true"
			}
			boolean, err := strconv.ParseBool(value)
			if err != nil {
				return nil, safeError("节点布尔参数格式无效")
			}
			proxy[key] = boolean
		}
	}
	for _, key := range strings.Fields("alterId heartbeat-interval request-timeout max-udp-relay-packet-size handshake-timeout initial-stream-receive-window max-stream-receive-window initial-connection-receive-window max-connection-receive-window") {
		if value, ok := proxy[key].(string); ok {
			if value == "" {
				delete(proxy, key)
				continue
			}
			number, err := strconv.Atoi(value)
			if err != nil {
				return nil, safeError("节点数值参数格式无效")
			}
			proxy[key] = number
		}
	}
	if alpn, ok := proxy["alpn"].(string); ok {
		if alpn == "" {
			delete(proxy, "alpn")
		} else {
			proxy["alpn"] = strings.Split(alpn, ",")
		}
	}
	if encryption := optionText(proxy["encryption"]); encryption == "none" {
		delete(proxy, "encryption")
	}
	// These TLS-capable protocols use sni, while VMess/VLESS use servername.
	if node.Protocol == "trojan" || node.Protocol == "hysteria2" || node.Protocol == "tuic" {
		delete(proxy, "tls")
		delete(proxy, "servername")
	} else {
		delete(proxy, "sni")
	}
	return proxy, nil
}

func normalizeTransport(proxy, opts map[string]any) error {
	network := optionText(proxy["network"])
	if network == "" {
		network = optionText(opts["type"])
	}
	if transport, ok := opts["transport"].(string); ok && network == "" {
		network = transport
	}
	transport, _ := opts["transport"].(map[string]any)
	if network == "" {
		network = optionText(transport["type"])
	}
	if network == "" {
		network = "tcp"
	}
	if network != "tcp" && network != "ws" && network != "h2" && network != "http" && network != "grpc" {
		return unsupportedError{"当前检测暂不支持该传输类型"}
	}
	if header := optionText(opts["header_type"]); network == "tcp" && header != "" && header != "none" {
		return unsupportedError{"当前检测暂不支持该 TCP 伪装参数"}
	}
	proxy["network"] = network
	value := func(keys ...string) any {
		for _, key := range keys {
			if nonempty(opts[key]) {
				return opts[key]
			}
			if nonempty(transport[key]) {
				return transport[key]
			}
		}
		return nil
	}
	path, host := value("path"), value("host")
	headers, _ := transport["headers"].(map[string]any)
	if !nonempty(host) && headers != nil {
		host = headers["Host"]
		if !nonempty(host) {
			host = headers["host"]
		}
	}
	switch network {
	case "ws":
		if _, exists := proxy["ws-opts"]; !exists {
			ws := map[string]any{}
			if nonempty(path) {
				ws["path"] = path
			}
			if headers != nil {
				ws["headers"] = headers
			} else if nonempty(host) {
				ws["headers"] = map[string]any{"Host": host}
			}
			if ed := value("ed", "max_early_data"); nonempty(ed) {
				n, err := strconv.Atoi(optionText(ed))
				if err != nil {
					return safeError("WebSocket early-data 参数无效")
				}
				ws["max-early-data"] = n
			}
			if eh := value("eh", "early_data_header_name"); nonempty(eh) {
				ws["early-data-header-name"] = eh
			}
			proxy["ws-opts"] = ws
		}
	case "h2", "http":
		key := network + "-opts"
		if _, exists := proxy[key]; !exists {
			httpOpts := map[string]any{}
			if network == "h2" {
				if nonempty(path) {
					httpOpts["path"] = path
				}
				if nonempty(host) {
					httpOpts["host"] = optionStrings(host)
				}
			} else {
				if nonempty(path) {
					httpOpts["path"] = optionStrings(path)
				}
				if headers != nil {
					httpOpts["headers"] = headers
				} else if nonempty(host) {
					httpOpts["headers"] = map[string]any{"Host": optionStrings(host)}
				}
			}
			proxy[key] = httpOpts
		}
	case "grpc":
		if _, exists := proxy["grpc-opts"]; !exists {
			proxy["grpc-opts"] = map[string]any{"grpc-service-name": optionText(value("serviceName", "service_name"))}
		}
	}
	return nil
}
func nonempty(value any) bool { return value != nil && value != "" }
func optionText(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}
func optionStrings(value any) any {
	if s, ok := value.(string); ok {
		return strings.Split(s, ",")
	}
	return value
}
