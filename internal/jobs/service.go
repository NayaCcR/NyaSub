package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/source"
)

var ErrRateLimited = errors.New("refresh rate limit exceeded")

type Service struct {
	DB      *database.DB
	Sources *source.Service
}

func (s *Service) Enqueue(ctx context.Context, userID, role, sourceID, ip string) (string, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	admin := role == "admin" || role == "super_admin"
	var allowed bool
	condition := `EXISTS(SELECT 1 FROM user_source_assignments a WHERE a.source_id=ss.id AND a.user_id=$2)`
	if admin {
		condition = `EXISTS(SELECT 1 FROM organization_members om WHERE om.organization_id=ss.organization_id AND om.user_id=$2)`
	}
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM subscription_sources ss WHERE ss.id=$1 AND ss.enabled AND ss.deleted_at IS NULL AND ss.source_type<>'manual' AND `+condition+`)`, sourceID, userID).Scan(&allowed); err != nil {
		return "", err
	}
	if !allowed {
		return "", errors.New("source is unavailable or is not authorized for synchronization")
	}
	if !admin {
		var assigned bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_source_assignments WHERE user_id=$1 AND source_id=$2)`, userID, sourceID).Scan(&assigned); err != nil || !assigned {
			return "", errors.New("source is not assigned")
		}
		if s.DB.Dialect == "postgres" {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, userID); err != nil {
				return "", err
			}
		}
	}
	var existingJob string
	err = tx.QueryRow(ctx, `SELECT id FROM sync_jobs WHERE source_id=$1 AND status IN ('pending','running') LIMIT 1`, sourceID).Scan(&existingJob)
	if err == nil {
		return existingJob, tx.Commit(ctx)
	}
	if !errors.Is(err, database.ErrNoRows) {
		return "", err
	}
	if !admin {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM refresh_logs WHERE user_id=$1 AND requested_at>now()-interval '24 hours' AND status='accepted'`, userID).Scan(&count); err != nil {
			return "", err
		}
		var latest time.Time
		err := tx.QueryRow(ctx, `SELECT requested_at FROM refresh_logs WHERE user_id=$1 AND status='accepted' ORDER BY requested_at DESC LIMIT 1`, userID).Scan(&latest)
		if err != nil && !errors.Is(err, database.ErrNoRows) {
			return "", err
		}
		if count >= 3 || (!latest.IsZero() && time.Since(latest) < 10*time.Minute) {
			return "", ErrRateLimited
		}
	}
	var jobID string
	err = tx.QueryRow(ctx, `INSERT INTO sync_jobs(source_id,requested_by,origin) VALUES($1,$2,'manual') ON CONFLICT(source_id) WHERE status IN ('pending','running') DO UPDATE SET updated_at=sync_jobs.updated_at RETURNING id`, sourceID, userID).Scan(&jobID)
	if err != nil {
		return "", err
	}
	var parsedIP any
	if net.ParseIP(ip) != nil {
		parsedIP = ip
	}
	_, err = tx.Exec(ctx, `INSERT INTO refresh_logs(user_id,source_id,job_id,status,ip) VALUES($1,$2,$3,'accepted',$4)`, userID, sourceID, jobID, parsedIP)
	if err != nil {
		return "", err
	}
	return jobID, tx.Commit(ctx)
}

func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.runOne(ctx); err != nil {
				slog.Default().Error("run sync job", "error", err)
			}
		}
	}
}

func (s *Service) RunScheduler(ctx context.Context, expression, timezone string) {
	hour, minute := parseDailyCron(expression)
	location, err := time.LoadLocation(timezone)
	if err != nil {
		location = time.UTC
	}
	for {
		now := time.Now().In(location)
		next := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, location)
		if !next.After(now) {
			next = next.AddDate(0, 0, 1)
		}
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			s.enqueueDue(ctx)
		}
	}
}

func parseDailyCron(expression string) (int, int) {
	var minute, hour int
	if _, err := fmt.Sscanf(expression, "%d %d * * *", &minute, &hour); err != nil || minute < 0 || minute > 59 || hour < 0 || hour > 23 {
		return 0, 0
	}
	return hour, minute
}

func (s *Service) enqueueDue(ctx context.Context) {
	_, _ = s.DB.Exec(ctx, `
		INSERT INTO sync_jobs(source_id,origin)
		SELECT id,'scheduled' FROM subscription_sources
		WHERE enabled AND deleted_at IS NULL AND source_type<>'manual' AND (last_attempt_at IS NULL OR last_attempt_at<now()-interval '24 hours')
		ON CONFLICT(source_id) WHERE status IN ('pending','running') DO NOTHING`)
}

func (s *Service) runOne(ctx context.Context) error {
	// Recover jobs left running by a stopped process. The lease makes this safe
	// for databases that support concurrent workers; SQLite uses one connection.
	if _, err := s.DB.Exec(ctx, `UPDATE sync_jobs SET status='pending',lease_until=NULL,updated_at=now() WHERE status='running' AND lease_until IS NOT NULL AND lease_until<now()`); err != nil {
		return err
	}
	jobID, sourceID, claimed, err := s.claimOne(ctx)
	if err != nil || !claimed {
		return err
	}
	result, syncErr := s.Sources.Sync(ctx, sourceID)
	status := "succeeded"
	errorMessage := ""
	if syncErr != nil {
		status = "failed"
		errorMessage = syncErr.Error()
		s.Sources.MarkAttemptFailed(ctx, sourceID)
	}
	resultTag, err := s.DB.Exec(ctx, `UPDATE sync_jobs SET status=$2,error_message=NULLIF($3,''),lease_until=NULL,updated_at=now() WHERE id=$1 AND status='running'`, jobID, status, errorMessage)
	if err != nil {
		return err
	}
	if database.RowsAffected(resultTag) != 1 {
		return fmt.Errorf("sync job %s was not running when completion was recorded", jobID)
	}
	if _, err = s.DB.Exec(ctx, `INSERT INTO sync_logs(job_id,source_id,status,http_status,duration_ms,error_code,error_message,node_count) VALUES($1,$2,$3,$4,$5,NULLIF($6,''),NULLIF($7,''),$8)`, jobID, sourceID, status, nullInt(result.HTTPStatus), result.Duration.Milliseconds(), result.ErrorCode, errorMessage, result.NodeCount); err != nil {
		return err
	}
	return syncErr
}

func (s *Service) claimOne(ctx context.Context) (jobID, sourceID string, claimed bool, err error) {
	err = s.DB.QueryRow(ctx, `SELECT id,source_id FROM sync_jobs WHERE status='pending' AND run_after<=now() ORDER BY created_at LIMIT 1`).Scan(&jobID, &sourceID)
	if errors.Is(err, database.ErrNoRows) || (err != nil && strings.Contains(strings.ToLower(err.Error()), "no rows")) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	claimResult, err := s.DB.Exec(ctx, `UPDATE sync_jobs SET status='running',attempts=attempts+1,lease_until=now()+interval '2 minutes',updated_at=now() WHERE id=$1 AND status='pending'`, jobID)
	if err != nil {
		return "", "", false, err
	}
	if database.RowsAffected(claimResult) != 1 {
		// Another worker claimed the candidate after our SELECT.
		return "", "", false, nil
	}
	return jobID, sourceID, true, nil
}
func nullInt(value int) any {
	if value == 0 {
		return nil
	}
	return value
}
