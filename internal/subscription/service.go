package subscription

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/profiles"
	"github.com/nayaccr/nyasub/internal/provider"
	"github.com/nayaccr/nyasub/internal/rules"
	"github.com/nayaccr/nyasub/internal/source/normalize"
)

var (
	ErrInvalidToken   = errors.New("subscription token is invalid")
	ErrFormatMismatch = errors.New("format does not match the token profile")
	ErrNotAssigned    = errors.New("profile is not assigned to this user")
)

type Service struct {
	DB        *database.DB
	Box       *appcrypto.Box
	Providers *provider.Registry
	FreshFor  time.Duration
	StaleFor  time.Duration
	PublicURL string
}

type Result struct {
	Body        []byte
	ContentType string
	Headers     map[string]string
	Stale       bool
}

type Subscription struct {
	ProfileID       string `json:"profile_id"`
	ProfileName     string `json:"profile_name"`
	TargetFormat    string `json:"target_format"`
	ProviderName    string `json:"provider_name"`
	ProviderStatus  string `json:"provider_status"`
	RuleName        string `json:"rule_name"`
	TokenPrefix     string `json:"token_prefix,omitempty"`
	URL             string `json:"url,omitempty"`
	ShortURL        string `json:"short_url,omitempty"`
	ShortLinkStatus string `json:"short_link_status"`
	Enabled         bool   `json:"enabled"`
}

type resolved struct {
	TokenID      string
	UserID       string
	TokenVersion int64
	ProfileID    string
	ProfileName  string
	ProfileRev   int64
	TargetFormat string
	Parameters   json.RawMessage
	Selection    profiles.Selection
	Rule         rules.Template
	Provider     provider.Provider
}

func (s *Service) Resolve(ctx context.Context, rawToken, requestedFormat string) (Result, error) {
	item, err := s.resolveToken(ctx, rawToken)
	if err != nil {
		return Result{}, err
	}
	if requestedFormat != "" && requestedFormat != item.TargetFormat {
		return Result{}, ErrFormatMismatch
	}
	nodes, sourceVersions, err := s.loadNodes(ctx, item.UserID)
	if err != nil {
		return Result{}, err
	}
	nodes = item.Selection.Apply(nodes)
	nodes, err = rules.Apply(item.Rule, nodes)
	if err != nil {
		return Result{}, err
	}
	if len(nodes) == 0 {
		return Result{}, errors.New("profile rules excluded every node")
	}
	nodes = uniqueNodeNames(nodes)
	groups, err := distributionGroups(item.Rule.RulePayload, nodes)
	if err != nil {
		return Result{}, err
	}

	cacheKey, metadata, err := s.cacheIdentity(item, sourceVersions)
	if err != nil {
		return Result{}, err
	}
	if cached, ok := s.readCache(ctx, item.TokenID, cacheKey, false); ok {
		_, _ = s.DB.Exec(ctx, `UPDATE tokens SET last_used_at=now() WHERE id=$1`, item.TokenID)
		return s.applyTrafficHeaders(ctx, item.UserID, nodes, cached)
	}

	converter, err := s.Providers.Converter(item.Provider.Type)
	if err != nil {
		return Result{}, err
	}
	var response provider.Response
	var convertErr error
	if item.Provider.Status == "unavailable" {
		convertErr = errors.New("provider circuit is open")
	} else {
		response, convertErr = converter.Convert(ctx, item.Provider, provider.Request{SchemaVersion: 1, TargetFormat: item.TargetFormat, Nodes: nodes, Groups: groups, RulePayload: item.Rule.RulePayload, Parameters: item.Parameters})
	}
	if convertErr != nil {
		if cached, ok := s.readCache(ctx, item.TokenID, cacheKey, true); ok {
			cached.Stale = true
			return s.applyTrafficHeaders(ctx, item.UserID, nodes, cached)
		}
		return Result{}, fmt.Errorf("converter failed: %w", convertErr)
	}
	metadata["duration_ms"] = response.Duration.Milliseconds()
	metadata["response_headers"] = response.Headers
	if err := s.writeCache(ctx, item, cacheKey, metadata, response); err != nil {
		return Result{}, err
	}
	_, _ = s.DB.Exec(ctx, `UPDATE tokens SET last_used_at=now() WHERE id=$1`, item.TokenID)
	return s.applyTrafficHeaders(ctx, item.UserID, nodes, Result{Body: response.Body, ContentType: response.ContentType, Headers: response.Headers})
}

