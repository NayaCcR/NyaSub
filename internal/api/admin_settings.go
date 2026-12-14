package api

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nayaccr/nyasub/internal/config"
	redisclient "github.com/nayaccr/nyasub/internal/integration/redis"
)

type settingsInput struct {
	PublicBaseURL      string  `json:"public_base_url"`
	Cron               string  `json:"cron"`
	Timezone           string  `json:"timezone"`
	Concurrent         int     `json:"concurrent"`
	FreshFor           string  `json:"fresh_for"`
	StaleFor           string  `json:"stale_for"`
	RedisEnabled       *bool   `json:"redis_enabled"`
	RedisURL           string  `json:"redis_url"`
	RedisHost          *string `json:"redis_host"`
	RedisPort          *int    `json:"redis_port"`
	RedisPassword      *string `json:"redis_password"`
	RedisClearPassword bool    `json:"redis_clear_password"`
	RedisDB            *int    `json:"redis_db"`
	SecureCookies      *bool   `json:"secure_cookies"`
}

func (s *Server) adminSettings(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "integration_manage") {
		return
	}
	c := s.Config
	c.Redis.HydrateFieldsFromURL()
	redisHost := c.Redis.Host
	if redisHost == "" {
		redisHost = "127.0.0.1"
	}
	redisPort := c.Redis.Port
	if redisPort <= 0 {
		redisPort = 6379
	}
	writeJSON(w, 200, map[string]any{
		"database": map[string]any{"driver": c.Database.Driver, "configured": c.Database.URL != ""},
		"redis": map[string]any{
			"enabled":      c.Redis.Enabled,
			"configured":   c.Redis.URL != "",
			"host":         redisHost,
			"port":         redisPort,
			"db":           c.Redis.DB,
			"has_password": c.Redis.Password != "",
		},
		"http":     map[string]any{"public_base_url": c.HTTP.PublicBaseURL},
		"security": map[string]any{"secure_cookies": c.Security.SecureCookies},
		"sync":     map[string]any{"cron": c.Sync.Cron, "timezone": c.Sync.Timezone, "concurrent": c.Sync.Concurrent},
		"cache":    map[string]any{"fresh_for": c.Cache.FreshFor.String(), "stale_for": c.Cache.StaleFor.String()},
		"probe":    map[string]any{"core_path": c.Probe.CorePath, "work_dir": c.Probe.WorkDir},
		"restart_required": []string{
			"database", "security.master_key", "security.cookie_key",
			"http.address", "sync.cron", "sync.timezone", "sync.concurrent", "probe.core_path", "probe.work_dir",
		},
	})
}

