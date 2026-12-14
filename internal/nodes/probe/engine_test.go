package probe

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nayaccr/nyasub/internal/source/normalize"
)

func TestEngineURLGuardAndDNSPinning(t *testing.T) {
	for _, raw := range []string{"", "file:///tmp/test", "https://user:pass@example.com/a", "http://localhost/a", "http://127.0.0.1", "http://[::ffff:127.0.0.1]", "http://[::1]", "http://169.254.169.254/latest", "http://100.64.0.1", "http://192.0.2.1", "http://[2001:db8::1]", "http://[2002:7f00:1::1]", "http://example.com:0", "http://example.com/#fragment"} {
		if err := ValidateURL(raw); err == nil {
			t.Errorf("accepted unsafe target %q", raw)
		}
	}
	for _, raw := range []string{"https://example.com/file?token=secret", "http://1.1.1.1", "https://[2606:4700:4700::1111]/"} {
		if err := ValidateURL(raw); err != nil {
			t.Errorf("rejected public target %q: %v", raw, err)
		}
	}
	var calls int
	guard := &targetGuard{pinned: map[string]netip.Addr{}, lookup: func(context.Context, string) ([]netip.Addr, error) {
		calls++
		if calls == 1 {
			return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}}
	for i := 0; i < 2; i++ {
		ip, err := guard.resolve(context.Background(), "example.com")
		if err != nil || ip.String() != "1.1.1.1" {
			t.Fatalf("pin failed: %v %v", ip, err)
		}
	}
	if calls != 1 {
		t.Fatalf("resolved pinned host %d times", calls)
	}
	guard = &targetGuard{pinned: map[string]netip.Addr{}, lookup: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("10.0.0.1")}, nil
	}}
	if _, err := guard.resolve(context.Background(), "mixed.example"); err == nil {
		t.Fatal("accepted mixed public/private DNS")
	}
}

func TestEngineHTTPTraversesAuthenticatedPinnedProxy(t *testing.T) {
	var hits atomic.Int32
	engine := fakeHTTPProxyEngine(t, func(w *bufio.Writer, request *http.Request) {
		hits.Add(1)
		if request.Host != "speed.example" {
			t.Errorf("lost host: %q", request.Host)
		}
		fmt.Fprint(w, "HTTP/1.1 204 No Content\r\nConnection: close\r\n\r\n")
	}, nil)
	result := engine.Measure(context.Background(), testProbeNode(), ModeLatency, Options{LatencyURL: "http://speed.example/check", TimeoutMS: 500})
	if result.Status != "success" || result.LatencyMS == nil || hits.Load() != 1 {
		t.Fatalf("unexpected result: %+v hits=%d", result, hits.Load())
	}
}

func TestEngineDownloadBoundsAndFailures(t *testing.T) {
	for _, test := range []struct {
		name     string
		response string
		success  bool
		bytes    int64
	}{
		{"bounded body", "HTTP/1.1 200 OK\r\nContent-Length: 16\r\n\r\n0123456789abcdef", true, 8},
		{"empty", "HTTP/1.1 204 No Content\r\n\r\n", false, 0},
		{"bad status", "HTTP/1.1 403 Forbidden\r\nContent-Length: 4\r\n\r\noops", false, 0},
		{"truncated", "HTTP/1.1 200 OK\r\nContent-Length: 16\r\n\r\nabc", false, 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			engine := fakeHTTPProxyEngine(t, func(w *bufio.Writer, request *http.Request) {
				if request.Header.Get("Range") != "bytes=0-7" {
					t.Error("missing bounded Range")
				}
				fmt.Fprint(w, test.response)
			}, nil)
			result := engine.Measure(context.Background(), testProbeNode(), ModeDownload, Options{DownloadURL: "http://speed.example/file?token=do-not-log", MaxBytes: 8, DurationSeconds: 1, TimeoutMS: 500})
			if (result.Status == "success") != test.success || result.Bytes != test.bytes {
				t.Fatalf("unexpected measurement: %+v", result)
			}
			if test.success && (result.BytesPerSecond == nil || *result.BytesPerSecond <= 0) {
				t.Fatal("missing speed")
			}
			if strings.Contains(result.Error, "do-not-log") {
				t.Fatal("URL secret leaked")
			}
		})
	}
}