func (s *Service) resolveToken(ctx context.Context, rawToken string) (resolved, error) {
	if rawToken == "" {
		return resolved{}, ErrInvalidToken
	}
	var item resolved
	var providerKind string
	var apiCipher, apiNonce []byte
	var owner sql.NullString
	var timeoutSeconds int
	var selection []byte
	var parameters, filters, transforms, payload, capabilities []byte
	err := s.DB.QueryRow(ctx, `
		SELECT t.id,t.user_id,t.version,p.id,p.name,p.revision,p.target_format,p.parameters,
		       r.id,r.name,r.node_filter,r.node_transform,r.rule_payload,r.revision,r.enabled,
		       cp.id,cp.organization_id,cp.owner_user_id,cp.name,cp.type,cp.endpoint,cp.api_key_ciphertext,cp.api_key_nonce,
		       cp.status,cp.privacy_level,cp.visibility,cp.capabilities,cp.timeout_seconds,cp.revision,cp.enabled,p.selection
		FROM tokens t
		JOIN users u ON u.id=t.user_id AND u.status='active'
		JOIN converter_profiles p ON p.id=t.profile_id AND p.enabled
		JOIN user_profile_assignments upa ON upa.user_id=t.user_id AND upa.profile_id=t.profile_id
		JOIN rule_templates r ON r.id=p.rule_template_id AND r.enabled
		JOIN converter_providers cp ON cp.id=p.provider_id AND cp.enabled
		WHERE t.token_hash=$1 AND t.enabled`, s.Box.Digest([]byte(rawToken))).Scan(
		&item.TokenID, &item.UserID, &item.TokenVersion, &item.ProfileID, &item.ProfileName, &item.ProfileRev, &item.TargetFormat, &parameters,
		&item.Rule.ID, &item.Rule.Name, &filters, &transforms, &payload, &item.Rule.Revision, &item.Rule.Enabled,
		&item.Provider.ID, &item.Provider.OrganizationID, &owner, &item.Provider.Name, &providerKind, &item.Provider.Endpoint, &apiCipher, &apiNonce,
		&item.Provider.Status, &item.Provider.PrivacyLevel, &item.Provider.Visibility, &capabilities, &timeoutSeconds, &item.Provider.Revision, &item.Provider.Enabled, &selection,
	)
	if errors.Is(err, database.ErrNoRows) {
		return resolved{}, ErrInvalidToken
	}
	if err != nil {
		return resolved{}, fmt.Errorf("resolve subscription token: %w", err)
	}
	item.Provider.Type = provider.Type(providerKind)
	item.Parameters, item.Rule.NodeFilter, item.Rule.NodeTransform, item.Rule.RulePayload, item.Provider.Capabilities = parameters, filters, transforms, payload, capabilities
	if err := json.Unmarshal(selection, &item.Selection); err != nil {
		return resolved{}, err
	}
	item.Provider.Timeout = time.Duration(timeoutSeconds) * time.Second
	if owner.Valid {
		item.Provider.OwnerUserID = owner.String
	}
	if len(apiCipher) > 0 {
		plain, err := s.Box.Decrypt(apiCipher, apiNonce, []byte("provider-api-key:"+item.Provider.ID))
		if err != nil {
			return resolved{}, err
		}
		item.Provider.APIKey = string(plain)
	}
	return item, nil
}

