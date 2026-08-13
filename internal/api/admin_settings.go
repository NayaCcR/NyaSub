package api

import (
	"net/http"
	"time"

	"github.com/nayaccr/nyasub/internal/config"
	redisclient "github.com/nayaccr/nyasub/internal/integration/redis"
)

type settingsInput struct {
	PublicBaseURL string `json:"public_base_url"`
	Cron          string `json:"cron"`
	Timezone      string `json:"timezone"`
	Concurrent    int    `json:"concurrent"`
	FreshFor      string `json:"fresh_for"`
	StaleFor      string `json:"stale_for"`
	RedisEnabled  *bool  `json:"redis_enabled"`
	RedisURL      string `json:"redis_url"`
	SecureCookies *bool  `json:"secure_cookies"`
}

func (s *Server) adminSettings(w http.ResponseWriter, r *http.Request) {
	if !s.require(w, r, "integration_manage") {
		return
	}
	c := s.Config
	writeJSON(w, 200, map[string]any{"database": map[string]any{"driver": c.Database.Driver, "configured": c.Database.URL != ""}, "redis": map[string]any{"enabled": c.Redis.Enabled, "configured": c.Redis.URL != ""}, "http": map[string]any{"public_base_url": c.HTTP.PublicBaseURL}, "sync": map[string]any{"cron": c.Sync.Cron, "timezone": c.Sync.Timezone, "concurrent": c.Sync.Concurrent}, "cache": map[string]any{"fresh_for": c.Cache.FreshFor.String(), "stale_for": c.Cache.StaleFor.String()}, "restart_required": []string{"database.driver", "database.url", "security.master_key", "security.cookie_key", "http.address"}})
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
		c.HTTP.PublicBaseURL = in.PublicBaseURL
		s.PublicBaseURL = in.PublicBaseURL
		if s.Subscriptions != nil {
			s.Subscriptions.PublicURL = in.PublicBaseURL
		}
	}
	if in.Cron != "" {
		c.Sync.Cron = in.Cron
	}
	if in.Timezone != "" {
		c.Sync.Timezone = in.Timezone
	}
	if in.Concurrent > 0 {
		c.Sync.Concurrent = in.Concurrent
	}
	if in.FreshFor != "" {
		d, err := time.ParseDuration(in.FreshFor)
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
		d, err := time.ParseDuration(in.StaleFor)
		if err != nil || d <= 0 {
			problem(w, 400, "invalid stale_for")
			return
		}
		c.Cache.StaleFor = d
		if s.Subscriptions != nil {
			s.Subscriptions.StaleFor = d
		}
	}
	if in.RedisEnabled != nil {
		c.Redis.Enabled = *in.RedisEnabled
	}
	if in.RedisURL != "" {
		c.Redis.URL = in.RedisURL
	}
	if c.Redis.Enabled {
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
	s.audit(r, "settings.update", "configuration", "", in)
	writeJSON(w, 200, map[string]any{"saved": true, "hot_reloaded": []string{"public_base_url", "cache", "redis"}, "restart_required": []string{"database", "http.address", "security.master_key", "security.cookie_key", "sync.cron", "sync.timezone", "sync.concurrent"}})
}
