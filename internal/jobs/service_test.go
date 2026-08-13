package jobs

import (
	"context"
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
