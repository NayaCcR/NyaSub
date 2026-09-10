package manage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/source/normalize"
	"github.com/nayaccr/nyasub/internal/source/parser"
	"github.com/nayaccr/nyasub/internal/textutil"
)

type Service struct {
	DB  *database.DB
	Box *appcrypto.Box
}

type Input struct {
	SourceID   string          `json:"source_id,omitempty"`
	SourceName string          `json:"source_name,omitempty"`
	URI        *string         `json:"uri,omitempty"`
	Node       *normalize.Node `json:"node,omitempty"`
	Groups     *[]string       `json:"groups,omitempty"`
	Enabled    *bool           `json:"enabled,omitempty"`
}

type Detail struct {
	ID            string         `json:"id"`
	SourceID      string         `json:"source_id"`
	SourceName    string         `json:"source_name"`
	SourceType    string         `json:"source_type"`
	Node          normalize.Node `json:"node"`
	Groups        []string       `json:"groups"`
	Enabled       bool           `json:"enabled"`
	Overridden    bool           `json:"overridden"`
	SourceVersion int64          `json:"source_version"`
}

type Group struct {
	Name      string `json:"name"`
	NodeCount int    `json:"node_count"`
}

type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }
func invalid(message string) error       { return &ValidationError{Message: message} }

type queryer interface {
	QueryRow(context.Context, string, ...any) *sql.Row
	Query(context.Context, string, ...any) (*sql.Rows, error)
}

func (s *Service) Get(ctx context.Context, organizationID, nodeID string) (Detail, error) {
	return s.get(ctx, s.DB, organizationID, nodeID)
}

func (s *Service) get(ctx context.Context, db queryer, organizationID, nodeID string) (Detail, error) {
	var detail Detail
	var cipher, nonce []byte
	err := db.QueryRow(ctx, `SELECT sn.id,ss.id,ss.name,ss.source_type,ss.content_version,
		COALESCE(o.payload_ciphertext,sn.payload_ciphertext),COALESCE(o.payload_nonce,sn.payload_nonce),
		COALESCE(o.enabled,true),CASE WHEN o.node_id IS NOT NULL AND ss.source_type<>'manual' THEN true ELSE false END
		FROM source_nodes sn JOIN subscription_sources ss ON ss.id=sn.source_id
		LEFT JOIN source_node_overrides o ON o.node_id=sn.id
		WHERE sn.id=$1 AND ss.organization_id=$2 AND ss.deleted_at IS NULL`, nodeID, organizationID).
		Scan(&detail.ID, &detail.SourceID, &detail.SourceName, &detail.SourceType, &detail.SourceVersion, &cipher, &nonce, &detail.Enabled, &detail.Overridden)
	if err != nil {
		return Detail{}, err
	}
	plain, err := s.Box.Decrypt(cipher, nonce, []byte("source-node:"+detail.SourceID))
	if err != nil {
		return Detail{}, fmt.Errorf("decrypt node: %w", err)
	}
	if err := json.Unmarshal(plain, &detail.Node); err != nil {
		return Detail{}, err
	}
	detail.Node.SourceID = detail.SourceID
	detail.SourceName = textutil.Clean(detail.SourceName)
	detail.Groups = []string{}
	rows, err := db.Query(ctx, `SELECT nt.tag_value FROM node_tag_relations r JOIN node_tags nt ON nt.id=r.tag_id
		WHERE r.node_id=$1 AND nt.organization_id=$2 AND nt.tag_key='group' ORDER BY nt.tag_value`, nodeID, organizationID)
	if err != nil {
		return Detail{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return Detail{}, err
		}
		detail.Groups = append(detail.Groups, name)
	}
	return detail, rows.Err()
}

