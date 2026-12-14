package probe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nayaccr/nyasub/internal/source/normalize"
)

// Engine makes measurements from the NyaSub server. A proxy request always
// traverses the selected node, including HTTP requests to an IP literal.
type Engine struct {
	config     EngineConfig
	corePath   string
	pingPath   string
	lookupIP   func(context.Context, string) ([]netip.Addr, error)
	startProxy func(context.Context, normalize.Node) (*proxySession, error)
}

func NewEngine(config EngineConfig) *Engine {
	e := &Engine{config: config}
	core := config.CorePath
	if core == "" {
		candidate := filepath.Join("data", "tools", "mihomo")
		if runtime.GOOS == "windows" {
			candidate += ".exe"
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			core = candidate
		} else {
			core = "mihomo"
		}
	}
	e.corePath, _ = exec.LookPath(core)
	if e.corePath != "" {
		e.corePath, _ = filepath.Abs(e.corePath)
	}
	e.pingPath, _ = exec.LookPath("ping")
	e.lookupIP = func(ctx context.Context, host string) ([]netip.Addr, error) {
		return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	}
	e.startProxy = e.startMihomo
	return e
}

func (e *Engine) Capabilities() Capabilities {
	ping := Capability{Available: e.pingPath != ""}
	if !ping.Available {
		ping.Reason = "服务器未安装系统 ping 工具"
	}
	core := Capability{Available: e.corePath != ""}
	if !core.Available {
		core.Reason = "服务器未配置 Mihomo；请设置 NYASUB_PROBE_CORE_PATH"
	}
	return Capabilities{Ping: ping, TCPing: Capability{Available: true}, Latency: core, Download: core}
}

type unsupportedError struct{ reason string }

func (e unsupportedError) Error() string { return e.reason }

func (e *Engine) Measure(ctx context.Context, node normalize.Node, mode Mode, opts Options) Measurement {
	m := Measurement{Mode: mode, Status: "error", CheckedAt: time.Now().UTC()}
	if ctx.Err() != nil {
		m.Status, m.Error = "cancelled", "检测已取消"
		return m
	}
	if !validNodeHost(node.Server) || node.Port < 1 || node.Port > 65535 {
		m.Error = "节点服务器地址或端口无效"
		return m
	}
	timeout := time.Duration(opts.TimeoutMS) * time.Millisecond
	if timeout < 500*time.Millisecond || timeout > 30*time.Second {
		timeout = 5 * time.Second
	}
	var err error
	switch mode {
	case ModePing:
		var ms float64
		ms, err = e.ping(ctx, node.Server, timeout)
		if err == nil {
			m.LatencyMS = &ms
		}
	case ModeTCPing:
		measureCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		start := time.Now()
		var conn net.Conn
		conn, err = (&net.Dialer{}).DialContext(measureCtx, "tcp", net.JoinHostPort(node.Server, strconv.Itoa(node.Port)))
		if err == nil {
			ms := float64(time.Since(start)) / float64(time.Millisecond)
			m.LatencyMS = &ms
			conn.Close()
		}
	case ModeLatency, ModeDownload:
		err = e.measureHTTP(ctx, node, mode, opts, timeout, &m)
	default:
		err = unsupportedError{"不支持的检测类型"}
	}
	if err == nil {
		m.Status = "success"
		return m
	}
	var unsupported unsupportedError
	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		m.Status, m.Error = "cancelled", "检测已取消"
	} else if errors.As(err, &unsupported) {
		m.Status, m.Error = "unsupported", unsupported.reason
	} else {
		m.Error = publicMeasurementError(err)
	}
	return m
}

func validNodeHost(host string) bool {
	return host != "" && len(host) <= 253 && !strings.HasPrefix(host, "-") && !strings.ContainsAny(host, " /\\\t\r\n\x00")
}

type safeError string

func (e safeError) Error() string { return string(e) }

func publicMeasurementError(err error) string {
	var safe safeError
	if errors.As(err, &safe) {
		return string(safe)
	}
	var timeout net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout()) {
		return "检测超时"
	}
	// Never forward core output or url.Error: either can contain credentials or
	// a signed download URL. Detailed node configuration stays in its own editor.
	return "连接失败，请检查节点配置、目标地址与服务器网络"
}

