-- +goose Up
CREATE TABLE node_tags (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  tag_key text NOT NULL,
  tag_value text NOT NULL,
  color text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(organization_id, tag_key, tag_value)
);
CREATE INDEX node_tags_org_idx ON node_tags(organization_id, tag_key, tag_value);

CREATE TABLE node_tag_relations (
  node_id uuid NOT NULL REFERENCES source_nodes(id) ON DELETE CASCADE,
  tag_id uuid NOT NULL REFERENCES node_tags(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY(node_id, tag_id)
);

CREATE TABLE node_history (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  source_id uuid NOT NULL REFERENCES subscription_sources(id) ON DELETE CASCADE,
  fingerprint bytea NOT NULL,
  name text NOT NULL,
  protocol text NOT NULL,
  first_seen_at timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz NOT NULL DEFAULT now(),
  last_source_version bigint NOT NULL DEFAULT 0,
  seen_count bigint NOT NULL DEFAULT 1,
  UNIQUE(source_id, fingerprint)
);
CREATE INDEX node_history_source_last_seen_idx ON node_history(source_id, last_seen_at DESC);

INSERT INTO permissions(code, description) VALUES ('node_manage','Browse and tag normalized nodes');
INSERT INTO role_permissions(role, permission_code) VALUES ('super_admin','node_manage'),('admin','node_manage');

-- +goose Down
DROP TABLE IF EXISTS node_tag_relations, node_tags, node_history;
