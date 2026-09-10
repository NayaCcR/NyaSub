-- +goose Up
-- Keep administrator edits separate from the upstream snapshot so that source
-- synchronization can continue matching nodes by their original fingerprint.
CREATE TABLE source_node_overrides (
  node_id uuid PRIMARY KEY REFERENCES source_nodes(id) ON DELETE CASCADE,
  payload_ciphertext bytea,
  payload_nonce bytea,
  enabled boolean NOT NULL DEFAULT true,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((payload_ciphertext IS NULL) = (payload_nonce IS NULL))
);

-- +goose Down
DROP TABLE IF EXISTS source_node_overrides;
