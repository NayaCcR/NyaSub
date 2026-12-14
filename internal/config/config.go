package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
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
	Probe    Probe    `yaml:"probe"`
}

type Probe struct {
	CorePath string `yaml:"core_path"`
	WorkDir  string `yaml:"work_dir"`
}

type HTTP struct {
	Address       string        `yaml:"address"`
	PublicBaseURL string        `yaml:"public_base_url"`
	ReadTimeout   time.Duration `yaml:"-"`
	WriteTimeout  time.Duration `yaml:"-"`
}

type Database struct {
	Driver   string `yaml:"driver"`
	Host     string `yaml:"host,omitempty"`
	Port     int    `yaml:"port,omitempty"`
	Name     string `yaml:"name,omitempty"`
	User     string `yaml:"user,omitempty"`
	Password string `yaml:"password,omitempty"`
	SSLMode  string `yaml:"ssl_mode,omitempty"`
	Charset  string `yaml:"charset,omitempty"`
	Timezone string `yaml:"timezone,omitempty"`
	Path     string `yaml:"path,omitempty"`
	Params   string `yaml:"params,omitempty"`
	URL      string `yaml:"url,omitempty"`
	MaxConns int32  `yaml:"max_connections"`
}

type Redis struct {
	Enabled  bool   `yaml:"enabled"`
	Host     string `yaml:"host,omitempty"`
	Port     int    `yaml:"port,omitempty"`
	Username string `yaml:"username,omitempty"`
	Password string `yaml:"password,omitempty"`
	DB       int    `yaml:"db"`
	URL      string `yaml:"url,omitempty"`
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
	Probe Probe `yaml:"probe"`
}

func normalizeDriverName(driver string) string {
	d := strings.ToLower(strings.TrimSpace(driver))
	switch d {
	case "", "postgres", "postgresql", "pgx":
		return "postgres"
	case "mysql":
		return "mysql"
	case "sqlite", "sqlite3":
		return "sqlite"
	default:
		return d
	}
}

func (d Database) HasStructuredTarget() bool {
	switch normalizeDriverName(d.Driver) {
	case "sqlite":
		return strings.TrimSpace(d.Path) != ""
	case "postgres", "mysql":
		return strings.TrimSpace(d.Name) != "" ||
			strings.TrimSpace(d.Host) != "" ||
			strings.TrimSpace(d.User) != ""
	default:
		return false
	}
}

