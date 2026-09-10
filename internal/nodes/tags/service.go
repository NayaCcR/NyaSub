package tags

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/nayaccr/nyasub/internal/database"
)

type Service struct{ DB *database.DB }

type Input struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Color string `json:"color,omitempty"`
}

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (s *Service) Replace(ctx context.Context, organizationID, nodeID string, inputs []Input) error {
	var exists bool
	var sourceID string
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM source_nodes sn JOIN subscription_sources ss ON ss.id=sn.source_id WHERE sn.id=$1 AND ss.organization_id=$2),COALESCE((SELECT sn.source_id FROM source_nodes sn JOIN subscription_sources ss ON ss.id=sn.source_id WHERE sn.id=$1 AND ss.organization_id=$2),'')`, nodeID, organizationID).Scan(&exists, &sourceID); err != nil || !exists {
		return database.ErrNoRows
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `DELETE FROM node_tag_relations WHERE node_id=$1 AND tag_id IN (SELECT id FROM node_tags WHERE tag_key<>'group')`, nodeID); err != nil {
		return err
	}
	seen := map[string]struct{}{}
	for _, input := range inputs {
		input.Key, input.Value, input.Color = strings.TrimSpace(input.Key), strings.TrimSpace(input.Value), strings.TrimSpace(input.Color)
		if input.Key == "" || input.Value == "" || len(input.Key) > 32 || len(input.Value) > 64 {
			return errors.New("tag key and value are required and must be reasonably short")
		}
		if input.Color != "" && !colorPattern.MatchString(input.Color) {
			return errors.New("tag color must be a six-digit hex color")
		}
		key := strings.ToLower(input.Key + "\x00" + input.Value)
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		tagID, err := ensure(ctx, tx, organizationID, input)
		if err != nil {
			return err
		}
		var linked bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM node_tag_relations WHERE node_id=$1 AND tag_id=$2)`, nodeID, tagID).Scan(&linked); err != nil {
			return err
		}
		if !linked {
			if _, err = tx.Exec(ctx, `INSERT INTO node_tag_relations(node_id,tag_id) VALUES($1,$2)`, nodeID, tagID); err != nil {
				return err
			}
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE subscription_sources SET content_version=content_version+1,updated_at=now() WHERE id=$1`, sourceID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func ensure(ctx context.Context, tx *database.Tx, organizationID string, input Input) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id FROM node_tags WHERE organization_id=$1 AND tag_key=$2 AND tag_value=$3`, organizationID, input.Key, input.Value).Scan(&id)
	if err == nil {
		if input.Color != "" {
			_, _ = tx.Exec(ctx, `UPDATE node_tags SET color=$2 WHERE id=$1`, id, input.Color)
		}
		return id, nil
	}
	if !errors.Is(err, database.ErrNoRows) {
		return "", err
	}
	if err = tx.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&id); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO node_tags(id,organization_id,tag_key,tag_value,color) VALUES($1,$2,$3,$4,$5)`, id, organizationID, input.Key, input.Value, input.Color); err != nil {
		return "", fmt.Errorf("create node tag: %w", err)
	}
	return id, nil
}