func (e *Engine) measureHTTP(ctx context.Context, node normalize.Node, mode Mode, opts Options, timeout time.Duration, m *Measurement) error {
	if e.corePath == "" {
		return unsupportedError{e.Capabilities().Latency.Reason}
	}
	target := opts.LatencyURL
	if target == "" {
		target = "https://www.gstatic.com/generate_204"
	}
	if mode == ModeDownload {
		target = opts.DownloadURL
	}
	if err := ValidateURL(target); err != nil {
		return err
	}
	guard := &targetGuard{lookup: e.lookupIP, pinned: make(map[string]netip.Addr)}
	validationCtx, cancelValidation := context.WithTimeout(ctx, timeout)
	u, _ := url.Parse(target)
	_, err := guard.resolve(validationCtx, u.Hostname())
	cancelValidation()
	if err != nil {
		return err
	}
	coreCtx, cancelCore := context.WithCancel(ctx)
	defer cancelCore()
	session, err := e.startProxy(coreCtx, node)
	if err != nil {
		return err
	}
	defer session.close()
	transport := &http.Transport{
		DialContext: session.dialContext(guard), TLSHandshakeTimeout: timeout,
		ResponseHeaderTimeout: timeout, DisableCompression: true,
		DisableKeepAlives: true, MaxResponseHeaderBytes: 32 << 10,
		ForceAttemptHTTP2: false,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return safeError("测试链接重定向次数过多")
		}
		if err := ValidateURL(req.URL.String()); err != nil {
			return err
		}
		_, err := guard.resolve(req.Context(), req.URL.Hostname())
		return err
	}}
	duration := time.Duration(opts.DurationSeconds) * time.Second
	if duration < time.Second || duration > 30*time.Second {
		duration = 10 * time.Second
	}
	maxBytes := opts.MaxBytes
	if maxBytes < 1 || maxBytes > 256<<20 {
		maxBytes = 64 << 20
	}
	requestBudget := timeout
	if mode == ModeDownload {
		requestBudget += duration
	}
	requestCtx, cancelRequest := context.WithTimeout(ctx, requestBudget)
	defer cancelRequest()
	req, _ := http.NewRequestWithContext(requestCtx, http.MethodGet, target, nil)
	req.Header.Set("User-Agent", "NyaSub-Node-Probe/1.0")
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Cache-Control", "no-cache")
	if mode == ModeDownload {
		req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", maxBytes-1))
	}
	started := time.Now()
	response, err := client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return safeError(fmt.Sprintf("测试地址返回 HTTP %d", response.StatusCode))
	}
	latency := float64(time.Since(started)) / float64(time.Millisecond)
	m.LatencyMS = &latency
	if mode == ModeLatency {
		return nil
	}
	if response.StatusCode == http.StatusNoContent {
		return safeError("测试地址未提供可下载的内容")
	}
	// The speed is body bytes divided by transfer time. Handshake/TTFB is
	// reported independently as latency, and startup/DNS are excluded.
	transferStart := time.Now()
	timer := time.AfterFunc(duration, cancelRequest)
	defer timer.Stop()
	count, copyErr := io.Copy(io.Discard, io.LimitReader(response.Body, maxBytes))
	elapsed := time.Since(transferStart)
	m.Bytes, m.DurationMS = count, elapsed.Milliseconds()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if count == 0 {
		if copyErr != nil {
			return copyErr
		}
		return safeError("测试文件为空，无法计算下载速度")
	}
	// Reaching the chosen sampling duration is an ordinary completion, but a
	// prematurely truncated response remains an error even if bytes arrived.
	if copyErr != nil && !(requestCtx.Err() != nil && elapsed >= duration-10*time.Millisecond) {
		return copyErr
	}
	rate := float64(count) / elapsed.Seconds()
	m.BytesPerSecond = &rate
	return nil
}

// ValidateURL checks syntax and literal addresses without performing network
// access. Every DNS result is also checked and pinned immediately before use.
func ValidateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 4096 || u == nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return safeError("测试链接须为不含用户名、密码或片段的 HTTP/HTTPS 地址")
	}
	if strings.ContainsAny(raw, "\r\n\x00\\") || strings.Contains(u.Hostname(), "%") {
		return safeError("测试链接格式无效")
	}
	if p := u.Port(); p != "" {
		port, err := strconv.Atoi(p)
		if err != nil || port < 1 || port > 65535 {
			return safeError("测试链接端口无效")
		}
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") || !strings.Contains(host, ".") && net.ParseIP(host) == nil {
		return safeError("测试链接必须指向公网地址")
	}
	if ip, err := netip.ParseAddr(host); err == nil && !publicIP(ip) {
		return safeError("测试链接必须指向公网地址")
	}
	return nil
}

var reservedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
}

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, prefix := range reservedNetworks {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

type targetGuard struct {
	lookup func(context.Context, string) ([]netip.Addr, error)
	mu     sync.Mutex
	pinned map[string]netip.Addr
}

func (g *targetGuard) resolve(ctx context.Context, host string) (netip.Addr, error) {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	g.mu.Lock()
	defer g.mu.Unlock()
	if ip, ok := g.pinned[host]; ok {
		return ip, nil
	}
	var ips []netip.Addr
	if literal, err := netip.ParseAddr(host); err == nil {
		ips = []netip.Addr{literal}
	} else {
		var err error
		ips, err = g.lookup(ctx, host)
		if err != nil {
			return netip.Addr{}, safeError("无法解析测试地址")
		}
	}
	if len(ips) == 0 {
		return netip.Addr{}, safeError("测试地址没有可用的 DNS 记录")
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return netip.Addr{}, safeError("测试地址解析到了内网或保留地址")
		}
	}
	// Prefer IPv4 when both families exist. The same vetted literal is sent in
	// CONNECT, so the remote node cannot re-resolve a rebinding hostname.
	selected := ips[0].Unmap()
	for _, ip := range ips {
		if ip.Unmap().Is4() {
			selected = ip.Unmap()
			break
		}
	}
	g.pinned[host] = selected
	return selected, nil
}