func TestEngineRejectsRedirectBeforeOpeningPrivateTunnel(t *testing.T) {
	var hits atomic.Int32
	engine := fakeHTTPProxyEngine(t, func(w *bufio.Writer, request *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, "HTTP/1.1 302 Found\r\nLocation: http://127.0.0.1/private\r\nContent-Length: 0\r\n\r\n")
	}, nil)
	result := engine.Measure(context.Background(), testProbeNode(), ModeLatency, Options{LatencyURL: "http://speed.example/redirect", TimeoutMS: 500})
	if result.Status != "error" || hits.Load() != 1 {
		t.Fatalf("unexpected result %+v hits=%d", result, hits.Load())
	}
	engine = fakeHTTPProxyEngine(t, func(w *bufio.Writer, request *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, "HTTP/1.1 302 Found\r\nLocation: http://private.example/private\r\nContent-Length: 0\r\n\r\n")
	}, nil)
	engine.lookupIP = func(ctx context.Context, host string) ([]netip.Addr, error) {
		if host == "private.example" {
			return []netip.Addr{netip.MustParseAddr("10.0.0.1")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}
	result = engine.Measure(context.Background(), testProbeNode(), ModeLatency, Options{LatencyURL: "http://speed.example/redirect", TimeoutMS: 500})
	if result.Status != "error" || hits.Load() != 2 {
		t.Fatalf("private DNS redirect wasn't blocked: %+v", result)
	}
}

func TestEngineCancellationAndTCPing(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			conn.Close()
		}
	}()
	node := testProbeNode()
	node.Port = listener.Addr().(*net.TCPAddr).Port
	result := NewEngine(EngineConfig{}).Measure(context.Background(), node, ModeTCPing, Options{TimeoutMS: 500})
	if result.Status != "success" || result.LatencyMS == nil {
		t.Fatalf("TCP connect failed: %+v", result)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result = NewEngine(EngineConfig{}).Measure(ctx, node, ModeTCPing, Options{})
	if result.Status != "cancelled" {
		t.Fatalf("unexpected result %+v", result)
	}
	engine := fakeHTTPProxyEngine(t, func(w *bufio.Writer, request *http.Request) {
		time.Sleep(300 * time.Millisecond)
		fmt.Fprint(w, "HTTP/1.1 204 No Content\r\n\r\n")
	}, nil)
	ctx, cancel = context.WithCancel(context.Background())
	time.AfterFunc(30*time.Millisecond, cancel)
	started := time.Now()
	result = engine.Measure(ctx, node, ModeLatency, Options{LatencyURL: "http://speed.example/check", TimeoutMS: 500})
	if result.Status != "cancelled" || time.Since(started) > 250*time.Millisecond {
		t.Fatalf("cancellation did not interrupt request: %+v", result)
	}
}

func TestEngineMissingCoreDoesNotFallbackDirect(t *testing.T) {
	engine := NewEngine(EngineConfig{CorePath: filepath.Join(t.TempDir(), "not-installed")})
	result := engine.Measure(context.Background(), testProbeNode(), ModeLatency, Options{LatencyURL: "https://example.com"})
	if result.Status != "unsupported" || engine.Capabilities().Latency.Available {
		t.Fatalf("unexpected %+v", result)
	}
}

func TestEnginePingUsesReplyRTTAndSystemLoopback(t *testing.T) {
	for _, sample := range []struct {
		output string
		ms     float64
	}{
		{"Reply from 127.0.0.1: bytes=32 time<1ms TTL=128", 1},
		{"来自 127.0.0.1 的回复: 字节=32 时间=12ms TTL=128", 12},
		{"64 bytes from 127.0.0.1: icmp_seq=1 ttl=64 time=0.047 ms\n--- stats ---", 0.047},
		{"64 bytes from ::1: icmp_seq=1 hlim=64 time=1,234 ms", 1.234},
	} {
		got, err := parsePingReply([]byte(sample.output))
		if err != nil || got != sample.ms {
			t.Fatalf("bad reply parse %q: %v %v", sample.output, got, err)
		}
	}
	if _, err := parsePingReply([]byte("Reply from 10.0.0.1: Destination host unreachable.")); err == nil {
		t.Fatal("unreachable reported as success")
	}
	engine := NewEngine(EngineConfig{})
	if !engine.Capabilities().Ping.Available {
		t.Skip("system ping not installed")
	}
	result := engine.Measure(context.Background(), testProbeNode(), ModePing, Options{TimeoutMS: 1000})
	if result.Status == "unsupported" {
		t.Skip(result.Error)
	}
	if result.Status != "success" || result.LatencyMS == nil {
		t.Fatalf("system loopback ping failed: %+v", result)
	}
}

