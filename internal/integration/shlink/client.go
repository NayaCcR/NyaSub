package shlink

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct{ HTTP *http.Client }

func New() *Client { return &Client{HTTP: &http.Client{Timeout: 15 * time.Second}} }

func (c *Client) Test(ctx context.Context, endpoint, apiKey string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(endpoint, "/")+"/rest/health", nil)
	if err != nil {
		return err
	}
	request.Header.Set("X-Api-Key", apiKey)
	response, err := c.HTTP.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("Shlink returned HTTP %d", response.StatusCode)
	}
	return nil
}

func (c *Client) Create(ctx context.Context, endpoint, apiKey, longURL string) (string, error) {
	payload, _ := json.Marshal(map[string]any{"longUrl": longURL, "findIfExists": true})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(endpoint, "/")+"/rest/v3/short-urls", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Api-Key", apiKey)
	response, err := c.HTTP.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("Shlink returned HTTP %d", response.StatusCode)
	}
	var result struct {
		ShortURL string `json:"shortUrl"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", err
	}
	if result.ShortURL == "" {
		return "", errors.New("Shlink returned no short URL")
	}
	return result.ShortURL, nil
}
