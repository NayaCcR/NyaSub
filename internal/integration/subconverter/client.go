package subconverter

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/provider"
)

type Client struct {
	HTTP          *http.Client
	DB            *database.DB
	Box           *crypto.Box
	PublicBaseURL string
}

func New(db *database.DB, box *crypto.Box, publicBaseURL string) *Client {
	return &Client{HTTP: &http.Client{Timeout: 45 * time.Second}, DB: db, Box: box, PublicBaseURL: strings.TrimRight(publicBaseURL, "/")}
}

func (c *Client) Convert(ctx context.Context, configured provider.Provider, input provider.Request) (provider.Response, error) {
	if err := provider.Validate(configured); err != nil {
		return provider.Response{}, err
	}
	routing, err := buildImportedRouting(input)
	if err != nil {
		return provider.Response{}, err
	}
	var lines []string
	for _, node := range input.Nodes {
		uri, err := node.URI()
		if err != nil && routing != nil {
			return provider.Response{}, fmt.Errorf("serialize node %q for imported routing: %w", node.Name, err)
		}
		if err == nil {
			lines = append(lines, uri)
		}
	}
	if len(lines) == 0 {
		return provider.Response{}, errors.New("no nodes can be serialized for SubConverter")
	}
	nodes := []byte(base64.StdEncoding.EncodeToString([]byte(strings.Join(lines, "\n"))))
	rules, _ := json.Marshal(map[string]json.RawMessage{"rule_payload": input.RulePayload, "parameters": input.Parameters})
	if routing != nil {
		rules = routing.config
	}
	endpoint, err := url.Parse(configured.Endpoint)
	if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") {
		return provider.Response{}, errors.New("invalid SubConverter endpoint")
	}
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/sub"
	query := endpoint.Query()
	query.Set("target", input.TargetFormat)
	for key, value := range decodeStringParameters(input.Parameters) {
		query.Set(key, value)
	}
	// NyaSub calls Mihomo-compatible YAML "clash-meta". Upstream SubConverter
	// accepts only clash/clashr, with new_name selecting the modern YAML keys.
	// See src/handler/interfaces.cpp (target dispatch and argClashNewField).
	if query.Get("target") == "clash-meta" {
		query.Set("target", "clash")
		query.Set("new_name", "true")
	}
	if routing != nil {
		if err := routing.applyQuery(query, c.PublicBaseURL, ""); err != nil {
			return provider.Response{}, err
		}
	}
	ticket, err := c.createTicket(ctx, configured.ID, nodes, rules)
	if err != nil {
		return provider.Response{}, err
	}
	query.Set("url", c.PublicBaseURL+"/internal/converter-input/"+ticket)
	if routing != nil {
		query.Set("config", c.PublicBaseURL+"/internal/converter-rules/"+ticket)
	}
	endpoint.RawQuery = query.Encode()
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	started := time.Now()
	response, err := c.HTTP.Do(request)
	if err != nil {
		return provider.Response{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, (16<<20)+1))
	if err != nil {
		return provider.Response{}, err
	}
	if len(body) > 16<<20 {
		return provider.Response{}, errors.New("SubConverter response exceeds 16 MiB")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return provider.Response{}, fmt.Errorf("SubConverter returned HTTP %d", response.StatusCode)
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return provider.Response{}, errors.New("SubConverter returned an empty configuration")
	}
	if routing != nil {
		if err := routing.validateResponse(query.Get("target"), body); err != nil {
			return provider.Response{}, err
		}
	}
	contentType := response.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "text/plain; charset=utf-8"
	}
	return provider.Response{Body: body, ContentType: contentType, Duration: time.Since(started)}, nil
}

func (c *Client) Test(ctx context.Context, configured provider.Provider) (json.RawMessage, error) {
	endpoint := strings.TrimRight(configured.Endpoint, "/") + "/version"
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	response, err := c.HTTP.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("SubConverter returned HTTP %d", response.StatusCode)
	}
	return json.RawMessage(`{"targets":["clash","clash-meta","singbox","surge","v2ray"]}`), nil
}

func (c *Client) createTicket(ctx context.Context, providerID string, nodes, rules []byte) (string, error) {
	ticket, err := crypto.RandomToken(32)
	if err != nil {
		return "", err
	}
	nodesCipher, nodesNonce, err := c.Box.Encrypt(nodes, []byte("converter-ticket-nodes"))
	if err != nil {
		return "", err
	}
	rulesCipher, rulesNonce, err := c.Box.Encrypt(rules, []byte("converter-ticket-rules"))
	if err != nil {
		return "", err
	}
	_, err = c.DB.Exec(ctx, `INSERT INTO converter_tickets(ticket_hash,provider_id,nodes_ciphertext,nodes_nonce,rules_ciphertext,rules_nonce,expires_at) VALUES($1,$2,$3,$4,$5,$6,now()+interval '2 minutes')`, c.Box.Digest([]byte(ticket)), providerID, nodesCipher, nodesNonce, rulesCipher, rulesNonce)
	return ticket, err
}

func (c *Client) Redeem(ctx context.Context, ticket string, rules bool) ([]byte, error) {
	var nodesCipher, nodesNonce, rulesCipher, rulesNonce []byte
	err := c.DB.QueryRow(ctx, `UPDATE converter_tickets SET used_count=used_count+1 WHERE ticket_hash=$1 AND expires_at>now() AND used_count<max_uses RETURNING nodes_ciphertext,nodes_nonce,rules_ciphertext,rules_nonce`, c.Box.Digest([]byte(ticket))).Scan(&nodesCipher, &nodesNonce, &rulesCipher, &rulesNonce)
	if err != nil {
		return nil, errors.New("converter ticket is invalid or expired")
	}
	if rules {
		return c.Box.Decrypt(rulesCipher, rulesNonce, []byte("converter-ticket-rules"))
	}
	return c.Box.Decrypt(nodesCipher, nodesNonce, []byte("converter-ticket-nodes"))
}

func decodeStringParameters(raw json.RawMessage) map[string]string {
	var values map[string]any
	_ = json.Unmarshal(raw, &values)
	result := map[string]string{}
	for key, value := range values {
		if text, ok := value.(string); ok {
			result[key] = text
		}
	}
	return result
}
