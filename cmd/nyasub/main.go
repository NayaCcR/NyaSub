package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nayaccr/nyasub/internal/api"
	"github.com/nayaccr/nyasub/internal/auth"
	"github.com/nayaccr/nyasub/internal/config"
	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/integration/customhttp"
	"github.com/nayaccr/nyasub/internal/integration/nyasubconverter"
	redisclient "github.com/nayaccr/nyasub/internal/integration/redis"
	"github.com/nayaccr/nyasub/internal/integration/shlink"
	"github.com/nayaccr/nyasub/internal/integration/subconverter"
	"github.com/nayaccr/nyasub/internal/jobs"
	"github.com/nayaccr/nyasub/internal/nodes/manage"
	"github.com/nayaccr/nyasub/internal/nodes/probe"
	"github.com/nayaccr/nyasub/internal/provider"
	"github.com/nayaccr/nyasub/internal/rules"
	"github.com/nayaccr/nyasub/internal/setup"
	"github.com/nayaccr/nyasub/internal/source"
	"github.com/nayaccr/nyasub/internal/source/normalize"
	"github.com/nayaccr/nyasub/internal/subscription"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("NyaSub stopped", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	command := "serve"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		command = args[0]
		args = args[1:]
	}
	if command == "admin" && len(args) > 0 && args[0] == "create" {
		args = args[1:]
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	configPath := flags.String("config", "config.yaml", "configuration file")
	username := flags.String("username", "", "administrator username")
	password := flags.String("password", "", "administrator password")
	if err := flags.Parse(args); err != nil {
		return err
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	if command == "serve" && !cfg.Initialized() {
		return serveSetup(cfg, *configPath)
	}
	box, err := appcrypto.NewBox(cfg.Security.MasterKey)
	if err != nil {
		return err
	}
	ctx := context.Background()
	db, err := database.Open(ctx, cfg.Database.Driver, cfg.Database.URL, cfg.Database.MaxConns)
	if err != nil {
		return err
	}
	defer db.Close()
	switch command {
	case "migrate":
		return database.Migrate(ctx, db, "migrations")
	case "admin":
		if *username == "" || *password == "" {
			return errors.New("admin requires --username and --password")
		}
		if err := database.Migrate(ctx, db, "migrations"); err != nil {
			return err
		}
		return createAdmin(ctx, db, *username, *password)
	case "serve":
		if err := database.Migrate(ctx, db, "migrations"); err != nil {
			return err
		}
		return serve(cfg, db, box, *configPath)
	default:
		return fmt.Errorf("unknown command %q", command)
	}
}

func serveSetup(cfg config.Config, configPath string) error {
	webRoot := os.Getenv("NYASUB_WEB_ROOT")
	if webRoot == "" {
		webRoot = "web/out"
	}
	setupServer := &setup.Server{ConfigPath: configPath, WebRoot: webRoot, Config: cfg, Done: make(chan struct{})}
	h := setupServer.Handler()
	server := &http.Server{Addr: cfg.HTTP.Address, Handler: h, ReadTimeout: 15 * time.Second, WriteTimeout: 45 * time.Second}
	slog.Info("NyaSub setup required", "address", cfg.HTTP.Address, "path", "/setup")
	errCh := make(chan error, 1)
	go func() { errCh <- server.ListenAndServe() }()
	select {
	case <-setupServer.Done:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func serve(cfg config.Config, db *database.DB, box *appcrypto.Box, configPath string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	sources := source.NewService(db, box)
	probeEngine := probe.NewEngine(probe.EngineConfig{CorePath: cfg.Probe.CorePath, WorkDir: cfg.Probe.WorkDir})
	nodeManager := &manage.Service{DB: db, Box: box}
	nodeProbes := probe.NewService(func(ctx context.Context, org, id string) (normalize.Node, error) {
		detail, err := nodeManager.Get(ctx, org, id)
		if err != nil {
			return normalize.Node{}, err
		}
		if !detail.Enabled {
			return normalize.Node{}, errors.New("node is disabled")
		}
		return detail.Node, nil
	}, probeEngine)
	defer nodeProbes.Close()
	jobService := &jobs.Service{DB: db, Sources: sources}
	registry := provider.NewRegistry()
	push := nyasubconverter.New()
	custom := customhttp.New()
	sub := subconverter.New(db, box, cfg.HTTP.PublicBaseURL)
	registry.Register(provider.TypeNyaSubConverter, push)
	registry.Register(provider.TypeCustomHTTP, custom)
	registry.Register(provider.TypeSubConverter, sub)
	subscriptions := &subscription.Service{DB: db, Box: box, Providers: registry, FreshFor: cfg.Cache.FreshFor, StaleFor: cfg.Cache.StaleFor, PublicURL: cfg.HTTP.PublicBaseURL}
	webRoot := os.Getenv("NYASUB_WEB_ROOT")
	if webRoot == "" {
		webRoot = "web/out"
	}
	var redis *redisclient.Client
	if cfg.Redis.Enabled {
		redis = redisclient.New(cfg.Redis.URL)
	}
	serverAPI := &api.Server{DB: db, Box: box, Sessions: &auth.Sessions{DB: db, Box: box}, Subscriptions: subscriptions, Sources: sources, Jobs: jobService, Providers: registry, SubConverter: sub, Shlink: shlink.New(), PublicBaseURL: cfg.HTTP.PublicBaseURL, SecureCookies: cfg.Security.SecureCookies, WebRoot: webRoot, Logger: slog.Default(), Config: cfg, ConfigPath: configPath, Redis: redis}
	serverAPI.NodeProbes = nodeProbes
	serverAPI.ProbeEngine = probeEngine
	httpServer := &http.Server{Addr: cfg.HTTP.Address, Handler: serverAPI.Handler(), ReadTimeout: cfg.HTTP.ReadTimeout, WriteTimeout: cfg.HTTP.WriteTimeout, IdleTimeout: 60 * time.Second}
	for worker := 0; worker < cfg.Sync.Concurrent; worker++ {
		go jobService.Run(ctx)
	}
	go jobService.RunScheduler(ctx, cfg.Sync.Cron, cfg.Sync.Timezone)
	go (&provider.Monitor{DB: db, Box: box, Registry: registry}).Run(ctx)
	errCh := make(chan error, 1)
	go func() {
		slog.Info("NyaSub listening", "address", cfg.HTTP.Address)
		errCh <- httpServer.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		return httpServer.Shutdown(shutdownCtx)
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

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
	var userID string
	if err = tx.QueryRow(ctx, `INSERT INTO users(username,password_hash,role,status) VALUES($1,$2,'super_admin','active') ON CONFLICT(username) DO UPDATE SET password_hash=EXCLUDED.password_hash,role='super_admin',status='active',updated_at=now() RETURNING id`, username, hash).Scan(&userID); err != nil {
		return err
	}
	var orgID string
	err = tx.QueryRow(ctx, `SELECT id FROM organizations ORDER BY created_at LIMIT 1`).Scan(&orgID)
	if err != nil {
		if !errors.Is(err, database.ErrNoRows) {
			return err
		}
		if err = tx.QueryRow(ctx, `INSERT INTO organizations(name,owner_id) VALUES('Default', $1) RETURNING id`, userID).Scan(&orgID); err != nil {
			return err
		}
		if err = rules.SeedDefault(ctx, tx, orgID); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO organization_members(organization_id,user_id,role) VALUES($1,$2,'super_admin') ON CONFLICT(organization_id,user_id) DO UPDATE SET role='super_admin'`, orgID, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
