package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/nayaccr/nyasub/internal/auth"
	"github.com/nayaccr/nyasub/internal/config"
	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
	redisclient "github.com/nayaccr/nyasub/internal/integration/redis"
	"github.com/nayaccr/nyasub/internal/integration/shlink"
	"github.com/nayaccr/nyasub/internal/integration/subconverter"
	"github.com/nayaccr/nyasub/internal/jobs"
	"github.com/nayaccr/nyasub/internal/nodes/probe"
	"github.com/nayaccr/nyasub/internal/provider"
	"github.com/nayaccr/nyasub/internal/rbac"
	"github.com/nayaccr/nyasub/internal/source"
	"github.com/nayaccr/nyasub/internal/subscription"
	ruletemplates "github.com/nayaccr/nyasub/rule-templates"
)

const sessionCookie = "nyasub_session"
const csrfCookie = "nyasub_csrf"

type Server struct {
	DB            *database.DB
	Box           *appcrypto.Box
	Sessions      *auth.Sessions
	Subscriptions *subscription.Service
	Sources       *source.Service
	Jobs          *jobs.Service
	Providers     *provider.Registry
	SubConverter  *subconverter.Client
	Shlink        *shlink.Client
	PublicBaseURL string
	SecureCookies bool
	WebRoot       string
	Logger        *slog.Logger
	Redis         *redisclient.Client
	Config        config.Config
	ConfigPath    string
	NodeProbes    *probe.Service
	ProbeEngine   *probe.Engine
	loginLimiter  *limiter
	subLimiter    *limiter
}

