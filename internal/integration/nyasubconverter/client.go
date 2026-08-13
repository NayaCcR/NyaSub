package nyasubconverter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nayaccr/nyasub/internal/provider"
)

const maxResponseBytes = 16 << 20

type Client struct{ HTTP *http.Client }

func New() *Client { return &Client{HTTP: &http.Client{Timeout: 45 * time.Second}} }

func (c *Client) Convert(ctx context.Context, configured provider.Provider, input provider.Request) (provider.Response, error) {
	if err := provider.Validate(configured); err != nil {
		return provider.Response{}, err
	}
	endpoint, err := endpointURL(configured.Endpoint, "/api/v1/convert")
	if err != nil {
		return provider.Response{}, err
	}
	body, err := json.Marshal(input)
	if err != nil {
		return provider.Response{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return provider.Response{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/octet-stream, application/json;q=0.5")
	if configured.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+configured.APIKey)
	}
	started := time.Now()
	response, err := c.do(configured, request)
	if err != nil {
		return provider.Response{}, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return provider.Response{}, fmt.Errorf("read provider response: %w", err)
	}
	if len(data) > maxResponseBytes {
		return provider.Response{}, errors.New("provider response exceeds 16 MiB")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return provider.Response{}, fmt.Errorf("provider returned HTTP %d", response.StatusCode)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return provider.Response{}, errors.New("provider returned an empty configuration")
	}
	contentType := response.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return provider.Response{Body: data, ContentType: contentType, Duration: time.Since(started), Headers: safeHeaders(response.Header)}, nil
}

func (c *Client) Test(ctx context.Context, configured provider.Provider) (json.RawMessage, error) {
	endpoint, err := endpointURL(configured.Endpoint, "/api/v1/capabilities")
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if configured.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+configured.APIKey)
	}
	response, err := c.do(configured, request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("provider returned HTTP %d", response.StatusCode)
	}
	if !json.Valid(data) {
		return nil, errors.New("capabilities response is not JSON")
	}
	return data, nil
}

func (c *Client) do(configured provider.Provider, request *http.Request) (*http.Response, error) {
	client := c.HTTP
	if configured.Timeout > 0 {
		clone := *client
		clone.Timeout = configured.Timeout
		client = &clone
	}
	return client.Do(request)
}

func endpointURL(base, path string) (string, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("provider endpoint must be an absolute HTTP(S) URL")
	}
	if strings.HasSuffix(u.Path, path) {
		return u.String(), nil
	}
	u.Path = strings.TrimRight(u.Path, "/") + path
	return u.String(), nil
}

func safeHeaders(header http.Header) map[string]string {
	result := map[string]string{}
	for _, key := range []string{"Profile-Update-Interval", "Subscription-Userinfo", "X-Converter-Provider"} {
		if value := header.Get(key); value != "" {
			result[key] = value
		}
	}
	return result
}