func (s *Service) Create(ctx context.Context, organizationID, creatorID string, input Input) (Detail, error) {
	node, err := parseInputNode(input, true)
	if err != nil {
		return Detail{}, err
	}
	groups, err := cleanGroups(input.Groups)
	if err != nil {
		return Detail{}, err
	}
	if input.SourceID != "" && strings.TrimSpace(input.SourceName) != "" {
		return Detail{}, invalid("choose an existing manual source or a new source name")
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return Detail{}, err
	}
	defer tx.Rollback(ctx)
	var member bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM organization_members WHERE organization_id=$1 AND user_id=$2)`, organizationID, creatorID).Scan(&member); err != nil {
		return Detail{}, err
	}
	if !member {
		return Detail{}, database.ErrNoRows
	}
	sourceID, err := s.manualSource(ctx, tx, organizationID, input)
	if err != nil {
		return Detail{}, err
	}
	var assigned bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_source_assignments WHERE user_id=$1 AND source_id=$2)`, creatorID, sourceID).Scan(&assigned); err != nil {
		return Detail{}, err
	}
	if !assigned {
		if _, err := tx.Exec(ctx, `INSERT INTO user_source_assignments(user_id,source_id) VALUES($1,$2)`, creatorID, sourceID); err != nil {
			return Detail{}, err
		}
	}
	node.SourceID = sourceID
	var duplicate bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM source_nodes WHERE source_id=$1 AND fingerprint=$2)`, sourceID, node.Fingerprint()).Scan(&duplicate); err != nil {
		return Detail{}, err
	}
	if duplicate {
		return Detail{}, invalid("this node already exists in the manual source")
	}
	version, err := bumpVersion(ctx, tx, sourceID)
	if err != nil {
		return Detail{}, err
	}
	var nodeID string
	if err := tx.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&nodeID); err != nil {
		return Detail{}, err
	}
	cipher, nonce, err := s.encrypt(*node)
	if err != nil {
		return Detail{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO source_nodes(id,source_id,name,protocol,fingerprint,payload_ciphertext,payload_nonce,position,source_version)
		VALUES($1,$2,$3,$4,$5,$6,$7,(SELECT COALESCE(MAX(position),-1)+1 FROM source_nodes WHERE source_id=$2),$8)`,
		nodeID, sourceID, node.Name, node.Protocol, node.Fingerprint(), cipher, nonce, version); err != nil {
		return Detail{}, err
	}
	if input.Enabled != nil && !*input.Enabled {
		if _, err := tx.Exec(ctx, `INSERT INTO source_node_overrides(node_id,enabled) VALUES($1,false)`, nodeID); err != nil {
			return Detail{}, err
		}
	}
	if err := replaceGroups(ctx, tx, organizationID, nodeID, groups); err != nil {
		return Detail{}, err
	}
	detail, err := s.get(ctx, tx, organizationID, nodeID)
	if err != nil {
		return Detail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Detail{}, err
	}
	return detail, nil
}

func (s *Service) manualSource(ctx context.Context, tx *database.Tx, organizationID string, input Input) (string, error) {
	if input.SourceID != "" {
		var id string
		err := tx.QueryRow(ctx, `SELECT id FROM subscription_sources WHERE id=$1 AND organization_id=$2 AND source_type='manual' AND deleted_at IS NULL`, input.SourceID, organizationID).Scan(&id)
		return id, err
	}
	name := textutil.Clean(strings.TrimSpace(input.SourceName))
	if name == "" {
		name = "独立节点"
	}
	if len(name) > 256 {
		return "", invalid("source name is too long")
	}
	var sourceID string
	err := tx.QueryRow(ctx, `SELECT id FROM subscription_sources WHERE organization_id=$1 AND source_type='manual' AND name=$2 AND deleted_at IS NULL ORDER BY created_at LIMIT 1`, organizationID, name).Scan(&sourceID)
	if err == nil {
		return sourceID, nil
	}
	if !errors.Is(err, database.ErrNoRows) {
		return "", err
	}
	if err := tx.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&sourceID); err != nil {
		return "", err
	}
	cipher, nonce, err := s.Box.Encrypt([]byte{}, []byte("source-url:"+sourceID))
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `INSERT INTO subscription_sources(id,organization_id,name,source_type,url_ciphertext,url_nonce,url_fingerprint) VALUES($1,$2,$3,'manual',$4,$5,$6)`, sourceID, organizationID, name, cipher, nonce, s.Box.Digest([]byte("manual:"+sourceID)))
	return sourceID, err
}

