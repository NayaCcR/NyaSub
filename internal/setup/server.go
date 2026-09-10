package setup

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/nayaccr/nyasub/internal/auth"
	"github.com/nayaccr/nyasub/internal/config"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/rules"
)

type Server struct {
	ConfigPath string
	WebRoot    string
	Config     config.Config
	Done       chan struct{}
	once       sync.Once
	completed  bool
	mu         sync.RWMutex
}
type request struct {
	Driver, URL, RedisURL, PublicBaseURL, Username, Password string
	RedisEnabled                                             bool
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/setup/status", s.status)
	mux.HandleFunc("POST /api/v1/setup/test", s.test)
	mux.HandleFunc("POST /api/v1/setup/apply", s.apply)
	mux.HandleFunc("GET /", s.page)
	return mux
}
func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	if s.isCompleted() {
		http.NotFound(w, r)
		return
	}
	write(w, 200, map[string]any{"initialized": false, "drivers": []string{"postgres", "mysql", "sqlite"}, "redis_optional": true})
}
func (s *Server) test(w http.ResponseWriter, r *http.Request) {
	if s.isCompleted() {
		http.NotFound(w, r)
		return
	}
	var in request
	if !decode(r, &in) {
		write(w, 400, map[string]string{"error": "database URL is required"})
		return
	}
	if strings.EqualFold(in.Driver, "sqlite") && strings.TrimSpace(in.URL) == "" {
		in.URL = "sqlite://./data/nyasub.db"
	}
	if in.URL == "" {
		write(w, 400, map[string]string{"error": "database URL is required"})
		return
	}
	db, err := database.Open(r.Context(), in.Driver, in.URL, 2)
	if err != nil {
		write(w, 422, map[string]string{"error": err.Error(), "driver": in.Driver})
		return
	}
	db.Close()
	write(w, 200, map[string]string{"status": "ok"})
}
func (s *Server) apply(w http.ResponseWriter, r *http.Request) {
	if s.isCompleted() {
		http.NotFound(w, r)
		return
	}
	var in request
	if !decode(r, &in) || in.Driver == "" || in.Username == "" || len(in.Password) < 8 {
		write(w, 400, map[string]string{"error": "driver, database, username and a password of at least 8 characters are required"})
		return
	}
	if strings.EqualFold(in.Driver, "sqlite") && strings.TrimSpace(in.URL) == "" {
		in.URL = "sqlite://./data/nyasub.db"
	}
	if in.URL == "" {
		write(w, 400, map[string]string{"error": "database URL is required"})
		return
	}
	if in.PublicBaseURL == "" {
		in.PublicBaseURL = "http://127.0.0.1:8080"
	}
	master, _ := secret(32)
	cookie, _ := secret(32)
	cfg := s.Config
	cfg.Database.Driver = strings.ToLower(in.Driver)
	cfg.Database.URL = in.URL
	cfg.Redis.URL = in.RedisURL
	cfg.Redis.Enabled = in.RedisEnabled && in.RedisURL != ""
	cfg.HTTP.PublicBaseURL = in.PublicBaseURL
	cfg.Security.MasterKey = master
	cfg.Security.CookieKey = cookie
	if err := config.Save(s.ConfigPath, cfg); err != nil {
		write(w, 500, map[string]string{"error": "could not persist configuration"})
		return
	}
	if db, err := database.Open(r.Context(), cfg.Database.Driver, cfg.Database.URL, cfg.Database.MaxConns); err == nil {
		if err = database.Migrate(r.Context(), db, "migrations"); err == nil {
			err = createAdmin(r.Context(), db, in.Username, in.Password)
		}
		db.Close()
		if err != nil {
			write(w, 422, map[string]string{"error": "database initialized but administrator setup failed: " + err.Error()})
			return
		}
	} else {
		write(w, 422, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	s.completed = true
	s.mu.Unlock()
	write(w, 201, map[string]any{"status": "saved", "restart_required": true, "database_driver": cfg.Database.Driver, "admin_username": in.Username})
	if s.Done != nil {
		s.once.Do(func() { close(s.Done) })
	}
}

func (s *Server) isCompleted() bool { s.mu.RLock(); defer s.mu.RUnlock(); return s.completed }

func createAdmin(ctx context.Context, db *database.DB, username, password string) error {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var id string
	if err = tx.QueryRow(ctx, `INSERT INTO users(username,password_hash,role,status) VALUES($1,$2,'super_admin','active') ON CONFLICT(username) DO UPDATE SET password_hash=EXCLUDED.password_hash,role='super_admin',status='active' RETURNING id`, username, hash).Scan(&id); err != nil {
		return err
	}
	var org string
	if err = tx.QueryRow(ctx, `SELECT id FROM organizations ORDER BY created_at LIMIT 1`).Scan(&org); err != nil {
		if err != database.ErrNoRows {
			return err
		}
		if err = tx.QueryRow(ctx, `INSERT INTO organizations(name,owner_id) VALUES('Default',$1) RETURNING id`, id).Scan(&org); err != nil {
			return err
		}
		if err = rules.SeedDefault(ctx, tx, org); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO organization_members(organization_id,user_id,role) VALUES($1,$2,'super_admin') ON CONFLICT(organization_id,user_id) DO UPDATE SET role='super_admin'`, org, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	if s.isCompleted() {
		http.NotFound(w, r)
		return
	}
	if s.WebRoot != "" {
		path := filepath.Join(s.WebRoot, "setup", "index.html")
		if data, err := os.ReadFile(path); err == nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(data)
			return
		}
	}
	http.Error(w, "NyaSub setup is required. Open /setup after building the web app.", http.StatusServiceUnavailable)
}
func decode(r *http.Request, target any) bool {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(target) == nil
}
func write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": value})
}
func secret(size int) (string, error) {
	b := make([]byte, size)
	_, err := rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b), err
}