func TestEngineDownloadSamplingDurationIsSuccess(t *testing.T) {
	engine := fakeHTTPProxyEngine(t, func(w *bufio.Writer, request *http.Request) {
		fmt.Fprint(w, "HTTP/1.1 200 OK\r\nConnection: close\r\n\r\n")
		for i := 0; i < 150; i++ {
			if _, err := w.WriteString(strings.Repeat("x", 1024)); err != nil {
				return
			}
			if err := w.Flush(); err != nil {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}, nil)
	result := engine.Measure(context.Background(), testProbeNode(), ModeDownload, Options{DownloadURL: "http://speed.example/stream", TimeoutMS: 500, DurationSeconds: 1, MaxBytes: 1 << 20})
	if result.Status != "success" || result.DurationMS < 950 || result.DurationMS > 1300 || result.BytesPerSecond == nil || result.Bytes < 1024 || result.Bytes >= 1<<20 {
		t.Fatalf("sampling duration failed: %+v", result)
	}
}

func fakeHTTPProxyEngine(t *testing.T, handler func(*bufio.Writer, *http.Request), cleanup func()) *Engine {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
				reader := bufio.NewReader(conn)
				connect, err := http.ReadRequest(reader)
				if err != nil {
					return
				}
				if connect.Method != http.MethodConnect || connect.Host != "1.1.1.1:80" || connect.Header.Get("Proxy-Authorization") != "Basic test" {
					t.Errorf("unsafe tunnel request: method=%s host=%s", connect.Method, connect.Host)
					return
				}
				fmt.Fprint(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
				request, err := http.ReadRequest(reader)
				if err != nil {
					return
				}
				writer := bufio.NewWriter(conn)
				handler(writer, request)
				writer.Flush()
			}()
		}
	}()
	t.Cleanup(func() {
		listener.Close()
		wg.Wait()
		if cleanup != nil {
			cleanup()
		}
	})
	engine := NewEngine(EngineConfig{})
	engine.corePath = "test-core"
	engine.lookupIP = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}
	engine.startProxy = func(context.Context, normalize.Node) (*proxySession, error) {
		return &proxySession{address: listener.Addr().String(), auth: "Basic test"}, nil
	}
	return engine
}

func testProbeNode() normalize.Node {
	return normalize.Node{Name: "fixture", Protocol: "vless", Server: "127.0.0.1", Port: 12345, Options: map[string]any{"uuid": "00000000-0000-0000-0000-000000000001", "encryption": "none", "type": "tcp"}}
}

// This optional integration test uses the actual installed Mihomo executable
// and an in-process VLESS server. It never reaches an external node or URL.
func TestEngineRealMihomoVLESS(t *testing.T) {
	core := os.Getenv("NYASUB_TEST_MIHOMO_PATH")
	if core == "" {
		t.Skip("set NYASUB_TEST_MIHOMO_PATH for the isolated real-core test")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var hits atomic.Int32
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				header := make([]byte, 18)
				if _, err = io.ReadFull(conn, header); err != nil {
					return
				}
				if header[0] != 0 || header[16] != 1 {
					t.Error("bad VLESS version or UUID")
					return
				}
				if _, err = io.CopyN(io.Discard, conn, int64(header[17])); err != nil {
					return
				}
				command := make([]byte, 4)
				if _, err = io.ReadFull(conn, command); err != nil {
					return
				}
				if command[0] != 1 || binary.BigEndian.Uint16(command[1:3]) != 80 || command[3] != 1 {
					t.Errorf("unexpected VLESS command %v", command)
					return
				}
				ip := make([]byte, 4)
				if _, err = io.ReadFull(conn, ip); err != nil {
					return
				}
				if net.IP(ip).String() != "1.1.1.1" {
					t.Errorf("VLESS destination was not pinned: %v", ip)
					return
				}
				conn.Write([]byte{0, 0})
				request, err := http.ReadRequest(bufio.NewReader(conn))
				if err != nil {
					return
				}
				if request.Host != "speed.example" {
					t.Errorf("lost Host: %q", request.Host)
					return
				}
				hits.Add(1)
				if request.URL.Path == "/204" {
					fmt.Fprint(conn, "HTTP/1.1 204 No Content\r\nConnection: close\r\n\r\n")
				} else {
					body := strings.Repeat("x", 64<<10)
					fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
				}
			}()
		}
	}()
	t.Cleanup(func() { listener.Close(); wg.Wait() })
	node := testProbeNode()
	node.Port = listener.Addr().(*net.TCPAddr).Port
	workDir := t.TempDir()
	engine := NewEngine(EngineConfig{CorePath: core, WorkDir: workDir})
	engine.lookupIP = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}
	for _, mode := range []Mode{ModeLatency, ModeDownload} {
		result := engine.Measure(context.Background(), node, mode, Options{LatencyURL: "http://speed.example/204", DownloadURL: "http://speed.example/file", TimeoutMS: 3000, DurationSeconds: 1, MaxBytes: 32 << 10})
		if result.Status != "success" || result.LatencyMS == nil {
			t.Fatalf("real core %s failed: %+v", mode, result)
		}
		if mode == ModeDownload && (result.Bytes != 32<<10 || result.BytesPerSecond == nil) {
			t.Fatalf("download bound failed: %+v", result)
		}
	}
	if hits.Load() != 2 {
		t.Fatalf("expected two actual VLESS requests, got %d", hits.Load())
	}
	entries, err := os.ReadDir(workDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("secret temporary configuration not removed: count=%d err=%v", len(entries), err)
	}
}