func (s *Service) loadNodes(ctx context.Context, userID string) ([]normalize.Node, map[string]int64, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT sn.id,COALESCE(o.payload_ciphertext,sn.payload_ciphertext),COALESCE(o.payload_nonce,sn.payload_nonce),ss.id,ss.content_version
		FROM source_nodes sn JOIN subscription_sources ss ON ss.id=sn.source_id AND ss.enabled AND ss.deleted_at IS NULL
		LEFT JOIN source_node_overrides o ON o.node_id=sn.id
		JOIN user_source_assignments usa ON usa.source_id=ss.id AND usa.user_id=$1
		WHERE COALESCE(o.enabled,true)
		ORDER BY ss.name,sn.position`, userID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var nodes []normalize.Node
	versions := map[string]int64{}
	nodeIndexes := map[string]int{}
	for rows.Next() {
		var cipher, nonce []byte
		var nodeID, sourceID string
		var version int64
		if err := rows.Scan(&nodeID, &cipher, &nonce, &sourceID, &version); err != nil {
			return nil, nil, err
		}
		plain, err := s.Box.Decrypt(cipher, nonce, []byte("source-node:"+sourceID))
		if err != nil {
			return nil, nil, err
		}
		var node normalize.Node
		if err := json.Unmarshal(plain, &node); err != nil {
			return nil, nil, err
		}
		node.SourceID = sourceID
		nodeIndexes[nodeID] = len(nodes)
		nodes = append(nodes, node)
		versions[sourceID] = version
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	rows.Close()
	tagRows, err := s.DB.Query(ctx, `SELECT ntr.node_id,nt.tag_key,nt.tag_value FROM node_tag_relations ntr JOIN node_tags nt ON nt.id=ntr.tag_id JOIN source_nodes sn ON sn.id=ntr.node_id JOIN user_source_assignments usa ON usa.source_id=sn.source_id WHERE usa.user_id=$1 ORDER BY nt.tag_key,nt.tag_value`, userID)
	if err != nil {
		return nil, nil, err
	}
	defer tagRows.Close()
	for tagRows.Next() {
		var nodeID, key, value string
		if err := tagRows.Scan(&nodeID, &key, &value); err != nil {
			return nil, nil, err
		}
		if index, ok := nodeIndexes[nodeID]; ok {
			nodes[index].Tags = append(nodes[index].Tags, key+"="+value)
		}
	}
	if err := tagRows.Err(); err != nil {
		return nil, nil, err
	}
	if len(nodes) == 0 {
		return nil, nil, errors.New("no enabled subscription nodes are assigned")
	}
	return nodes, versions, nil
}

func (s *Service) cacheIdentity(item resolved, sourceVersions map[string]int64) ([]byte, map[string]any, error) {
	versions, err := json.Marshal(sourceVersions)
	if err != nil {
		return nil, nil, err
	}
	key := s.Box.Digest(
		[]byte("distribution-routing-v3"),
		[]byte(item.TokenID), []byte(strconv.FormatInt(item.TokenVersion, 10)), []byte(item.ProfileID),
		[]byte(strconv.FormatInt(item.ProfileRev, 10)), []byte(strconv.FormatInt(item.Rule.Revision, 10)),
		[]byte(strconv.FormatInt(item.Provider.Revision, 10)), versions,
	)
	metadata := map[string]any{
		"target_format": item.TargetFormat, "profile_revision": item.ProfileRev, "rule_revision": item.Rule.Revision,
		"provider_revision": item.Provider.Revision, "source_versions": sourceVersions,
	}
	return key, metadata, nil
}

func (s *Service) readCache(ctx context.Context, tokenID string, key []byte, allowStale bool) (Result, bool) {
	condition := "fresh_until>now()"
	if allowStale {
		condition = "stale_until>now()"
	}
	var cipher, nonce []byte
	var contentType string
	var headersRaw []byte
	err := s.DB.QueryRow(ctx, `SELECT blob_ciphertext,blob_nonce,content_type,metadata FROM conversion_cache WHERE token_id=$1 AND cache_key=$2 AND `+condition+` ORDER BY created_at DESC LIMIT 1`, tokenID, key).Scan(&cipher, &nonce, &contentType, &headersRaw)
	if err != nil {
		return Result{}, false
	}
	body, err := s.Box.Decrypt(cipher, nonce, []byte("conversion-cache:"+tokenID))
	if err != nil {
		return Result{}, false
	}
	var metadata struct {
		Headers map[string]string `json:"response_headers"`
	}
	if err := json.Unmarshal(headersRaw, &metadata); err != nil {
		return Result{}, false
	}
	return Result{Body: body, ContentType: contentType, Headers: metadata.Headers}, true
}

func (s *Service) writeCache(ctx context.Context, item resolved, key []byte, metadata map[string]any, response provider.Response) error {
	cipher, nonce, err := s.Box.Encrypt(response.Body, []byte("conversion-cache:"+item.TokenID))
	if err != nil {
		return err
	}
	metadataJSON, _ := json.Marshal(metadata)
	_, err = s.DB.Exec(ctx, `
		INSERT INTO conversion_cache(token_id,profile_id,provider_id,cache_key,metadata,blob_ciphertext,blob_nonce,content_type,fresh_until,stale_until)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT(token_id,cache_key) DO UPDATE SET metadata=EXCLUDED.metadata,blob_ciphertext=EXCLUDED.blob_ciphertext,
		blob_nonce=EXCLUDED.blob_nonce,content_type=EXCLUDED.content_type,created_at=now(),fresh_until=EXCLUDED.fresh_until,stale_until=EXCLUDED.stale_until`,
		item.TokenID, item.ProfileID, item.Provider.ID, key, metadataJSON, cipher, nonce, response.ContentType, time.Now().UTC().Add(s.FreshFor), time.Now().UTC().Add(s.StaleFor))
	return err
}

func (s *Service) EnsureToken(ctx context.Context, userID, profileID string) (string, error) {
	var tokenID string
	var cipher, nonce []byte
	err := s.DB.QueryRow(ctx, `SELECT t.id,t.token_ciphertext,t.token_nonce FROM tokens t JOIN user_profile_assignments a ON a.user_id=t.user_id AND a.profile_id=t.profile_id JOIN converter_profiles p ON p.id=t.profile_id AND p.enabled WHERE t.user_id=$1 AND t.profile_id=$2 AND t.enabled`, userID, profileID).Scan(&tokenID, &cipher, &nonce)
	if err == nil {
		plain, decryptErr := s.Box.Decrypt(cipher, nonce, []byte("subscription-token:"+userID+":"+profileID))
		return string(plain), decryptErr
	}
	if !errors.Is(err, database.ErrNoRows) {
		return "", err
	}
	var assigned bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_profile_assignments a JOIN converter_profiles p ON p.id=a.profile_id AND p.enabled WHERE a.user_id=$1 AND a.profile_id=$2)`, userID, profileID).Scan(&assigned); err != nil || !assigned {
		return "", ErrNotAssigned
	}
	return s.createOrRotateToken(ctx, userID, profileID, false)
}