func (d Database) BuildURL() string {
	switch normalizeDriverName(d.Driver) {
	case "sqlite":
		p := strings.TrimSpace(d.Path)
		p = strings.TrimPrefix(p, "sqlite://")
		if p == "" {
			return strings.TrimSpace(d.URL)
		}
		params := strings.TrimPrefix(strings.TrimSpace(d.Params), "?")
		if p == ":memory:" || strings.HasPrefix(p, "file:") {
			if params != "" && !strings.Contains(p, "?") {
				return p + "?" + params
			}
			return p
		}
		built := "sqlite://" + p
		if params != "" && !strings.Contains(p, "?") {
			built += "?" + params
		}
		return built

	case "postgres":
		name := strings.TrimPrefix(strings.TrimSpace(d.Name), "/")
		if name == "" {
			return strings.TrimSpace(d.URL)
		}
		host := strings.TrimSpace(d.Host)
		if host == "" {
			host = "127.0.0.1"
		}
		port := d.Port
		if port <= 0 {
			port = 5432
		}
		sslMode := strings.TrimSpace(d.SSLMode)
		if sslMode == "" {
			sslMode = "disable"
		}
		q := url.Values{}
		if rawParams := strings.TrimPrefix(strings.TrimSpace(d.Params), "?"); rawParams != "" {
			if extra, err := url.ParseQuery(rawParams); err == nil {
				for k, vals := range extra {
					for _, v := range vals {
						q.Add(k, v)
					}
				}
			}
		}
		if q.Get("sslmode") == "" {
			q.Set("sslmode", sslMode)
		}
		u := &url.URL{
			Scheme:   "postgres",
			Host:     net.JoinHostPort(host, strconv.Itoa(port)),
			Path:     "/" + name,
			RawQuery: q.Encode(),
		}
		user := strings.TrimSpace(d.User)
		if d.Password != "" {
			u.User = url.UserPassword(user, d.Password)
		} else if user != "" {
			u.User = url.User(user)
		}
		return u.String()

	case "mysql":
		name := strings.TrimPrefix(strings.TrimSpace(d.Name), "/")
		if name == "" {
			return strings.TrimSpace(d.URL)
		}
		host := strings.TrimSpace(d.Host)
		if host == "" {
			host = "127.0.0.1"
		}
		port := d.Port
		if port <= 0 {
			port = 3306
		}
		mc := mysql.NewConfig()
		mc.User = strings.TrimSpace(d.User)
		mc.Passwd = d.Password
		mc.Net = "tcp"
		mc.Addr = net.JoinHostPort(host, strconv.Itoa(port))
		mc.DBName = name
		mc.ParseTime = true
		charset := strings.TrimSpace(d.Charset)
		if charset == "" {
			charset = "utf8mb4"
		}
		mc.Params = map[string]string{"charset": charset}
		tz := strings.TrimSpace(d.Timezone)
		if tz == "" || strings.EqualFold(tz, "Local") {
			mc.Loc = time.Local
		} else if loc, err := time.LoadLocation(tz); err == nil {
			mc.Loc = loc
		} else {
			mc.Loc = time.Local
		}
		if rawParams := strings.TrimPrefix(strings.TrimSpace(d.Params), "?"); rawParams != "" {
			if extra, err := url.ParseQuery(rawParams); err == nil {
				for k, vals := range extra {
					if strings.EqualFold(k, "parseTime") || strings.EqualFold(k, "loc") {
						continue
					}
					if len(vals) > 0 {
						mc.Params[k] = vals[len(vals)-1]
					}
				}
			}
		}
		return mc.FormatDSN()

	default:
		return strings.TrimSpace(d.URL)
	}
}

func (d *Database) SyncURL() {
	if built := d.BuildURL(); built != "" {
		d.URL = built
	}
}

func (d *Database) HydrateFieldsFromURL() {
	rawURL := strings.TrimSpace(d.URL)
	if rawURL == "" || d.HasStructuredTarget() {
		return
	}
	switch normalizeDriverName(d.Driver) {
	case "sqlite":
		raw := strings.TrimPrefix(rawURL, "sqlite://")
		if idx := strings.Index(raw, "?"); idx >= 0 {
			d.Params = raw[idx+1:]
			raw = raw[:idx]
		}
		d.Path = raw

	case "postgres":
		u, err := url.Parse(rawURL)
		if err != nil || u.Host == "" {
			return
		}
		if h, p, splitErr := net.SplitHostPort(u.Host); splitErr == nil {
			d.Host = h
			if n, convErr := strconv.Atoi(p); convErr == nil {
				d.Port = n
			}
		} else {
			d.Host = u.Host
			d.Port = 5432
		}
		d.Name = strings.TrimPrefix(u.Path, "/")
		if u.User != nil {
			d.User = u.User.Username()
			if pw, ok := u.User.Password(); ok {
				d.Password = pw
			}
		}
		q := u.Query()
		if sm := q.Get("sslmode"); sm != "" {
			d.SSLMode = sm
			q.Del("sslmode")
		}
		if rem := q.Encode(); rem != "" {
			d.Params = rem
		}

	case "mysql":
		trimmed := strings.TrimPrefix(rawURL, "mysql://")
		mc, err := mysql.ParseDSN(trimmed)
		if err != nil {
			return
		}
		d.User = mc.User
		d.Password = mc.Passwd
		d.Name = mc.DBName
		if mc.Addr != "" {
			if h, p, splitErr := net.SplitHostPort(mc.Addr); splitErr == nil {
				d.Host = h
				if n, convErr := strconv.Atoi(p); convErr == nil {
					d.Port = n
				}
			} else {
				d.Host = mc.Addr
				d.Port = 3306
			}
		}
		if cs, ok := mc.Params["charset"]; ok && cs != "" {
			d.Charset = cs
		}
		if mc.Loc != nil {
			d.Timezone = mc.Loc.String()
		}
	}
}

