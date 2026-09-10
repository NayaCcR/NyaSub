package jobs

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/nayaccr/nyasub/internal/database"
)

func TestClaimOneOnlyAllowsOneWorker(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", ":memory:", 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(ctx, `CREATE TABLE sync_jobs (
		id text PRIMARY KEY,
		source_id text NOT NULL,
		status text NOT NULL,
		run_after datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
		attempts integer NOT NULL DEFAULT 0,
		lease_until datetime,
		created_at datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at datetime NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO sync_jobs(id,source_id,status) VALUES('job-1','source-1','pending')`); err != nil {
		t.Fatal(err)
	}

	service := &Service{DB: db}
	start := make(chan struct{})
	results := make(chan bool, 2)
	errors := make(chan error, 2)
	var workers sync.WaitGroup
	for range 2 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			_, _, claimed, claimErr := service.claimOne(ctx)
			results <- claimed
			errors <- claimErr
		}()
	}
	close(start)
	workers.Wait()
	close(results)
	close(errors)

	claimedCount := 0
	for claimed := range results {
		if claimed {
			claimedCount++
		}
	}
	for claimErr := range errors {
		if claimErr != nil {
			t.Fatal(claimErr)
		}
	}
	if claimedCount != 1 {
		t.Fatalf("expected exactly one worker to claim the job, got %d", claimedCount)
	}
}

func TestEnqueueSQLiteValidatesScopeAndSupportsMemberRefresh(t *testing.T) {
	ctx := context.Background()
	service := newQueueTestService(t)
	for _, id := range []string{"manual", "disabled", "deleted", "foreign", "missing"} {
		if _, err := service.Enqueue(ctx, "admin", "admin", id, ""); err == nil {
			t.Fatalf("admin queued unavailable or foreign source %q", id)
		}
	}
	jobID, err := service.Enqueue(ctx, "admin", "admin", "remote", "")
	if err != nil || jobID == "" {
		t.Fatalf("authorized enqueue failed: %q, %v", jobID, err)
	}
	duplicateID, err := service.Enqueue(ctx, "admin", "admin", "remote", "")
	if err != nil || duplicateID != jobID {
		t.Fatalf("pending job was not reused: %q, %v", duplicateID, err)
	}
	if _, err := service.DB.Exec(ctx, `UPDATE sync_jobs SET status='succeeded' WHERE id=$1`, jobID); err != nil {
		t.Fatal(err)
	}
	memberJob, err := service.Enqueue(ctx, "member", "member", "remote", "")
	if err != nil || memberJob == "" {
		t.Fatalf("SQLite member refresh failed: %q, %v", memberJob, err)
	}
	if _, err := service.DB.Exec(ctx, `UPDATE sync_jobs SET status='succeeded' WHERE id=$1`, memberJob); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Enqueue(ctx, "member", "member", "remote", ""); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("member cooldown did not apply: %v", err)
	}
	if _, err := service.Enqueue(ctx, "member", "member", "foreign", ""); err == nil {
		t.Fatal("member queued unassigned source")
	}
}

func TestSchedulerSkipsManualAndUnavailableSourcesSQLite(t *testing.T) {
	ctx := context.Background()
	service := newQueueTestService(t)
	service.enqueueDue(ctx)
	rows, err := service.DB.Query(ctx, `SELECT source_id FROM sync_jobs ORDER BY source_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] != "foreign" || ids[1] != "remote" {
		t.Fatalf("scheduler queued unexpected sources: %v", ids)
	}
}

func newQueueTestService(t *testing.T) *Service {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "queue.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO users(id,username,password_hash,role) VALUES('admin','admin','hash','admin'),('member','member','hash','member')`,
		`INSERT INTO organizations(id,name) VALUES('org','Org'),('other','Other')`,
		`INSERT INTO organization_members(organization_id,user_id,role) VALUES('org','admin','admin'),('org','member','member')`,
		`INSERT INTO subscription_sources(id,organization_id,name,url_ciphertext,url_nonce,url_fingerprint,source_type) VALUES('remote','org','Remote',X'00',X'00',X'00','auto'),('manual','org','Manual',X'00',X'00',X'00','manual'),('disabled','org','Disabled',X'00',X'00',X'00','auto'),('deleted','org','Deleted',X'00',X'00',X'00','auto'),('foreign','other','Foreign',X'00',X'00',X'00','auto')`,
		`UPDATE subscription_sources SET enabled=false WHERE id='disabled'`,
		`UPDATE subscription_sources SET deleted_at=now() WHERE id='deleted'`,
		`INSERT INTO user_source_assignments(user_id,source_id) VALUES('member','remote')`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	return &Service{DB: db}
}
