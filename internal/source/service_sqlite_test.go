package source

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
)

func TestCreateAssignsCreatorWithSQLite(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	db := service.DB
	id, err := service.Create(ctx, CreateInput{OrganizationID: "org-1", CreatorID: "user-1", Name: "Example", URL: "https://example.com/sub"})
	if err != nil {
		t.Fatal(err)
	}
	var assigned int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM user_source_assignments WHERE user_id=$1 AND source_id=$2`, "user-1", id).Scan(&assigned); err != nil {
		t.Fatal(err)
	}
	if assigned != 1 {
		t.Fatalf("expected source creator to be assigned, got %d assignments", assigned)
	}
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "nyasub.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	box, err := appcrypto.NewBox("01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO users(id,username,password_hash,role,status) VALUES($1,$2,$3,'super_admin','active')`, "user-1", "tester", "hash"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO organizations(id,name,owner_id) VALUES($1,$2,$3)`, "org-1", "Test", "user-1"); err != nil {
		t.Fatal(err)
	}
	return NewService(db, box)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSyncSQLiteKeepsNodesAndLastValidTraffic(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	id, err := service.Create(ctx, CreateInput{OrganizationID: "org-1", CreatorID: "user-1", Name: "Example", URL: "https://example.com/sub"})
	if err != nil {
		t.Fatal(err)
	}
	header := "upload=10; download=20; total=100; expire=1893456000; plan=Premium"
	name := "Tokyo"
	service.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Subscription-Userinfo": []string{header}}, Body: io.NopCloser(strings.NewReader("trojan://test-secret@edge.example.com:443#" + name))}, nil
	})}
	result, err := service.Sync(ctx, id)
	if err != nil || result.NodeCount != 1 {
		t.Fatalf("first sync: %+v, %v", result, err)
	}
	items, err := ListForUser(ctx, service.DB, "user-1")
	if err != nil || len(items) != 1 || items[0].Remaining == nil || *items[0].Remaining != 70 || items[0].TrafficStatus != "reported" {
		t.Fatalf("reported traffic: %+v, %v", items, err)
	}
	var nodeID string
	if err := service.DB.QueryRow(ctx, `SELECT id FROM source_nodes WHERE source_id=$1`, id).Scan(&nodeID); err != nil {
		t.Fatal(err)
	}
	// Force a distinct historical timestamp without depending on clock sleeps.
	if _, err := service.DB.Exec(ctx, `UPDATE subscription_stats SET updated_at=$2 WHERE source_id=$1`, id, time.Now().UTC().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, nextHeader := range []string{"upload=broken;total=100", "", "total=9223372036854775808"} {
		header, name = nextHeader, "Renamed"
		result, err = service.Sync(ctx, id)
		if err != nil || result.NodeCount != 1 {
			t.Fatalf("optional header %q prevented node sync: %+v, %v", header, result, err)
		}
		items, err = ListForUser(ctx, service.DB, "user-1")
		if err != nil || len(items) != 1 || items[0].Remaining == nil || *items[0].Remaining != 70 || items[0].TrafficStatus != "stale" {
			t.Fatalf("last valid traffic lost: %+v, %v", items, err)
		}
		var afterID, afterName string
		if err := service.DB.QueryRow(ctx, `SELECT id,name FROM source_nodes WHERE source_id=$1`, id).Scan(&afterID, &afterName); err != nil {
			t.Fatal(err)
		}
		if afterID != nodeID || afterName != name {
			t.Fatal("synchronization did not preserve and update the node")
		}
	}
}

func TestStatsSQLiteDistinguishesUnknownAndFailedFirstSync(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	id, err := service.Create(ctx, CreateInput{OrganizationID: "org-1", CreatorID: "user-1", Name: "No metadata", URL: "https://example.com/sub"})
	if err != nil {
		t.Fatal(err)
	}
	service.MarkAttemptFailed(ctx, id)
	items, err := ListForOrganization(ctx, service.DB, "org-1")
	if err != nil || len(items) != 1 || items[0].Remaining != nil || items[0].TrafficStatus != "unreported" || items[0].Status != "error" {
		t.Fatalf("unknown traffic or first failure misclassified: %+v, %v", items, err)
	}
	aggregate := AggregateTraffic(items)
	if aggregate.Remaining != nil || aggregate.Known != 0 || aggregate.Unknown != 1 || aggregate.Complete {
		t.Fatalf("unknown traffic must not display zero: %+v", aggregate)
	}
}

func TestSyncSQLiteReportsTrafficWithoutExpiry(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t)
	id, err := service.Create(ctx, CreateInput{OrganizationID: "org-1", CreatorID: "user-1", Name: "Pay by traffic", URL: "https://example.com/sub"})
	if err != nil {
		t.Fatal(err)
	}
	service.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://example.com/sub" || r.Header.Get("User-Agent") != "NyaSub/1.0 subscription-sync" {
			t.Fatalf("unexpected subscription request")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Subscription-Userinfo": []string{"upload=10; download=20; total=100; expire="}}, Body: io.NopCloser(strings.NewReader("trojan://test-secret@edge.example.com:443#Example"))}, nil
	})}
	result, err := service.Sync(ctx, id)
	if err != nil || result.NodeCount != 1 || result.ErrorCode != "" {
		t.Fatalf("sync: %+v, %v", result, err)
	}
	items, err := ListForOrganization(ctx, service.DB, "org-1")
	if err != nil || len(items) != 1 {
		t.Fatalf("source summaries: %+v, %v", items, err)
	}
	item := items[0]
	if item.Remaining == nil || *item.Remaining != 70 || item.ExpireAt != nil || item.TrafficStatus != "reported" || item.Status != "healthy" {
		t.Fatalf("empty expiry must not discard complete counters: %+v", item)
	}
	if aggregate := AggregateTraffic(items); !aggregate.Complete || aggregate.ExpireAt != nil || aggregate.Remaining == nil || *aggregate.Remaining != 70 {
		t.Fatalf("no-expiry source must participate in traffic aggregation: %+v", aggregate)
	}
}