func (r Redis) HasStructuredTarget() bool {
	return strings.TrimSpace(r.Host) != "" ||
		r.Port > 0 ||
		strings.TrimSpace(r.Username) != "" ||
		r.Password != "" ||
		r.DB > 0
}

func (r Redis) BuildURL() string {
	if !r.HasStructuredTarget() {
		return strings.TrimSpace(r.URL)
	}
	host := strings.TrimSpace(r.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := r.Port
	if port <= 0 {
		port = 6379
	}
	db := r.DB
	if db < 0 {
		db = 0
	}
	u := &url.URL{
		Scheme: "redis",
		Host:   net.JoinHostPort(host, strconv.Itoa(port)),
		Path:   "/" + strconv.Itoa(db),
	}
	user := strings.TrimSpace(r.Username)
	if r.Password != "" || user != "" {
		u.User = url.UserPassword(user, r.Password)
	}
	return u.String()
}

func (r *Redis) SyncURL() {
	if built := r.BuildURL(); built != "" {
		r.URL = built
	}
}

func (r *Redis) HydrateFieldsFromURL() {
	rawURL := strings.TrimSpace(r.URL)
	if rawURL == "" || strings.TrimSpace(r.Host) != "" {
		return
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return
	}
	if h, p, splitErr := net.SplitHostPort(u.Host); splitErr == nil {
		r.Host = h
		if n, convErr := strconv.Atoi(p); convErr == nil {
			r.Port = n
		}
	} else {
		r.Host = u.Host
		r.Port = 6379
	}
	if u.User != nil {
		r.Username = u.User.Username()
		if pw, ok := u.User.Password(); ok {
			r.Password = pw
		}
	}
	if dbStr := strings.Trim(u.Path, "/"); dbStr != "" {
		if n, convErr := strconv.Atoi(dbStr); convErr == nil && n >= 0 {
			r.DB = n
		}
	}
}

func Load(path string) (Config, error) {
	cfg := Config{
		HTTP:     HTTP{Address: ":8080", PublicBaseURL: "http://127.0.0.1:8080", ReadTimeout: 15 * time.Second, WriteTimeout: 45 * time.Second},
		Database: Database{Driver: "postgres", MaxConns: 10},
		Sync:     Sync{Cron: "0 0 * * *", Timezone: "UTC", Concurrent: 2},
		Cache:    Cache{FreshFor: 10 * time.Minute, StaleFor: 72 * time.Hour},
		Probe:    Probe{WorkDir: "data/probes"},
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

	cfg.Database.HydrateFieldsFromURL()
	cfg.Redis.HydrateFieldsFromURL()
	cfg.Database.SyncURL()
	cfg.Redis.SyncURL()

	applyEnv(&cfg)
	return cfg, nil
}

func (c Config) Initialized() bool {
	dbURL := strings.TrimSpace(c.Database.BuildURL())
	if dbURL == "" {
		dbURL = strings.TrimSpace(c.Database.URL)
	}
	return dbURL != "" && c.Security.MasterKey != "" && c.Security.CookieKey != ""
}

func Save(path string, cfg Config) error {
	type diskHTTP struct {
		Address       string `yaml:"address"`
		PublicBaseURL string `yaml:"public_base_url"`
		ReadTimeout   string `yaml:"read_timeout"`
		WriteTimeout  string `yaml:"write_timeout"`
	}
	type disk struct {
		HTTP     diskHTTP          `yaml:"http"`
		Database Database          `yaml:"database"`
		Security Security          `yaml:"security"`
		Sync     Sync              `yaml:"sync"`
		Cache    map[string]string `yaml:"cache"`
		Redis    Redis             `yaml:"redis"`
		Probe    Probe             `yaml:"probe"`
	}

	dbOut := cfg.Database
	dbOut.HydrateFieldsFromURL()
	switch normalizeDriverName(dbOut.Driver) {
	case "sqlite":
		dbOut.Driver = "sqlite"
		dbOut.Host = ""
		dbOut.Port = 0
		dbOut.Name = ""
		dbOut.User = ""
		dbOut.Password = ""
		dbOut.SSLMode = ""
		dbOut.Charset = ""
		dbOut.Timezone = ""
		if dbOut.Path != "" {
			dbOut.URL = ""
		}
	case "postgres":
		dbOut.Driver = "postgres"
		dbOut.Path = ""
		dbOut.Charset = ""
		dbOut.Timezone = ""
		if dbOut.Name != "" {
			if dbOut.Host == "" {
				dbOut.Host = "127.0.0.1"
			}
			if dbOut.Port <= 0 {
				dbOut.Port = 5432
			}
			if dbOut.SSLMode == "" {
				dbOut.SSLMode = "disable"
			}
			dbOut.URL = ""
		}
	case "mysql":
		dbOut.Driver = "mysql"
		dbOut.Path = ""
		dbOut.SSLMode = ""
		if dbOut.Name != "" {
			if dbOut.Host == "" {
				dbOut.Host = "127.0.0.1"
			}
			if dbOut.Port <= 0 {
				dbOut.Port = 3306
			}
			if dbOut.Charset == "" {
				dbOut.Charset = "utf8mb4"
			}
			if dbOut.Timezone == "" {
				dbOut.Timezone = "Local"
			}
			dbOut.URL = ""
		}
	}

	redisOut := cfg.Redis
	redisOut.HydrateFieldsFromURL()
	if redisOut.Host == "" && redisOut.URL == "" {
		redisOut.Host = "127.0.0.1"
		redisOut.Port = 6379
	}
	if redisOut.Host != "" {
		if redisOut.Port <= 0 {
			redisOut.Port = 6379
		}
		redisOut.URL = ""
	}

	readTO := "15s"
	if cfg.HTTP.ReadTimeout > 0 {
		readTO = cfg.HTTP.ReadTimeout.String()
	}
	writeTO := "45s"
	if cfg.HTTP.WriteTimeout > 0 {
		writeTO = cfg.HTTP.WriteTimeout.String()
	}

	d := disk{
		HTTP: diskHTTP{
			Address:       cfg.HTTP.Address,
			PublicBaseURL: cfg.HTTP.PublicBaseURL,
			ReadTimeout:   readTO,
			WriteTimeout:  writeTO,
		},
		Database: dbOut,
		Security: cfg.Security,
		Sync:     cfg.Sync,
		Redis:    redisOut,
		Probe:    cfg.Probe,
		Cache: map[string]string{
			"fresh_for": cfg.Cache.FreshFor.String(),
			"stale_for": cfg.Cache.StaleFor.String(),
		},
	}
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
	if disk.Database.Driver != "" {
		cfg.Database.Driver = disk.Database.Driver
	}
	if disk.Database.Host != "" {
		cfg.Database.Host = disk.Database.Host
	}
	if disk.Database.Port > 0 {
		cfg.Database.Port = disk.Database.Port
	}
	if disk.Database.Name != "" {
		cfg.Database.Name = disk.Database.Name
	}
	if disk.Database.User != "" {
		cfg.Database.User = disk.Database.User
	}
	if disk.Database.Password != "" {
		cfg.Database.Password = disk.Database.Password
	}
	if disk.Database.SSLMode != "" {
		cfg.Database.SSLMode = disk.Database.SSLMode
	}
	if disk.Database.Charset != "" {
		cfg.Database.Charset = disk.Database.Charset
	}
	if disk.Database.Timezone != "" {
		cfg.Database.Timezone = disk.Database.Timezone
	}
	if disk.Database.Path != "" {
		cfg.Database.Path = disk.Database.Path
	}
	if disk.Database.Params != "" {
		cfg.Database.Params = disk.Database.Params
	}
	if disk.Database.URL != "" {
		cfg.Database.URL = disk.Database.URL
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
	if disk.Probe.CorePath != "" {
		cfg.Probe.CorePath = disk.Probe.CorePath
	}
	if disk.Probe.WorkDir != "" {
		cfg.Probe.WorkDir = disk.Probe.WorkDir
	}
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
	setString("NYASUB_DATABASE_DRIVER", &cfg.Database.Driver)

	dbFieldsEnvChanged := false
	for _, pair := range []struct {
		env    string
		target *string
	}{
		{"NYASUB_DATABASE_HOST", &cfg.Database.Host},
		{"NYASUB_DATABASE_NAME", &cfg.Database.Name},
		{"NYASUB_DATABASE_USER", &cfg.Database.User},
		{"NYASUB_DATABASE_PASSWORD", &cfg.Database.Password},
		{"NYASUB_DATABASE_SSL_MODE", &cfg.Database.SSLMode},
		{"NYASUB_DATABASE_CHARSET", &cfg.Database.Charset},
		{"NYASUB_DATABASE_TIMEZONE", &cfg.Database.Timezone},
		{"NYASUB_DATABASE_PATH", &cfg.Database.Path},
		{"NYASUB_DATABASE_PARAMS", &cfg.Database.Params},
	} {
		if v, ok := os.LookupEnv(pair.env); ok && v != "" {
			*pair.target = v
			dbFieldsEnvChanged = true
		}
	}
	if v, ok := os.LookupEnv("NYASUB_DATABASE_PORT"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.Database.Port = n
			dbFieldsEnvChanged = true
		}
	}
	if dbFieldsEnvChanged || cfg.Database.HasStructuredTarget() {
		cfg.Database.SyncURL()
	}
	if v, ok := os.LookupEnv("NYASUB_DATABASE_URL"); ok && v != "" {
		cfg.Database.URL = v
		cfg.Database.HydrateFieldsFromURL()
	}

	setString("NYASUB_MASTER_KEY", &cfg.Security.MasterKey)
	setString("NYASUB_COOKIE_KEY", &cfg.Security.CookieKey)
	setString("NYASUB_PROBE_CORE_PATH", &cfg.Probe.CorePath)
	setString("NYASUB_PROBE_WORK_DIR", &cfg.Probe.WorkDir)

	redisFieldsEnvChanged := false
	for _, pair := range []struct {
		env    string
		target *string
	}{
		{"NYASUB_REDIS_HOST", &cfg.Redis.Host},
		{"NYASUB_REDIS_USERNAME", &cfg.Redis.Username},
		{"NYASUB_REDIS_PASSWORD", &cfg.Redis.Password},
	} {
		if v, ok := os.LookupEnv(pair.env); ok && v != "" {
			*pair.target = v
			redisFieldsEnvChanged = true
		}
	}
	if v, ok := os.LookupEnv("NYASUB_REDIS_PORT"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.Redis.Port = n
			redisFieldsEnvChanged = true
		}
	}
	if v, ok := os.LookupEnv("NYASUB_REDIS_DB"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			cfg.Redis.DB = n
			redisFieldsEnvChanged = true
		}
	}
	if v, ok := os.LookupEnv("NYASUB_REDIS_ENABLED"); ok && v != "" {
		cfg.Redis.Enabled, _ = strconv.ParseBool(v)
	} else if redisFieldsEnvChanged && strings.TrimSpace(cfg.Redis.Host) != "" {
		cfg.Redis.Enabled = true
	}
	if redisFieldsEnvChanged || cfg.Redis.HasStructuredTarget() {
		cfg.Redis.SyncURL()
	}
	if value, ok := os.LookupEnv("NYASUB_REDIS_URL"); ok {
		cfg.Redis.URL = value
		cfg.Redis.Enabled = value != ""
		if value != "" {
			cfg.Redis.Host = ""
			cfg.Redis.HydrateFieldsFromURL()
		}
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
