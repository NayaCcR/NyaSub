package source

import (
	"context"
	"math"
	"time"

	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/textutil"
)

// Summary keeps unknown accounting values distinct from a reported zero.
type Summary struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Remark         string     `json:"remark"`
	Type           string     `json:"type"`
	Enabled        bool       `json:"enabled"`
	ContentVersion int64      `json:"content_version"`
	NodeCount      int        `json:"node_count"`
	Upload         *int64     `json:"upload"`
	Download       *int64     `json:"download"`
	Total          *int64     `json:"total"`
	Remaining      *int64     `json:"remaining"`
	ExpireAt       *time.Time `json:"expire_at"`
	LastSyncAt     *time.Time `json:"last_sync_at"`
	LastAttemptAt  *time.Time `json:"last_attempt_at"`
	StatsUpdatedAt *time.Time `json:"stats_updated_at"`
	TrafficStatus  string     `json:"traffic_status"`
	Status         string     `json:"status"`
	URLConfigured  bool       `json:"url_configured"`
}

func ListForUser(ctx context.Context, db *database.DB, userID string) ([]Summary, error) {
	return listSummaries(ctx, db, `ss.enabled AND EXISTS(SELECT 1 FROM user_source_assignments a WHERE a.source_id=ss.id AND a.user_id=$1)`, userID)
}

func ListForOrganization(ctx context.Context, db *database.DB, organizationID string) ([]Summary, error) {
	return listSummaries(ctx, db, `ss.organization_id=$1`, organizationID)
}

func listSummaries(ctx context.Context, db *database.DB, condition, id string) ([]Summary, error) {
	rows, err := db.Query(ctx, `SELECT ss.id,ss.name,ss.remark,ss.source_type,ss.enabled,ss.content_version,
		(SELECT count(*) FROM source_nodes sn WHERE sn.source_id=ss.id),
		st.upload,st.download,st.total,st.expire_at,ss.last_sync_at,ss.last_attempt_at,st.updated_at
		FROM subscription_sources ss LEFT JOIN subscription_stats st ON st.source_id=ss.id
		WHERE ss.deleted_at IS NULL AND `+condition+` ORDER BY ss.name,ss.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Summary, 0)
	now := time.Now().UTC()
	for rows.Next() {
		var item Summary
		if err := rows.Scan(&item.ID, &item.Name, &item.Remark, &item.Type, &item.Enabled, &item.ContentVersion,
			&item.NodeCount, &item.Upload, &item.Download, &item.Total, &item.ExpireAt,
			&item.LastSyncAt, &item.LastAttemptAt, &item.StatsUpdatedAt); err != nil {
			return nil, err
		}
		item.Name, item.Remark = textutil.Clean(item.Name), textutil.Clean(item.Remark)
		item.URLConfigured = item.Type != "manual"
		item.Remaining = RemainingBytes(item.Upload, item.Download, item.Total)
		item.TrafficStatus = "unreported"
		if item.Upload != nil || item.Download != nil || item.Total != nil {
			item.TrafficStatus = "partial"
			if item.Remaining != nil {
				item.TrafficStatus = "reported"
			}
			if item.StatsUpdatedAt != nil && item.LastSyncAt != nil && item.StatsUpdatedAt.Before(*item.LastSyncAt) {
				item.TrafficStatus = "stale"
			}
		}
		switch {
		case !item.Enabled:
			item.Status = "disabled"
		case item.SyncFailed():
			item.Status = "error"
		case item.ExpireAt != nil && !item.ExpireAt.After(now), item.Remaining != nil && *item.Remaining == 0:
			item.Status = "error"
		case item.ExpireAt != nil && !item.ExpireAt.After(now.AddDate(0, 0, 7)), item.Remaining != nil && *item.Remaining <= *item.Total/10:
			item.Status = "warning"
		case item.LastSyncAt == nil && item.Type != "manual":
			item.Status = "unknown"
		default:
			item.Status = "healthy"
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s Summary) SyncFailed() bool {
	return s.Type != "manual" && s.LastAttemptAt != nil && (s.LastSyncAt == nil || s.LastAttemptAt.After(*s.LastSyncAt))
}

func RemainingBytes(upload, download, total *int64) *int64 {
	if upload == nil || download == nil || total == nil || *upload < 0 || *download < 0 || *total < 0 {
		return nil
	}
	remaining := int64(0)
	// Subtract in stages to avoid overflowing when adding two large counters.
	if *upload < *total && *download < *total-*upload {
		remaining = *total - *upload - *download
	}
	return &remaining
}

type TrafficAggregate struct {
	Upload    int64
	Download  int64
	Total     int64
	Remaining *int64
	ExpireAt  *time.Time
	Known     int
	Unknown   int
	Complete  bool
	Stale     bool
	Overflow  bool
}

// AggregateTraffic sums upstream account quotas, not per-user metered usage.
func AggregateTraffic(items []Summary) TrafficAggregate {
	var result TrafficAggregate
	var remaining int64
	for _, item := range items {
		if !item.Enabled {
			continue
		}
		if item.Remaining == nil {
			result.Unknown++
			continue
		}
		result.Known++
		result.Stale = result.Stale || item.TrafficStatus == "stale"
		for _, pair := range []struct{ sum, value *int64 }{
			{&result.Upload, item.Upload}, {&result.Download, item.Download}, {&result.Total, item.Total}, {&remaining, item.Remaining},
		} {
			if *pair.value > math.MaxInt64-*pair.sum {
				result.Overflow = true
				*pair.sum = math.MaxInt64
			} else {
				*pair.sum += *pair.value
			}
		}
		if item.ExpireAt != nil && (result.ExpireAt == nil || item.ExpireAt.Before(*result.ExpireAt)) {
			result.ExpireAt = item.ExpireAt
		}
	}
	if result.Known > 0 && !result.Overflow {
		result.Remaining = &remaining
	}
	result.Complete = result.Known > 0 && result.Unknown == 0 && !result.Overflow
	return result
}
