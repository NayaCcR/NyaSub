package redis

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

// Client is a tiny optional Redis health/coordination client. The core data
// model never depends on Redis, so deployments can run without it.
type Client struct {
	URL     string
	Timeout time.Duration
}

func New(raw string) *Client    { return &Client{URL: raw, Timeout: 2 * time.Second} }
func (c *Client) Enabled() bool { return strings.TrimSpace(c.URL) != "" }

func respCommand(args ...string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, arg := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(arg), arg)
	}
	return []byte(b.String())
}

func sendExpectPrefix(conn net.Conn, reader *bufio.Reader, prefix string, args ...string) error {
	if _, err := conn.Write(respCommand(args...)); err != nil {
		return err
	}
	line, err := reader.ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(line, prefix) {
		return fmt.Errorf("unexpected redis response: %s", strings.TrimSpace(line))
	}
	return nil
}

func (c *Client) Ping(ctx context.Context) error {
	if !c.Enabled() {
		return nil
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return err
	}
	host := u.Host
	if !strings.Contains(host, ":") {
		host += ":6379"
	}
	dialer := net.Dialer{Timeout: c.Timeout}
	conn, err := dialer.DialContext(ctx, "tcp", host)
	if err != nil {
		return fmt.Errorf("redis dial: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(c.Timeout))

	reader := bufio.NewReader(conn)
	if u.User != nil {
		username := u.User.Username()
		password, hasPassword := u.User.Password()
		if hasPassword && password != "" {
			if username != "" && username != "default" {
				if err := sendExpectPrefix(conn, reader, "+OK", "AUTH", username, password); err != nil {
					return fmt.Errorf("redis auth failed: %w", err)
				}
			} else {
				if err := sendExpectPrefix(conn, reader, "+OK", "AUTH", password); err != nil {
					return fmt.Errorf("redis auth failed: %w", err)
				}
			}
		}
	}

	if dbStr := strings.Trim(u.Path, "/"); dbStr != "" && dbStr != "0" {
		if err := sendExpectPrefix(conn, reader, "+OK", "SELECT", dbStr); err != nil {
			return fmt.Errorf("redis select db failed: %w", err)
		}
	}

	if err := sendExpectPrefix(conn, reader, "+PONG", "PING"); err != nil {
		return fmt.Errorf("redis ping failed: %w", err)
	}
	return nil
}
