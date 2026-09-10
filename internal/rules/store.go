package rules

import (
	"context"
	"errors"
	"strings"

	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/textutil"
)

type Store struct{ DB *database.DB }

// DefaultID is shared by the editor and creation API. Explicit profile bindings
// stay fixed when a different template becomes the default for future profiles.
func (s *Store) DefaultID(ctx context.Context, organizationID string) (string, error) {
	var id string
	err := s.DB.QueryRow(ctx, `SELECT id FROM rule_templates WHERE organization_id=$1 AND enabled ORDER BY priority DESC,name,id LIMIT 1`, organizationID).Scan(&id)
	return id, err
}

func (s *Store) SaveImport(ctx context.Context, organizationID, name, description string, imported ImportResult, makeDefault bool) (string, error) {
	name = textutil.Clean(strings.TrimSpace(name))
	if name == "" || len(name) > 256 {
		return "", errors.New("rule name must contain 1 to 256 bytes")
	}
	if err := ValidateRoutingPayload(imported.RulePayload); err != nil {
		return "", err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var priority int
	if makeDefault {
		priority, err = nextPriority(ctx, tx, organizationID)
		if err != nil {
			return "", err
		}
	} else {
		// An unchecked default option must not displace an existing template,
		// even when all existing priorities are zero or negative.
		var lowest *int
		if err := tx.QueryRow(ctx, `SELECT MIN(priority) FROM rule_templates WHERE organization_id=$1 AND enabled`, organizationID).Scan(&lowest); err != nil {
			return "", err
		}
		if lowest != nil {
			if *lowest <= -2147483648 {
				return "", errors.New("rule priority limit reached")
			}
			priority = *lowest - 1
		}
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO rule_templates(organization_id,name,description,node_filter,node_transform,rule_payload,priority,enabled) VALUES($1,$2,$3,$4,$5,$6,$7,true) RETURNING id`, organizationID, name, textutil.Clean(strings.TrimSpace(description)), imported.NodeFilter, imported.NodeTransform, imported.RulePayload, priority).Scan(&id)
	if err != nil {
		return "", err
	}
	return id, tx.Commit(ctx)
}

func (s *Store) SetDefault(ctx context.Context, organizationID, id string) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM rule_templates WHERE id=$1 AND organization_id=$2)`, id, organizationID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return database.ErrNoRows
	}
	priority, err := nextPriority(ctx, tx, organizationID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE rule_templates SET priority=$3,enabled=true,revision=revision+1,updated_at=now() WHERE id=$1 AND organization_id=$2`, id, organizationID, priority); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func nextPriority(ctx context.Context, tx *database.Tx, org string) (int, error) {
	var highest int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(priority),0) FROM rule_templates WHERE organization_id=$1`, org).Scan(&highest); err != nil {
		return 0, err
	}
	if highest >= 2147483647 {
		return 0, errors.New("rule priority limit reached; lower existing priorities first")
	}
	return highest + 1, nil
}
