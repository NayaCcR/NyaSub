package redis

import (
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
	if _, err = conn.Write([]byte("*1\r\n$4\r\nPING\r\n")); err != nil {
		return err
	}
	buf := make([]byte, 64)
	n, err := conn.Read(buf)
	if err != nil {
		return err
	}
	if n < 5 || !strings.HasPrefix(string(buf[:n]), "+PONG") {
		return fmt.Errorf("redis ping failed")
	}
	return nil
}
