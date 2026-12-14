package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestIndentedDatabaseAndRedisConfigLoadAndSave(t *testing.T) {
	dir := t.TempDir()

	t.Run("postgres indented YAML with special password characters", func(t *testing.T) {
		cfgPath := filepath.Join(dir, "pg.yaml")
		raw := `
http:
  address: "127.0.0.1:8080"
  public_base_url: "https://sub.example.com"
database:
  driver: postgres
  host: "10.0.0.12"
  port: 5432
  name: "nyasub_prod"
  user: "nyasub_admin"
  password: "p@ss:w/rd#123"
  ssl_mode: "require"
  max_connections: 16
security:
  master_key: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
  cookie_key: "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
  secure_cookies: true
redis:
  enabled: true
  host: "10.0.0.15"
  port: 6380
  password: "r#d!s@pass"
  db: 2
`
		if err := os.WriteFile(cfgPath, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if !cfg.Initialized() {
			t.Fatal("expected postgres config to be initialized")
		}
		wantURL := "postgres://nyasub_admin:p%40ss%3Aw%2Frd%23123@10.0.0.12:5432/nyasub_prod?sslmode=require"
		if cfg.Database.URL != wantURL {
			t.Fatalf("Database.URL = %q, want %q", cfg.Database.URL, wantURL)
		}
		wantRedis := "redis://:r%23d%21s%40pass@10.0.0.15:6380/2"
		if cfg.Redis.URL != wantRedis {
			t.Fatalf("Redis.URL = %q, want %q", cfg.Redis.URL, wantRedis)
		}

		savedPath := filepath.Join(dir, "pg-saved.yaml")
		if err := Save(savedPath, cfg); err != nil {
			t.Fatal(err)
		}
		savedBytes, err := os.ReadFile(savedPath)
		if err != nil {
			t.Fatal(err)
		}
		savedText := string(savedBytes)
		if strings.Contains(savedText, "\n  url:") {
			t.Fatalf("expected saved YAML to omit single-line url field, got:\n%s", savedText)
		}
		if !strings.Contains(savedText, "host: 10.0.0.12") || !strings.Contains(savedText, "name: nyasub_prod") {
			t.Fatalf("expected saved YAML to contain indented database fields, got:\n%s", savedText)
		}

		reloaded, err := Load(savedPath)
		if err != nil {
			t.Fatal(err)
		}
		if reloaded.Database.URL != wantURL || reloaded.Redis.URL != wantRedis {
			t.Fatalf("reloaded URLs mismatch: db=%q redis=%q", reloaded.Database.URL, reloaded.Redis.URL)
		}
	})

	t.Run("mysql indented YAML auto-builds tcp and parseTime DSN", func(t *testing.T) {
		cfgPath := filepath.Join(dir, "mysql.yaml")
		raw := `
database:
  driver: mysql
  host: "127.0.0.1"
  port: 3307
  name: "nyasub"
  user: "nya"
  password: "secret@123"
  charset: "utf8mb4"
  timezone: "UTC"
  max_connections: 12
security:
  master_key: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
  cookie_key: "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
`
		if err := os.WriteFile(cfgPath, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if !cfg.Initialized() {
			t.Fatal("expected mysql config to be initialized")
		}
		parsed, err := mysql.ParseDSN(cfg.Database.URL)
		if err != nil {
			t.Fatalf("ParseDSN(%q) failed: %v", cfg.Database.URL, err)
		}
		if parsed.Net != "tcp" || parsed.Addr != "127.0.0.1:3307" || parsed.DBName != "nyasub" || !parsed.ParseTime {
			t.Fatalf("unexpected parsed MySQL DSN: %+v", parsed)
		}
		if parsed.User != "nya" || parsed.Passwd != "secret@123" {
			t.Fatalf("unexpected MySQL credentials: user=%q pass=%q", parsed.User, parsed.Passwd)
		}
	})

	t.Run("sqlite indented path YAML and env field override", func(t *testing.T) {
		cfgPath := filepath.Join(dir, "sqlite.yaml")
		raw := `
database:
  driver: sqlite
  path: "./data/nyasub.db"
security:
  master_key: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
  cookie_key: "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
`
		if err := os.WriteFile(cfgPath, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Database.URL != "sqlite://./data/nyasub.db" {
			t.Fatalf("SQLite URL = %q, want sqlite://./data/nyasub.db", cfg.Database.URL)
		}

		t.Setenv("NYASUB_DATABASE_PATH", "/opt/nyasub/data/override.db")
		overridden, err := Load(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if overridden.Database.URL != "sqlite:///opt/nyasub/data/override.db" {
			t.Fatalf("Overridden SQLite URL = %q", overridden.Database.URL)
		}
	})
}
