package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/nayaccr/nyasub/internal/source/normalize"
)

type Type string

const (
	TypeNyaSubConverter Type = "nyasub_converter"
	TypeSubConverter    Type = "subconverter"
	TypeCustomHTTP      Type = "custom_http"
)

type Provider struct {
	ID             string          `json:"id"`
	OrganizationID string          `json:"organization_id"`
	OwnerUserID    string          `json:"owner_user_id,omitempty"`
	Name           string          `json:"name"`
	Type           Type            `json:"type"`
	Endpoint       string          `json:"endpoint"`
	APIKey         string          `json:"-"`
	Status         string          `json:"status"`
	PrivacyLevel   string          `json:"privacy_level"`
	Visibility     string          `json:"visibility"`
	Capabilities   json.RawMessage `json:"capabilities"`
	Timeout        time.Duration   `json:"-"`
	Revision       int64           `json:"revision"`
	Enabled        bool            `json:"enabled"`
}

type Request struct {
	SchemaVersion int              `json:"schema_version"`
	TargetFormat  string           `json:"target_format"`
	Nodes         []normalize.Node `json:"nodes"`
	Groups        json.RawMessage  `json:"groups,omitempty"`
	RulePayload   json.RawMessage  `json:"rule_payload"`
	Parameters    json.RawMessage  `json:"parameters"`
}

type Response struct {
	Body        []byte
	ContentType string
	Headers     map[string]string
	Duration    time.Duration
}

type Converter interface {
	Convert(ctx context.Context, configured Provider, request Request) (Response, error)
	Test(ctx context.Context, configured Provider) (json.RawMessage, error)
}

type Registry struct {
	mu      sync.RWMutex
	clients map[Type]Converter
}

func NewRegistry() *Registry { return &Registry{clients: make(map[Type]Converter)} }
func (r *Registry) Register(kind Type, converter Converter) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.clients[kind] = converter
}
func (r *Registry) Converter(kind Type) (Converter, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	converter, ok := r.clients[kind]
	if !ok {
		return nil, fmt.Errorf("no converter registered for %q", kind)
	}
	return converter, nil
}

func Validate(configured Provider) error {
	if !configured.Enabled {
		return errors.New("provider is disabled")
	}
	if configured.Endpoint == "" {
		return errors.New("provider endpoint is required")
	}
	switch configured.Visibility {
	case "private", "organization", "public":
	default:
		return fmt.Errorf("invalid visibility %q", configured.Visibility)
	}
	switch configured.PrivacyLevel {
	case "local", "trusted", "external":
	default:
		return fmt.Errorf("invalid privacy level %q", configured.PrivacyLevel)
	}
	return nil
}