func (s *Server) Handler() http.Handler {
	if s.Logger == nil {
		s.Logger = slog.Default()
	}
	s.loginLimiter = newLimiter(10, 15*time.Minute)
	s.subLimiter = newLimiter(120, time.Minute)
	root := http.NewServeMux()
	root.HandleFunc("GET /health", s.health)
	root.HandleFunc("GET /ready", s.ready)
	spa := spaHandler(s.WebRoot)
	root.Handle("GET /rules", spa)
	root.Handle("HEAD /rules", spa)
	root.Handle("/rules/", ruletemplates.Handler())
	root.HandleFunc("GET /api/v1/setup/status", s.setupDisabled)
	root.HandleFunc("POST /api/v1/setup/test", s.setupDisabled)
	root.HandleFunc("POST /api/v1/setup/apply", s.setupDisabled)
	root.HandleFunc("POST /api/v1/auth/login", s.login)
	root.HandleFunc("GET /s/{token}", s.subscriptionOutput)
	root.HandleFunc("GET /internal/converter-input/{ticket}", s.converterInput)
	root.HandleFunc("GET /internal/converter-rules/{ticket}", s.converterRules)

	protected := http.NewServeMux()
	protected.HandleFunc("GET /api/v1/auth/session", s.session)
	protected.HandleFunc("POST /api/v1/auth/password", s.changePassword)
	protected.HandleFunc("POST /api/v1/auth/logout", s.logout)
	protected.HandleFunc("GET /api/v1/dashboard", s.dashboard)
	protected.HandleFunc("GET /api/v1/nodes", s.nodesList)
	protected.HandleFunc("GET /api/v1/me/profiles", s.meProfiles)
	protected.HandleFunc("GET /api/v1/me/subscriptions", s.meSubscriptions)
	protected.HandleFunc("POST /api/v1/me/subscription/profile/{id}", s.ensureSubscription)
	protected.HandleFunc("POST /api/v1/me/subscription/profile/{id}/rotate", s.rotateSubscription)
	protected.HandleFunc("POST /api/v1/me/sources/{id}/refresh", s.refreshSource)
	protected.HandleFunc("GET /api/v1/admin/rules", s.adminRulesList)
	protected.HandleFunc("POST /api/v1/admin/rules", s.adminRulesCreate)
	protected.HandleFunc("POST /api/v1/admin/rules/import/preview", s.adminRulesImportPreview)
	protected.HandleFunc("POST /api/v1/admin/rules/import", s.adminRulesImport)
	protected.HandleFunc("POST /api/v1/admin/rules/{id}/default", s.adminRulesSetDefault)
	protected.HandleFunc("PATCH /api/v1/admin/rules/{id}", s.adminRulesUpdate)
	protected.HandleFunc("DELETE /api/v1/admin/rules/{id}", s.adminRulesDelete)
	protected.HandleFunc("GET /api/v1/admin/profiles", s.adminProfilesList)
	protected.HandleFunc("POST /api/v1/admin/profiles", s.adminProfilesCreate)
	protected.HandleFunc("PATCH /api/v1/admin/profiles/{id}", s.adminProfilesUpdate)
	protected.HandleFunc("DELETE /api/v1/admin/profiles/{id}", s.adminProfilesDelete)
	protected.HandleFunc("GET /api/v1/admin/providers", s.adminProvidersList)
	protected.HandleFunc("GET /api/v1/admin/converters", s.adminProvidersList)
	protected.HandleFunc("POST /api/v1/admin/providers", s.adminProvidersCreate)
	protected.HandleFunc("POST /api/v1/admin/converters", s.adminProvidersCreate)
	protected.HandleFunc("PATCH /api/v1/admin/providers/{id}", s.adminProvidersUpdate)
	protected.HandleFunc("PATCH /api/v1/admin/converters/{id}", s.adminProvidersUpdate)
	protected.HandleFunc("DELETE /api/v1/admin/providers/{id}", s.adminProvidersDelete)
	protected.HandleFunc("DELETE /api/v1/admin/converters/{id}", s.adminProvidersDelete)
	protected.HandleFunc("POST /api/v1/admin/providers/{id}/test", s.adminProvidersTest)
	protected.HandleFunc("POST /api/v1/admin/converters/{id}/test", s.adminProvidersTest)
	protected.HandleFunc("GET /api/v1/admin/sources", s.adminSourcesList)
	protected.HandleFunc("GET /api/v1/admin/nodes", s.adminNodesList)
	protected.HandleFunc("GET /api/v1/admin/node-probes/capabilities", s.adminProbeCapabilities)
	protected.HandleFunc("POST /api/v1/admin/node-probes", s.adminProbeStart)
	protected.HandleFunc("GET /api/v1/admin/node-probes/{id}", s.adminProbeGet)
	protected.HandleFunc("DELETE /api/v1/admin/node-probes/{id}", s.adminProbeCancel)
	protected.HandleFunc("POST /api/v1/admin/nodes", s.adminNodesCreate)
	protected.HandleFunc("GET /api/v1/admin/nodes/{id}", s.adminNodeDetail)
	protected.HandleFunc("PATCH /api/v1/admin/nodes/{id}", s.adminNodesUpdate)
	protected.HandleFunc("DELETE /api/v1/admin/nodes/{id}", s.adminNodesDelete)
	protected.HandleFunc("DELETE /api/v1/admin/nodes/{id}/override", s.adminNodeOverrideDelete)
	protected.HandleFunc("GET /api/v1/admin/node-groups", s.adminNodeGroupsList)
	protected.HandleFunc("GET /api/v1/admin/node-tags", s.adminNodeTagsList)
	protected.HandleFunc("PUT /api/v1/admin/nodes/{id}/tags", s.adminNodeTagsReplace)
	protected.HandleFunc("GET /api/v1/admin/node-history", s.adminNodeHistory)
	protected.HandleFunc("POST /api/v1/admin/sources", s.adminSourcesCreate)
	protected.HandleFunc("PATCH /api/v1/admin/sources/{id}", s.adminSourcesUpdate)
	protected.HandleFunc("DELETE /api/v1/admin/sources/{id}", s.adminSourcesDelete)
	protected.HandleFunc("POST /api/v1/admin/sources/{id}/sync", s.adminSourcesSync)
	protected.HandleFunc("GET /api/v1/admin/users", s.adminUsersList)
	protected.HandleFunc("POST /api/v1/admin/users", s.adminUsersCreate)
	protected.HandleFunc("PATCH /api/v1/admin/users/{id}", s.adminUsersUpdate)
	protected.HandleFunc("PUT /api/v1/admin/users/{id}/sources", s.adminUsersSources)
	protected.HandleFunc("PUT /api/v1/admin/users/{id}/profiles", s.adminUsersProfiles)
	protected.HandleFunc("GET /api/v1/admin/sync-logs", s.adminSyncLogs)
	protected.HandleFunc("GET /api/v1/admin/audit-logs", s.adminAuditLogs)
	protected.HandleFunc("GET /api/v1/admin/shortlink-providers", s.adminShortlinksList)
	protected.HandleFunc("POST /api/v1/admin/shortlink-providers", s.adminShortlinksCreate)
	protected.HandleFunc("PATCH /api/v1/admin/shortlink-providers/{id}", s.adminShortlinksUpdate)
	protected.HandleFunc("DELETE /api/v1/admin/shortlink-providers/{id}", s.adminShortlinksDelete)
	protected.HandleFunc("POST /api/v1/admin/shortlink-providers/{id}/test", s.adminShortlinksTest)
	protected.HandleFunc("GET /api/v1/admin/settings", s.adminSettings)
	protected.HandleFunc("PATCH /api/v1/admin/settings", s.adminSettingsUpdate)
	root.Handle("/api/v1/", s.authenticate(protected))
	root.Handle("/", spa)
	return s.securityHeaders(s.recover(root))
}

