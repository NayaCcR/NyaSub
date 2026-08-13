package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
)

func GenerateSecret(bytes int) (string, error) {
	raw := make([]byte, bytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

type Config struct {
	HTTP     HTTP     `yaml:"http"`
	Database Database `yaml:"database"`
	Security Security `yaml:"security"`
	Sync     Sync     `yaml:"sync"`
	Cache    Cache    `yaml:"cache"`
	Redis    Redis    `yaml:"redis"`
}

type HTTP struct {
	Address       string        `yaml:"address"`
	PublicBaseURL string        `yaml:"public_base_url"`
	ReadTimeout   time.Duration `yaml:"-"`
	WriteTimeout  time.Duration `yaml:"-"`
}

type Database struct {
	Driver   string `yaml:"driver"`
	URL      string `yaml:"url"`
	MaxConns int32  `yaml:"max_connections"`
}

type Redis struct {
	Enabled bool   `yaml:"enabled"`
	URL     string `yaml:"url"`
}

type Security struct {
	MasterKey     string `yaml:"master_key"`
	CookieKey     string `yaml:"cookie_key"`
	SecureCookies bool   `yaml:"secure_cookies"`
}

type Sync struct {
	Cron       string `yaml:"cron"`
	Timezone   string `yaml:"timezone"`
	Concurrent int    `yaml:"concurrent"`
}

type Cache struct {
	FreshFor time.Duration `yaml:"-"`
	StaleFor time.Duration `yaml:"-"`
}

type diskConfig struct {
	HTTP struct {
		Address       string `yaml:"address"`
		PublicBaseURL string `yaml:"public_base_url"`
		ReadTimeout   string `yaml:"read_timeout"`
		WriteTimeout  string `yaml:"write_timeout"`
	} `yaml:"http"`
	Database Database `yaml:"database"`
	Security Security `yaml:"security"`
	Sync     Sync     `yaml:"sync"`
	Cache    struct {
		FreshFor string `yaml:"fresh_for"`
		StaleFor string `yaml:"stale_for"`
	} `yaml:"cache"`
	Redis Redis `yaml:"redis"`
}

func Load(path string) (Config, error) {
	cfg := Config{
		HTTP:     HTTP{Address: ":8080", PublicBaseURL: "http://127.0.0.1:8080", ReadTimeout: 15 * time.Second, WriteTimeout: 45 * time.Second},
		Database: Database{Driver: "postgres", MaxConns: 10},
		Sync:     Sync{Cron: "0 0 * * *", Timezone: "UTC", Concurrent: 2},
		Cache:    Cache{FreshFor: 10 * time.Minute, StaleFor: 72 * time.Hour},
	}

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return cfg, fmt.Errorf("read config: %w", err)
		}
		if len(data) > 0 {
			var disk diskConfig
			if err := yaml.Unmarshal(data, &disk); err != nil {
				return cfg, fmt.Errorf("parse config: %w", err)
			}
			applyDisk(&cfg, disk)
		}
	}

	applyEnv(&cfg)
	return cfg, nil
}

func (c Config) Initialized() bool {
	return c.Database.URL != "" && c.Security.MasterKey != "" && c.Security.CookieKey != ""
}

func Save(path string, cfg Config) error {
	type disk struct {
		HTTP     HTTP              `yaml:"http"`
		Database Database          `yaml:"database"`
		Security Security          `yaml:"security"`
		Sync     Sync              `yaml:"sync"`
		Cache    map[string]string `yaml:"cache"`
		Redis    Redis             `yaml:"redis"`
	}
	d := disk{HTTP: cfg.HTTP, Database: cfg.Database, Security: cfg.Security, Sync: cfg.Sync, Redis: cfg.Redis, Cache: map[string]string{"fresh_for": cfg.Cache.FreshFor.String(), "stale_for": cfg.Cache.StaleFor.String()}}
	data, err := yaml.Marshal(d)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func applyDisk(cfg *Config, disk diskConfig) {
	if disk.HTTP.Address != "" {
		cfg.HTTP.Address = disk.HTTP.Address
	}
	if disk.HTTP.PublicBaseURL != "" {
		cfg.HTTP.PublicBaseURL = disk.HTTP.PublicBaseURL
	}
	if d, err := time.ParseDuration(disk.HTTP.ReadTimeout); err == nil && d > 0 {
		cfg.HTTP.ReadTimeout = d
	}
	if d, err := time.ParseDuration(disk.HTTP.WriteTimeout); err == nil && d > 0 {
		cfg.HTTP.WriteTimeout = d
	}
	if disk.Database.URL != "" {
		cfg.Database.URL = disk.Database.URL
	}
	if disk.Database.Driver != "" {
		cfg.Database.Driver = disk.Database.Driver
	}
	if disk.Database.MaxConns > 0 {
		cfg.Database.MaxConns = disk.Database.MaxConns
	}
	if disk.Security.MasterKey != "" {
		cfg.Security.MasterKey = disk.Security.MasterKey
	}
	if disk.Security.CookieKey != "" {
		cfg.Security.CookieKey = disk.Security.CookieKey
	}
	cfg.Security.SecureCookies = disk.Security.SecureCookies
	cfg.Redis = disk.Redis
	if disk.Sync.Cron != "" {
		cfg.Sync.Cron = disk.Sync.Cron
	}
	if disk.Sync.Timezone != "" {
		cfg.Sync.Timezone = disk.Sync.Timezone
	}
	if disk.Sync.Concurrent > 0 {
		cfg.Sync.Concurrent = disk.Sync.Concurrent
	}
	if d, err := time.ParseDuration(disk.Cache.FreshFor); err == nil && d > 0 {
		cfg.Cache.FreshFor = d
	}
	if d, err := time.ParseDuration(disk.Cache.StaleFor); err == nil && d > 0 {
		cfg.Cache.StaleFor = d
	}
}

func applyEnv(cfg *Config) {
	setString("NYASUB_HTTP_ADDRESS", &cfg.HTTP.Address)
	setString("NYASUB_PUBLIC_BASE_URL", &cfg.HTTP.PublicBaseURL)
	setString("NYASUB_DATABASE_URL", &cfg.Database.URL)
	setString("NYASUB_DATABASE_DRIVER", &cfg.Database.Driver)
	setString("NYASUB_MASTER_KEY", &cfg.Security.MasterKey)
	setString("NYASUB_COOKIE_KEY", &cfg.Security.CookieKey)
	if value, ok := os.LookupEnv("NYASUB_REDIS_URL"); ok {
		cfg.Redis.URL = value
		cfg.Redis.Enabled = value != ""
	}
	setString("NYASUB_SYNC_CRON", &cfg.Sync.Cron)
	setString("NYASUB_TIMEZONE", &cfg.Sync.Timezone)
	if v, ok := os.LookupEnv("NYASUB_SECURE_COOKIES"); ok {
		cfg.Security.SecureCookies, _ = strconv.ParseBool(v)
	}
	if v, ok := os.LookupEnv("NYASUB_MAX_CONNECTIONS"); ok {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.Database.MaxConns = int32(n)
		}
	}
	if v, ok := os.LookupEnv("NYASUB_CACHE_FRESH_FOR"); ok {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cfg.Cache.FreshFor = d
		}
	}
	if v, ok := os.LookupEnv("NYASUB_CACHE_STALE_FOR"); ok {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cfg.Cache.StaleFor = d
		}
	}
}

func setString(name string, target *string) {
	if value, ok := os.LookupEnv(name); ok && value != "" {
		*target = value
	}
}
