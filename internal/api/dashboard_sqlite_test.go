package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/nayaccr/nyasub/internal/auth"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/source"
	"github.com/nayaccr/nyasub/internal/subscription"
)

func TestDashboardReportsPartialTrafficAndInitialSyncFailureSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "dashboard.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`INSERT INTO users(id,username,password_hash) VALUES('user','user','hash')`,
		`INSERT INTO organizations(id,name) VALUES('org','Org')`,
		`INSERT INTO subscription_sources(id,organization_id,name,url_ciphertext,url_nonce,url_fingerprint) VALUES('known','org','Known',X'00',X'00',X'00'),('unknown','org','Unknown',X'00',X'00',X'00'),('unassigned','org','Unassigned',X'00',X'00',X'00')`,
		`INSERT INTO user_source_assignments(user_id,source_id) VALUES('user','known'),('user','unknown')`,
		`INSERT INTO subscription_stats(source_id,upload,download,total) VALUES('known',10,20,100),('unassigned',10,10,1000)`,
		`UPDATE subscription_sources SET last_attempt_at=now() WHERE id='unknown'`,
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	server := &Server{DB: db, Subscriptions: &subscription.Service{DB: db}}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	request = request.WithContext(context.WithValue(ctx, userKey, auth.User{ID: "user", Role: "member"}))
	recorder := httptest.NewRecorder()
	server.dashboard(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("dashboard failed: %d %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		SourceCount int              `json:"source_count"`
		Remaining   *int64           `json:"remaining_bytes"`
		Known       int              `json:"known_traffic_source_count"`
		Unknown     int              `json:"unknown_traffic_source_count"`
		Complete    bool             `json:"traffic_complete"`
		SyncErrors  int              `json:"sync_errors"`
		Sources     []source.Summary `json:"sources"`
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(envelope.Data, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.SourceCount != 2 || payload.Remaining == nil || *payload.Remaining != 70 || payload.Known != 1 || payload.Unknown != 1 || payload.Complete || payload.SyncErrors != 1 {
		t.Fatalf("incorrect partial dashboard: %+v", payload)
	}
	if len(payload.Sources) != 2 || payload.Sources[1].Remaining != nil || payload.Sources[1].Status != "error" {
		t.Fatalf("unknown source incorrectly reported: %+v", payload.Sources)
	}
}
