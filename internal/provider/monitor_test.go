package provider

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/nayaccr/nyasub/internal/database"
)

type databaseCheckingConverter struct {
	db    *database.DB
	calls int
}

func (c *databaseCheckingConverter) Convert(context.Context, Provider, Request) (Response, error) {
	return Response{}, nil
}

func (c *databaseCheckingConverter) Test(ctx context.Context, configured Provider) (json.RawMessage, error) {
	c.calls++
	var count int
	if err := c.db.QueryRow(ctx, `SELECT count(*) FROM converter_providers`).Scan(&count); err != nil {
		return nil, err
	}
	if configured.ID == "offline" {
		return nil, errors.New("test provider unavailable")
	}
	return json.RawMessage(`{"formats":["clash-meta"]}`), nil
}

func TestMonitorReleasesSQLiteConnectionBeforeTestingAndUpdating(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "monitor.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`INSERT INTO organizations(id,name) VALUES('org','Org')`,
		`INSERT INTO converter_providers(id,organization_id,name,type,endpoint,capabilities) VALUES('online','org','Online','custom_http','https://converter.example.com','{}'),('offline','org','Offline','custom_http','https://converter.example.com','{"cached":true}')`,
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	converter := &databaseCheckingConverter{db: db}
	registry := NewRegistry()
	registry.Register(TypeCustomHTTP, converter)
	monitor := &Monitor{DB: db, Registry: registry}
	monitor.check(ctx)
	if ctx.Err() != nil {
		t.Fatalf("monitor waited for SQLite's held connection until timeout: %v", ctx.Err())
	}
	if converter.calls != 2 {
		t.Fatalf("text JSON capabilities prevented provider tests: calls=%d", converter.calls)
	}
	for _, id := range []string{"online", "offline"} {
		var status string
		var capabilities []byte
		var lastTested *time.Time
		if err := db.QueryRow(ctx, `SELECT status,capabilities,last_tested_at FROM converter_providers WHERE id=$1`, id).Scan(&status, &capabilities, &lastTested); err != nil {
			t.Fatal(err)
		}
		if lastTested == nil {
			t.Fatalf("provider %s was never updated", id)
		}
		if id == "online" && (status != "healthy" || string(capabilities) != `{"formats":["clash-meta"]}`) {
			t.Fatalf("healthy provider result was not persisted: %s %s", status, capabilities)
		}
		if id == "offline" && (status != "unavailable" || string(capabilities) != `{"cached":true}`) {
			t.Fatalf("failed provider lost cached capabilities: %s %s", status, capabilities)
		}
	}
}