func (s *Server) setupDisabled(w http.ResponseWriter, _ *http.Request) {
	problem(w, http.StatusGone, "setup has already been completed; use the login page and admin settings")
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	if err := s.DB.Ping(r.Context()); err != nil {
		problem(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	if s.Redis != nil {
		if err := s.Redis.Ping(r.Context()); err != nil {
			problem(w, http.StatusServiceUnavailable, "redis unavailable")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (s *Server) subscriptionOutput(w http.ResponseWriter, r *http.Request) {
	if !s.subLimiter.Allow(clientIP(r)) {
		w.Header().Set("Retry-After", "60")
		problem(w, http.StatusTooManyRequests, "subscription rate limit exceeded")
		return
	}
	result, err := s.Subscriptions.Resolve(r.Context(), r.PathValue("token"), r.URL.Query().Get("format"))
	if errors.Is(err, subscription.ErrInvalidToken) {
		problem(w, http.StatusNotFound, "subscription not found")
		return
	}
	if errors.Is(err, subscription.ErrFormatMismatch) {
		problem(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		s.Logger.Error("subscription generation failed", "error", err)
		problem(w, http.StatusServiceUnavailable, "subscription is temporarily unavailable")
		return
	}
	for key, value := range result.Headers {
		w.Header().Set(key, value)
	}
	w.Header().Set("Content-Type", result.ContentType)
	w.Header().Set("Cache-Control", "no-store")
	if result.Stale {
		w.Header().Set("Warning", `110 NyaSub "stale converter response"`)
		w.Header().Set("X-NyaSub-Cache", "stale")
	} else {
		w.Header().Set("X-NyaSub-Cache", "fresh")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(result.Body)
}

func (s *Server) converterInput(w http.ResponseWriter, r *http.Request) { s.redeemTicket(w, r, false) }
func (s *Server) converterRules(w http.ResponseWriter, r *http.Request) { s.redeemTicket(w, r, true) }
func (s *Server) redeemTicket(w http.ResponseWriter, r *http.Request, rules bool) {
	body, err := s.SubConverter.Redeem(r.Context(), r.PathValue("ticket"), rules)
	if err != nil {
		problem(w, http.StatusNotFound, "converter ticket not found")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if rules && !strings.HasPrefix(string(body), "[custom]") {
		w.Header().Set("Content-Type", "application/json")
	} else {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	}
	_, _ = w.Write(body)
}

type contextKey string

const userKey contextKey = "user"

func currentUser(r *http.Request) auth.User {
	value, _ := r.Context().Value(userKey).(auth.User)
	return value
}

func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			problem(w, http.StatusUnauthorized, "authentication required")
			return
		}
		session, err := s.Sessions.Resolve(r.Context(), cookie.Value)
		if err != nil {
			problem(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			csrfCookie, cookieErr := r.Cookie(csrfCookie)
			csrfHeader := r.Header.Get("X-CSRF-Token")
			if cookieErr != nil || csrfHeader == "" || csrfCookie.Value != csrfHeader || !s.Sessions.CheckSessionCSRF(r.Context(), cookie.Value, csrfHeader) {
				problem(w, http.StatusForbidden, "CSRF validation failed")
				return
			}
			if !s.validOrigin(r) {
				problem(w, http.StatusForbidden, "request origin is not allowed")
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, session.User)))
	})
}

func (s *Server) require(w http.ResponseWriter, r *http.Request, permission string) bool {
	if !rbac.Allows(rbac.Role(currentUser(r).Role), permission) {
		problem(w, http.StatusForbidden, "permission denied")
		return false
	}
	return true
}
func (s *Server) validOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	want, err := url.Parse(s.PublicBaseURL)
	if err != nil {
		return false
	}
	got, err := url.Parse(origin)
	if err != nil || !strings.EqualFold(got.Scheme, want.Scheme) {
		return false
	}
	if strings.EqualFold(got.Host, want.Host) {
		return true
	}
	// Local Next.js development commonly uses localhost:3000/3001 while the
	// Go server advertises 127.0.0.1:8080. Keep production origins strict.
	return !s.SecureCookies && isLoopbackHost(got.Hostname()) && isLoopbackHost(want.Hostname())
}

func isLoopbackHost(host string) bool {
	host = strings.Trim(host, "[]")
	return strings.EqualFold(host, "localhost") || host == "127.0.0.1" || host == "::1"
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}
func (s *Server) recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if value := recover(); value != nil {
				s.Logger.Error("request panic", "panic", value)
				problem(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	return decodeJSONLimit(w, r, target, 1<<20)
}

func decodeJSONLimit(w http.ResponseWriter, r *http.Request, target any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		problem(w, http.StatusBadRequest, "invalid JSON request")
		return false
	}
	return true
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": value})
}
func problem(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "about:blank", "title": http.StatusText(status), "status": status, "detail": detail})
}
func clientIP(r *http.Request) string {
	if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0]); net.ParseIP(forwarded) != nil {
		return forwarded
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

type limiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	items   map[string][]time.Time
	lastGC  time.Time
}

