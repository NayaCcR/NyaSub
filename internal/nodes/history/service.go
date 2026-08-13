package history

import (
	"context"
	"fmt"
	"time"

	"github.com/nayaccr/nyasub/internal/database"
)

type Item struct {
	ID                string    `json:"id"`
	SourceID          string    `json:"source_id"`
	SourceName        string    `json:"source_name"`
	Name              string    `json:"name"`
	Protocol          string    `json:"protocol"`
	FirstSeenAt       time.Time `json:"first_seen_at"`
	LastSeenAt        time.Time `json:"last_seen_at"`
	LastSourceVersion int64     `json:"last_source_version"`
	SeenCount         int64     `json:"seen_count"`
}

func List(ctx context.Context, db *database.DB, organizationID, sourceID string, limit int) ([]Item, error) {
	if limit < 1 || limit > 200 {
		limit = 100
	}
	query := `SELECT nh.id,nh.source_id,ss.name,nh.name,nh.protocol,nh.first_seen_at,nh.last_seen_at,nh.last_source_version,nh.seen_count FROM node_history nh JOIN subscription_sources ss ON ss.id=nh.source_id WHERE ss.organization_id=$1`
	args := []any{organizationID}
	if sourceID != "" {
		query += ` AND nh.source_id=$2`
		args = append(args, sourceID)
	}
	query += ` ORDER BY nh.last_seen_at DESC LIMIT ` + fmt.Sprint(limit)
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Item{}
	for rows.Next() {
		var item Item
		if err := rows.Scan(&item.ID, &item.SourceID, &item.SourceName, &item.Name, &item.Protocol, &item.FirstSeenAt, &item.LastSeenAt, &item.LastSourceVersion, &item.SeenCount); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
