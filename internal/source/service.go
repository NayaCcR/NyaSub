package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/source/parser"
	"github.com/nayaccr/nyasub/internal/textutil"
)

type Service struct {
	DB   *database.DB
	Box  *appcrypto.Box
	HTTP *http.Client
}
type CreateInput struct{ OrganizationID, CreatorID, Name, Remark, URL, Type string }
type SyncResult struct {
	HTTPStatus int
	Duration   time.Duration
	NodeCount  int
	ErrorCode  string
}

func NewService(db *database.DB, box *appcrypto.Box) *Service {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		for _, ip := range ips {
			if !isPublicIP(ip) {
				return nil, errors.New("subscription URL resolves to a private or reserved address")
			}
		}
		if len(ips) == 0 {
			return nil, errors.New("subscription host did not resolve")
		}
		return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
	}}
	client := &http.Client{Timeout: 30 * time.Second, Transport: transport}
	client.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return errors.New("too many redirects")
		}
		return validateSourceURL(request.URL)
	}
	return &Service{DB: db, Box: box, HTTP: client}
}

func (s *Service) Create(ctx context.Context, input CreateInput) (string, error) {
	input.Name = textutil.Clean(strings.TrimSpace(input.Name))
	input.Remark = textutil.Clean(strings.TrimSpace(input.Remark))
	u, err := url.Parse(input.URL)
	if err != nil {
		return "", err
	}
	if err := validateSourceURL(u); err != nil {
		return "", err
	}
	if input.Name == "" {
		return "", errors.New("source name is required")
	}
	var id string
	if err := s.DB.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&id); err != nil {
		return "", err
	}
	cipher, nonce, err := s.Box.Encrypt([]byte(input.URL), []byte("source-url:"+id))
	if err != nil {
		return "", err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `INSERT INTO subscription_sources(id,organization_id,name,remark,url_ciphertext,url_nonce,url_fingerprint,source_type) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, input.OrganizationID, input.Name, input.Remark, cipher, nonce, s.Box.Digest([]byte(input.URL)), defaultString(input.Type, "auto")); err != nil {
		return "", err
	}
	if input.CreatorID != "" {
		if _, err = tx.Exec(ctx, `INSERT INTO user_source_assignments(user_id,source_id) VALUES($1,$2) ON CONFLICT(user_id,source_id) DO NOTHING`, input.CreatorID, id); err != nil {
			return "", err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return "", err
	}
	return id, nil
}

func (s *Service) UpdateURL(ctx context.Context, sourceID, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	if err := validateSourceURL(u); err != nil {
		return err
	}
	cipher, nonce, err := s.Box.Encrypt([]byte(rawURL), []byte("source-url:"+sourceID))
	if err != nil {
		return err
	}
	tag, err := s.DB.Exec(ctx, `UPDATE subscription_sources SET url_ciphertext=$2,url_nonce=$3,url_fingerprint=$4,updated_at=now() WHERE id=$1 AND deleted_at IS NULL`, sourceID, cipher, nonce, s.Box.Digest([]byte(rawURL)))
	if err != nil {
		return err
	}
	if database.RowsAffected(tag) == 0 {
		return database.ErrNoRows
	}
	return nil
}

func (s *Service) Sync(ctx context.Context, sourceID string) (result SyncResult, err error) {
	started := time.Now()
	defer func() { result.Duration = time.Since(started) }()
	var cipher, nonce []byte
	var enabled bool
	var kind string
	if err = s.DB.QueryRow(ctx, `SELECT url_ciphertext,url_nonce,enabled,source_type FROM subscription_sources WHERE id=$1 AND deleted_at IS NULL`, sourceID).Scan(&cipher, &nonce, &enabled, &kind); err != nil {
		return result, err
	}
	if !enabled {
		return result, errors.New("source is disabled")
	}
	if kind == "manual" {
		return result, errors.New("manual sources do not need synchronization")
	}
	rawURL, err := s.Box.Decrypt(cipher, nonce, []byte("source-url:"+sourceID))
	if err != nil {
		return result, err
	}
	u, err := url.Parse(string(rawURL))
	if err != nil {
		return result, err
	}
	if err := validateSourceURL(u); err != nil {
		return result, err
	}
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	request.Header.Set("User-Agent", "NyaSub/1.0 subscription-sync")
	response, err := s.HTTP.Do(request)
	if err != nil {
		result.ErrorCode = "fetch_failed"
		return result, err
	}
	defer response.Body.Close()
	result.HTTPStatus = response.StatusCode
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		result.ErrorCode = "http_status"
		return result, fmt.Errorf("source returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, (16<<20)+1))
	if err != nil {
		return result, err
	}
	if len(body) > 16<<20 {
		result.ErrorCode = "response_too_large"
		return result, errors.New("source response exceeds 16 MiB")
	}
	nodes, err := parser.Parse(body)
	if err != nil {
		result.ErrorCode = "parse_failed"
		return result, err
	}
	info, infoErr := parser.ParseUserInfo(strings.Join(response.Header.Values("Subscription-Userinfo"), ";"))
	if infoErr != nil {
		// Accounting metadata is optional. A broken header must not discard
		// valid nodes, or replace the last usable traffic snapshot.
		result.ErrorCode = "userinfo_invalid"
	}
	result.NodeCount = len(nodes)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	syncedAt := time.Now().UTC()
	var version int64
	if err = tx.QueryRow(ctx, `UPDATE subscription_sources SET content_version=content_version+1,last_sync_at=$2,last_attempt_at=$2,updated_at=$2 WHERE id=$1 RETURNING content_version`, sourceID, syncedAt).Scan(&version); err != nil {
		return result, err
	}
	for position, node := range nodes {
		raw, _ := json.Marshal(node)
		nodeCipher, nodeNonce, encryptErr := s.Box.Encrypt(raw, []byte("source-node:"+sourceID))
		if encryptErr != nil {
			return result, encryptErr
		}
		fingerprint := node.Fingerprint()
		updated, updateErr := tx.Exec(ctx, `UPDATE source_nodes SET name=$2,protocol=$3,payload_ciphertext=$5,payload_nonce=$6,position=$7,source_version=$8,updated_at=now() WHERE source_id=$1 AND fingerprint=$4`, sourceID, node.Name, node.Protocol, fingerprint, nodeCipher, nodeNonce, position, version)
		if updateErr != nil {
			return result, updateErr
		}
		if database.RowsAffected(updated) == 0 {
			if _, err = tx.Exec(ctx, `INSERT INTO source_nodes(source_id,name,protocol,fingerprint,payload_ciphertext,payload_nonce,position,source_version) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, sourceID, node.Name, node.Protocol, fingerprint, nodeCipher, nodeNonce, position, version); err != nil {
				return result, err
			}
		}
		updated, updateErr = tx.Exec(ctx, `UPDATE node_history SET name=$3,protocol=$4,last_seen_at=now(),last_source_version=$5,seen_count=seen_count+1 WHERE source_id=$1 AND fingerprint=$2`, sourceID, fingerprint, node.Name, node.Protocol, version)
		if updateErr != nil {
			return result, updateErr
		}
		if database.RowsAffected(updated) == 0 {
			if _, err = tx.Exec(ctx, `INSERT INTO node_history(source_id,fingerprint,name,protocol,last_source_version) VALUES($1,$2,$3,$4,$5)`, sourceID, fingerprint, node.Name, node.Protocol, version); err != nil {
				return result, err
			}
		}
	}
	if _, err = tx.Exec(ctx, `DELETE FROM source_nodes WHERE source_id=$1 AND source_version<>$2`, sourceID, version); err != nil {
		return result, err
	}
	if infoErr == nil && info.HasStats() {
		upload, _ := safeInt(info.Upload)
		download, _ := safeInt(info.Download)
		total, _ := safeInt(info.Total)
		_, err = tx.Exec(ctx, `INSERT INTO subscription_stats(source_id,upload,download,total,expire_at,updated_at) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(source_id) DO UPDATE SET upload=EXCLUDED.upload,download=EXCLUDED.download,total=EXCLUDED.total,expire_at=EXCLUDED.expire_at,updated_at=EXCLUDED.updated_at`, sourceID, upload, download, total, info.Expire, syncedAt)
		if err != nil {
			return result, err
		}
	}
	err = tx.Commit(ctx)
	return result, err
}

func validateSourceURL(u *url.URL) error {
	if u == nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return errors.New("subscription URL must be an absolute HTTP(S) URL")
	}
	if u.User != nil {
		return errors.New("subscription URL userinfo is not allowed")
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && !isPublicIP(ip) {
		return errors.New("subscription URL cannot target a private or reserved address")
	}
	return nil
}
func isPublicIP(ip net.IP) bool {
	return ip != nil && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() && !ip.IsUnspecified() && !ip.IsMulticast()
}
func safeInt(value *uint64) (any, error) {
	if value == nil {
		return nil, nil
	}
	if *value > math.MaxInt64 {
		return nil, errors.New("subscription-userinfo exceeds PostgreSQL bigint")
	}
	return int64(*value), nil
}
func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func (s *Service) MarkAttemptFailed(ctx context.Context, sourceID string) {
	_, _ = s.DB.Exec(ctx, `UPDATE subscription_sources SET last_attempt_at=$2 WHERE id=$1`, sourceID, time.Now().UTC())
}
func IsNotFound(err error) bool { return errors.Is(err, database.ErrNoRows) }