func newLimiter(limit int, window time.Duration) *limiter {
	return &limiter{limit: limit, window: window, items: map[string][]time.Time{}, lastGC: time.Now()}
}
func (l *limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-l.window)
	if now.Sub(l.lastGC) >= l.window {
		for k, times := range l.items {
			kept := times[:0]
			for _, at := range times {
				if at.After(cutoff) {
					kept = append(kept, at)
				}
			}
			if len(kept) == 0 {
				delete(l.items, k)
			} else {
				l.items[k] = kept
			}
		}
		l.lastGC = now
	}
	values := l.items[key]
	kept := values[:0]
	for _, at := range values {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) >= l.limit {
		l.items[key] = kept
		return false
	}
	l.items[key] = append(kept, now)
	return true
}

func (s *Server) organizationID(ctx context.Context, userID string) (string, error) {
	var id string
	err := s.DB.QueryRow(ctx, `SELECT organization_id FROM organization_members WHERE user_id=$1 ORDER BY created_at LIMIT 1`, userID).Scan(&id)
	return id, err
}
func (s *Server) audit(r *http.Request, action, resourceType, resourceID string, metadata any) {
	user := currentUser(r)
	org, _ := s.organizationID(r.Context(), user.ID)
	raw, _ := json.Marshal(metadata)
	var id any
	if resourceID != "" {
		id = resourceID
	}
	_, _ = s.DB.Exec(r.Context(), `INSERT INTO audit_logs(organization_id,actor_id,action,resource_type,resource_id,metadata,ip) VALUES(NULLIF($1,'')::uuid,$2,$3,$4,$5,$6,$7)`, org, user.ID, action, resourceType, id, raw, clientIP(r))
}
func scanLimit(r *http.Request) int {
	value := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if _, err := fmt.Sscanf(raw, "%d", &value); err != nil || value < 1 {
			value = 50
		}
	}
	if value > 200 {
		value = 200
	}
	return value
}