func (s *Service) Update(ctx context.Context, organizationID, nodeID string, input Input) (Detail, error) {
	if input.SourceID != "" || input.SourceName != "" {
		return Detail{}, invalid("a node cannot be moved to a different source")
	}
	if input.Node == nil && input.URI == nil && input.Groups == nil && input.Enabled == nil {
		return Detail{}, invalid("no node changes were provided")
	}
	node, err := parseInputNode(input, false)
	if err != nil {
		return Detail{}, err
	}
	groups, err := cleanGroups(input.Groups)
	if err != nil {
		return Detail{}, err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return Detail{}, err
	}
	defer tx.Rollback(ctx)
	current, err := s.get(ctx, tx, organizationID, nodeID)
	if err != nil {
		return Detail{}, err
	}
	version, err := bumpVersion(ctx, tx, current.SourceID)
	if err != nil {
		return Detail{}, err
	}
	if node != nil {
		node.SourceID = current.SourceID
		cipher, nonce, err := s.encrypt(*node)
		if err != nil {
			return Detail{}, err
		}
		if current.SourceType == "manual" {
			var duplicate bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM source_nodes WHERE source_id=$1 AND fingerprint=$2 AND id<>$3)`, current.SourceID, node.Fingerprint(), nodeID).Scan(&duplicate); err != nil {
				return Detail{}, err
			}
			if duplicate {
				return Detail{}, invalid("this node already exists in the manual source")
			}
			if _, err := tx.Exec(ctx, `UPDATE source_nodes SET name=$2,protocol=$3,fingerprint=$4,payload_ciphertext=$5,payload_nonce=$6,source_version=$7,updated_at=now() WHERE id=$1`, nodeID, node.Name, node.Protocol, node.Fingerprint(), cipher, nonce, version); err != nil {
				return Detail{}, err
			}
		} else {
			if err := ensureOverride(ctx, tx, nodeID); err != nil {
				return Detail{}, err
			}
			if _, err := tx.Exec(ctx, `UPDATE source_node_overrides SET payload_ciphertext=$2,payload_nonce=$3,updated_at=now() WHERE node_id=$1`, nodeID, cipher, nonce); err != nil {
				return Detail{}, err
			}
		}
	}
	if input.Enabled != nil {
		if err := ensureOverride(ctx, tx, nodeID); err != nil {
			return Detail{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE source_node_overrides SET enabled=$2,updated_at=now() WHERE node_id=$1`, nodeID, *input.Enabled); err != nil {
			return Detail{}, err
		}
	}
	if input.Groups != nil {
		if err := replaceGroups(ctx, tx, organizationID, nodeID, groups); err != nil {
			return Detail{}, err
		}
	}
	detail, err := s.get(ctx, tx, organizationID, nodeID)
	if err != nil {
		return Detail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Detail{}, err
	}
	return detail, nil
}

func (s *Service) Delete(ctx context.Context, organizationID, nodeID string) error {
	return s.remove(ctx, organizationID, nodeID, false)
}

func (s *Service) ResetOverride(ctx context.Context, organizationID, nodeID string) error {
	return s.remove(ctx, organizationID, nodeID, true)
}