func (s *Server) adminSettingsUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "integration_manage") {
		return
	}
	var in settingsInput
	if !decodeJSON(w, r, &in) {
		return
	}
	c := s.Config
	if in.PublicBaseURL != "" {
		baseURL := strings.TrimRight(strings.TrimSpace(in.PublicBaseURL), "/")
		parsed, err := url.Parse(baseURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			problem(w, 400, "public_base_url must be a valid http or https URL")
			return
		}
		c.HTTP.PublicBaseURL = baseURL
		s.PublicBaseURL = baseURL
		if s.Subscriptions != nil {
			s.Subscriptions.PublicURL = baseURL
		}
	}
	if in.Cron != "" {
		c.Sync.Cron = strings.TrimSpace(in.Cron)
	}
	if in.Timezone != "" {
		tz := strings.TrimSpace(in.Timezone)
		if _, err := time.LoadLocation(tz); err != nil {
			problem(w, 400, "invalid timezone")
			return
		}
		c.Sync.Timezone = tz
	}
	if in.Concurrent != 0 {
		if in.Concurrent < 1 || in.Concurrent > 32 {
			problem(w, 400, "concurrent must be between 1 and 32")
			return
		}
		c.Sync.Concurrent = in.Concurrent
	}
	if in.FreshFor != "" {
		d, err := time.ParseDuration(strings.TrimSpace(in.FreshFor))
		if err != nil || d <= 0 {
			problem(w, 400, "invalid fresh_for")
			return
		}
		c.Cache.FreshFor = d
		if s.Subscriptions != nil {
			s.Subscriptions.FreshFor = d
		}
	}
	if in.StaleFor != "" {
		d, err := time.ParseDuration(strings.TrimSpace(in.StaleFor))
		if err != nil || d <= 0 {
			problem(w, 400, "invalid stale_for")
			return
		}
		c.Cache.StaleFor = d
		if s.Subscriptions != nil {
			s.Subscriptions.StaleFor = d
		}
	}
	c.Redis.HydrateFieldsFromURL()
	if in.RedisEnabled != nil {
		c.Redis.Enabled = *in.RedisEnabled
	}
	redisUpdated := false
	if in.RedisHost != nil && strings.TrimSpace(*in.RedisHost) != "" {
		c.Redis.Host = strings.TrimSpace(*in.RedisHost)
		redisUpdated = true
	}
	if in.RedisPort != nil {
		if *in.RedisPort < 1 || *in.RedisPort > 65535 {
			problem(w, 400, "redis_port must be between 1 and 65535")
			return
		}
		c.Redis.Port = *in.RedisPort
		redisUpdated = true
	}
	if in.RedisDB != nil {
		if *in.RedisDB < 0 || *in.RedisDB > 15 {
			problem(w, 400, "redis_db must be between 0 and 15")
			return
		}
		c.Redis.DB = *in.RedisDB
		redisUpdated = true
	}
	if in.RedisClearPassword {
		c.Redis.Password = ""
		redisUpdated = true
	} else if in.RedisPassword != nil && *in.RedisPassword != "" {
		c.Redis.Password = *in.RedisPassword
		redisUpdated = true
	}
	if redisUpdated {
		c.Redis.SyncURL()
	}
	if in.RedisURL != "" {
		c.Redis.URL = strings.TrimSpace(in.RedisURL)
		c.Redis.Host = ""
		c.Redis.HydrateFieldsFromURL()
		redisUpdated = true
	}
	if c.Redis.Enabled {
		c.Redis.SyncURL()
		if c.Redis.URL == "" {
			problem(w, 400, "redis host or redis_url is required when Redis is enabled")
			return
		}
		if s.Redis == nil {
			s.Redis = redisclient.New(c.Redis.URL)
		} else {
			s.Redis.URL = c.Redis.URL
		}
	} else {
		s.Redis = nil
	}
	if in.SecureCookies != nil {
		c.Security.SecureCookies = *in.SecureCookies
		s.SecureCookies = *in.SecureCookies
	}
	if s.ConfigPath == "" {
		problem(w, 500, "configuration persistence is unavailable")
		return
	}
	if err := config.Save(s.ConfigPath, c); err != nil {
		problem(w, 500, "could not save settings")
		return
	}
	s.Config = c
	s.audit(r, "settings.update", "configuration", "", map[string]any{
		"public_base_url": c.HTTP.PublicBaseURL,
		"cron":            c.Sync.Cron,
		"timezone":        c.Sync.Timezone,
		"concurrent":      c.Sync.Concurrent,
		"fresh_for":       c.Cache.FreshFor.String(),
		"stale_for":       c.Cache.StaleFor.String(),
		"redis_enabled":   c.Redis.Enabled,
		"redis_updated":   redisUpdated,
		"secure_cookies":  c.Security.SecureCookies,
	})
	writeJSON(w, 200, map[string]any{
		"saved":            true,
		"hot_reloaded":     []string{"public_base_url", "cache", "redis", "secure_cookies"},
		"restart_required": []string{"database", "http.address", "security.master_key", "security.cookie_key", "sync.cron", "sync.timezone", "sync.concurrent", "probe"},
	})
}