func (s *Service) RotateToken(ctx context.Context, userID, profileID string) (string, error) {
	return s.createOrRotateToken(ctx, userID, profileID, true)
}

func (s *Service) createOrRotateToken(ctx context.Context, userID, profileID string, rotate bool) (string, error) {
	raw, err := appcrypto.RandomToken(32)
	if err != nil {
		return "", err
	}
	cipher, nonce, err := s.Box.Encrypt([]byte(raw), []byte("subscription-token:"+userID+":"+profileID))
	if err != nil {
		return "", err
	}
	prefix := raw
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var assigned bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_profile_assignments a JOIN converter_profiles p ON p.id=a.profile_id AND p.enabled WHERE a.user_id=$1 AND a.profile_id=$2)`, userID, profileID).Scan(&assigned); err != nil {
		return "", err
	}
	if !assigned {
		return "", ErrNotAssigned
	}
	var tokenID string
	if rotate {
		err = tx.QueryRow(ctx, `UPDATE tokens SET token_hash=$1,token_ciphertext=$2,token_nonce=$3,token_prefix=$4,version=version+1,enabled=true,rotated_at=now() WHERE user_id=$5 AND profile_id=$6 RETURNING id`, s.Box.Digest([]byte(raw)), cipher, nonce, prefix, userID, profileID).Scan(&tokenID)
		if errors.Is(err, database.ErrNoRows) {
			return "", ErrNotAssigned
		}
	} else {
		err = tx.QueryRow(ctx, `INSERT INTO tokens(user_id,profile_id,token_hash,token_ciphertext,token_nonce,token_prefix) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, userID, profileID, s.Box.Digest([]byte(raw)), cipher, nonce, prefix).Scan(&tokenID)
	}
	if err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM conversion_cache WHERE token_id=$1`, tokenID); err != nil {
		return "", err
	}
	if err = tx.Commit(ctx); err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) List(ctx context.Context, userID string) ([]Subscription, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT p.id,p.name,p.target_format,cp.name,cp.status,r.name,p.enabled,
		       t.token_ciphertext,t.token_nonce,t.token_prefix,sl.shlink_url
		FROM user_profile_assignments a JOIN converter_profiles p ON p.id=a.profile_id
		JOIN converter_providers cp ON cp.id=p.provider_id JOIN rule_templates r ON r.id=p.rule_template_id
		LEFT JOIN tokens t ON t.user_id=a.user_id AND t.profile_id=a.profile_id AND t.enabled
		LEFT JOIN subscription_short_links sl ON sl.subscription_id=t.id
		WHERE a.user_id=$1 ORDER BY p.name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Subscription, 0)
	for rows.Next() {
		var item Subscription
		var cipher, nonce []byte
		var tokenPrefix, shortURL sql.NullString
		if err := rows.Scan(&item.ProfileID, &item.ProfileName, &item.TargetFormat, &item.ProviderName, &item.ProviderStatus, &item.RuleName, &item.Enabled, &cipher, &nonce, &tokenPrefix, &shortURL); err != nil {
			return nil, err
		}
		item.TokenPrefix = tokenPrefix.String
		item.ShortURL = shortURL.String
		if len(cipher) > 0 {
			raw, err := s.Box.Decrypt(cipher, nonce, []byte("subscription-token:"+userID+":"+item.ProfileID))
			if err == nil {
				item.URL = s.PublicURL + "/s/" + string(raw)
			}
		}
		if item.ShortURL != "" {
			item.ShortLinkStatus = "healthy"
		} else {
			item.ShortLinkStatus = "not_configured"
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func interval(value time.Duration) string { return fmt.Sprintf("%f seconds", value.Seconds()) }