func (s *Service) remove(ctx context.Context, organizationID, nodeID string, reset bool) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	current, err := s.get(ctx, tx, organizationID, nodeID)
	if err != nil {
		return err
	}
	if reset && current.SourceType == "manual" {
		return invalid("manual nodes do not have an upstream override")
	}
	if !reset && current.SourceType != "manual" {
		return invalid("upstream nodes cannot be deleted; disable the node instead")
	}
	if _, err := tx.Exec(ctx, `DELETE FROM source_node_overrides WHERE node_id=$1`, nodeID); err != nil {
		return err
	}
	if !reset {
		// Delete explicitly as well as using cascading foreign keys: existing
		// SQLite installations may not have foreign_keys enabled.
		if _, err := tx.Exec(ctx, `DELETE FROM node_tag_relations WHERE node_id=$1`, nodeID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM source_nodes WHERE id=$1`, nodeID); err != nil {
			return err
		}
	}
	if _, err := bumpVersion(ctx, tx, current.SourceID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) Groups(ctx context.Context, organizationID string) ([]Group, error) {
	rows, err := s.DB.Query(ctx, `SELECT nt.tag_value,COUNT(DISTINCT sn.id) FROM node_tags nt
		JOIN node_tag_relations r ON r.tag_id=nt.id JOIN source_nodes sn ON sn.id=r.node_id
		JOIN subscription_sources ss ON ss.id=sn.source_id
		WHERE nt.organization_id=$1 AND ss.organization_id=$1 AND ss.deleted_at IS NULL AND nt.tag_key='group'
		GROUP BY nt.tag_value ORDER BY nt.tag_value`, organizationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []Group{}
	for rows.Next() {
		var group Group
		if err := rows.Scan(&group.Name, &group.NodeCount); err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, rows.Err()
}

func parseInputNode(input Input, required bool) (*normalize.Node, error) {
	if input.URI != nil && input.Node != nil {
		return nil, invalid("provide either a node URI or node fields")
	}
	var node normalize.Node
	if input.URI != nil {
		raw := strings.TrimSpace(*input.URI)
		if len(strings.Fields(raw)) != 1 || !strings.Contains(raw, "://") {
			return nil, invalid("provide exactly one node URI")
		}
		// h2 is a common shorthand for Hysteria 2 in manually shared links.
		if strings.HasPrefix(strings.ToLower(raw), "h2://") {
			raw = "hysteria2://" + raw[len("h2://"):]
		}
		nodes, err := parser.Parse([]byte(raw))
		if err != nil || len(nodes) != 1 {
			return nil, invalid("invalid or unsupported node URI")
		}
		node = nodes[0]
	} else if input.Node != nil {
		node = *input.Node
	} else {
		if required {
			return nil, invalid("a node URI or node fields are required")
		}
		return nil, nil
	}
	node.Name = textutil.Clean(strings.TrimSpace(node.Name))
	node.Server = strings.TrimSpace(node.Server)
	node.Protocol = strings.ToLower(strings.TrimSpace(node.Protocol))
	if node.Protocol == "hy2" || node.Protocol == "h2" {
		node.Protocol = "hysteria2"
	}
	if err := node.Validate(); err != nil {
		return nil, invalid(err.Error())
	}
	if len(node.Name) > 256 || len(node.Server) > 253 || strings.ContainsAny(node.Server, " \t\r\n/@?#") {
		return nil, invalid("invalid node name or server")
	}
	return &node, nil
}

func cleanGroups(input *[]string) ([]string, error) {
	groups := []string{}
	if input == nil {
		return groups, nil
	}
	if len(*input) > 32 {
		return nil, invalid("a node can belong to at most 32 groups")
	}
	seen := map[string]bool{}
	for _, raw := range *input {
		name := textutil.Clean(strings.TrimSpace(raw))
		if name == "" || len(name) > 64 || strings.ContainsAny(name, "\r\n\x00") {
			return nil, invalid("group names must contain 1 to 64 bytes without line breaks")
		}
		if !seen[name] {
			groups = append(groups, name)
			seen[name] = true
		}
	}
	return groups, nil
}

func (s *Service) encrypt(node normalize.Node) ([]byte, []byte, error) {
	raw, err := json.Marshal(node)
	if err != nil {
		return nil, nil, err
	}
	return s.Box.Encrypt(raw, []byte("source-node:"+node.SourceID))
}

func bumpVersion(ctx context.Context, tx *database.Tx, sourceID string) (int64, error) {
	if _, err := tx.Exec(ctx, `UPDATE subscription_sources SET content_version=content_version+1,updated_at=now() WHERE id=$1`, sourceID); err != nil {
		return 0, err
	}
	var version int64
	err := tx.QueryRow(ctx, `SELECT content_version FROM subscription_sources WHERE id=$1`, sourceID).Scan(&version)
	return version, err
}

func ensureOverride(ctx context.Context, tx *database.Tx, nodeID string) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM source_node_overrides WHERE node_id=$1)`, nodeID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		_, err := tx.Exec(ctx, `INSERT INTO source_node_overrides(node_id) VALUES($1)`, nodeID)
		return err
	}
	return nil
}

func replaceGroups(ctx context.Context, tx *database.Tx, organizationID, nodeID string, groups []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM node_tag_relations WHERE node_id=$1 AND tag_id IN (SELECT id FROM node_tags WHERE organization_id=$2 AND tag_key='group')`, nodeID, organizationID); err != nil {
		return err
	}
	for _, name := range groups {
		var tagID string
		err := tx.QueryRow(ctx, `SELECT id FROM node_tags WHERE organization_id=$1 AND tag_key='group' AND tag_value=$2`, organizationID, name).Scan(&tagID)
		if errors.Is(err, database.ErrNoRows) {
			if err := tx.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&tagID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO node_tags(id,organization_id,tag_key,tag_value) VALUES($1,$2,'group',$3)`, tagID, organizationID, name); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO node_tag_relations(node_id,tag_id) VALUES($1,$2)`, nodeID, tagID); err != nil {
			return err
		}
	}
	return nil
}
