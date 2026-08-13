-- +goose Up
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS citext;

CREATE TYPE user_role AS ENUM ('super_admin', 'admin', 'member', 'guest');
CREATE TYPE user_status AS ENUM ('active', 'disabled');
CREATE TYPE provider_type AS ENUM ('nyasub_converter', 'subconverter', 'custom_http');
CREATE TYPE provider_status AS ENUM ('unknown', 'healthy', 'degraded', 'unavailable', 'disabled');
CREATE TYPE provider_visibility AS ENUM ('private', 'organization', 'public');
CREATE TYPE privacy_level AS ENUM ('local', 'trusted', 'external');
CREATE TYPE job_status AS ENUM ('pending', 'running', 'succeeded', 'failed', 'cancelled');

CREATE TABLE users (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), username citext NOT NULL UNIQUE,
  password_hash text NOT NULL, role user_role NOT NULL DEFAULT 'member', status user_status NOT NULL DEFAULT 'active',
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE plans (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), code text NOT NULL UNIQUE, name text NOT NULL,
  limits jsonb NOT NULL DEFAULT '{}', enabled boolean NOT NULL DEFAULT true, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE organizations (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), name text NOT NULL, owner_id uuid REFERENCES users(id), plan_id uuid REFERENCES plans(id),
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE organization_members (
  organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE, role user_role NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY (organization_id, user_id)
);
CREATE TABLE organization_quotas (
  organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE, key text NOT NULL,
  limit_value bigint, used_value bigint NOT NULL DEFAULT 0, reset_at timestamptz,
  PRIMARY KEY (organization_id, key)
);
CREATE TABLE permissions (code text PRIMARY KEY, description text NOT NULL);
CREATE TABLE role_permissions (
  role user_role NOT NULL, permission_code text NOT NULL REFERENCES permissions(code) ON DELETE CASCADE,
  PRIMARY KEY (role, permission_code)
);

CREATE TABLE subscription_sources (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), organization_id uuid NOT NULL REFERENCES organizations(id),
  name text NOT NULL, remark text NOT NULL DEFAULT '', url_ciphertext bytea NOT NULL, url_nonce bytea NOT NULL,
  url_fingerprint bytea NOT NULL, source_type text NOT NULL DEFAULT 'auto', enabled boolean NOT NULL DEFAULT true,
  content_version bigint NOT NULL DEFAULT 0, last_sync_at timestamptz, last_attempt_at timestamptz,
  deleted_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX subscription_sources_org_idx ON subscription_sources(organization_id) WHERE deleted_at IS NULL;
CREATE TABLE subscription_stats (
  source_id uuid PRIMARY KEY REFERENCES subscription_sources(id) ON DELETE CASCADE,
  upload bigint, download bigint, total bigint, expire_at timestamptz, updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE source_nodes (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), source_id uuid NOT NULL REFERENCES subscription_sources(id) ON DELETE CASCADE,
  name text NOT NULL, protocol text NOT NULL, fingerprint bytea NOT NULL, payload_ciphertext bytea NOT NULL, payload_nonce bytea NOT NULL,
  position integer NOT NULL DEFAULT 0, source_version bigint NOT NULL, updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(source_id, fingerprint)
);
CREATE TABLE user_source_assignments (
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE, source_id uuid NOT NULL REFERENCES subscription_sources(id) ON DELETE CASCADE,
  assigned_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(user_id, source_id)
);

CREATE TABLE rule_templates (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), organization_id uuid NOT NULL REFERENCES organizations(id), name text NOT NULL,
  description text NOT NULL DEFAULT '', node_filter jsonb NOT NULL DEFAULT '[]', node_transform jsonb NOT NULL DEFAULT '[]',
  rule_payload jsonb NOT NULL DEFAULT '{}', priority integer NOT NULL DEFAULT 0, enabled boolean NOT NULL DEFAULT true,
  schema_version integer NOT NULL DEFAULT 1, revision bigint NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE converter_providers (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), organization_id uuid NOT NULL REFERENCES organizations(id), owner_user_id uuid REFERENCES users(id),
  name text NOT NULL, type provider_type NOT NULL, endpoint text NOT NULL, api_key_ciphertext bytea, api_key_nonce bytea,
  status provider_status NOT NULL DEFAULT 'unknown', privacy_level privacy_level NOT NULL DEFAULT 'trusted',
  visibility provider_visibility NOT NULL DEFAULT 'organization', capabilities jsonb NOT NULL DEFAULT '{}', timeout_seconds integer NOT NULL DEFAULT 30,
  revision bigint NOT NULL DEFAULT 1, enabled boolean NOT NULL DEFAULT true, last_tested_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE converter_profiles (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), organization_id uuid NOT NULL REFERENCES organizations(id), name text NOT NULL,
  provider_id uuid NOT NULL REFERENCES converter_providers(id), rule_template_id uuid NOT NULL REFERENCES rule_templates(id),
  target_format text NOT NULL, parameters jsonb NOT NULL DEFAULT '{}', short_link_enabled boolean NOT NULL DEFAULT false,
  enabled boolean NOT NULL DEFAULT true, revision bigint NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE user_profile_assignments (
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE, profile_id uuid NOT NULL REFERENCES converter_profiles(id) ON DELETE CASCADE,
  assigned_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(user_id, profile_id)
);
CREATE TABLE tokens (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  profile_id uuid NOT NULL REFERENCES converter_profiles(id) ON DELETE CASCADE, token_hash bytea NOT NULL UNIQUE,
  token_ciphertext bytea NOT NULL, token_nonce bytea NOT NULL, token_prefix text NOT NULL,
  enabled boolean NOT NULL DEFAULT true, version bigint NOT NULL DEFAULT 1, last_used_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(), rotated_at timestamptz,
  UNIQUE(user_id, profile_id)
);
CREATE TABLE conversion_cache (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), token_id uuid NOT NULL REFERENCES tokens(id) ON DELETE CASCADE,
  profile_id uuid NOT NULL REFERENCES converter_profiles(id) ON DELETE CASCADE, provider_id uuid NOT NULL REFERENCES converter_providers(id),
  cache_key bytea NOT NULL, metadata jsonb NOT NULL DEFAULT '{}', blob_ciphertext bytea NOT NULL, blob_nonce bytea NOT NULL,
  content_type text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), fresh_until timestamptz NOT NULL, stale_until timestamptz NOT NULL,
  UNIQUE(token_id, cache_key)
);
CREATE INDEX conversion_cache_lookup_idx ON conversion_cache(token_id, cache_key, stale_until DESC);

CREATE TABLE converter_tickets (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), ticket_hash bytea NOT NULL UNIQUE, provider_id uuid NOT NULL REFERENCES converter_providers(id),
  nodes_ciphertext bytea NOT NULL, nodes_nonce bytea NOT NULL, rules_ciphertext bytea NOT NULL, rules_nonce bytea NOT NULL,
  max_uses integer NOT NULL DEFAULT 2, used_count integer NOT NULL DEFAULT 0, expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE shortlink_providers (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), organization_id uuid NOT NULL REFERENCES organizations(id), name text NOT NULL,
  endpoint text NOT NULL, api_key_ciphertext bytea NOT NULL, api_key_nonce bytea NOT NULL,
  status provider_status NOT NULL DEFAULT 'unknown', enabled boolean NOT NULL DEFAULT true, last_tested_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE subscription_short_links (
  subscription_id uuid PRIMARY KEY REFERENCES tokens(id) ON DELETE CASCADE,
  provider_id uuid NOT NULL REFERENCES shortlink_providers(id), shlink_url text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash bytea NOT NULL UNIQUE, csrf_hash bytea NOT NULL, expires_at timestamptz NOT NULL,
  last_seen_at timestamptz NOT NULL DEFAULT now(), created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE sync_jobs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), source_id uuid NOT NULL REFERENCES subscription_sources(id), requested_by uuid REFERENCES users(id),
  origin text NOT NULL, status job_status NOT NULL DEFAULT 'pending', attempts integer NOT NULL DEFAULT 0, run_after timestamptz NOT NULL DEFAULT now(),
  lease_until timestamptz, error_message text, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX sync_jobs_one_active_idx ON sync_jobs(source_id) WHERE status IN ('pending', 'running');
CREATE TABLE sync_logs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), job_id uuid REFERENCES sync_jobs(id), source_id uuid NOT NULL REFERENCES subscription_sources(id),
  status job_status NOT NULL, http_status integer, duration_ms integer, error_code text, error_message text,
  node_count integer, occurred_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE refresh_logs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES users(id), source_id uuid NOT NULL REFERENCES subscription_sources(id),
  job_id uuid REFERENCES sync_jobs(id), status text NOT NULL, ip inet, requested_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE audit_logs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), organization_id uuid REFERENCES organizations(id), actor_id uuid REFERENCES users(id),
  action text NOT NULL, resource_type text NOT NULL, resource_id uuid, metadata jsonb NOT NULL DEFAULT '{}', ip inet,
  occurred_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO permissions(code, description) VALUES
 ('subscription_view','View assigned subscriptions'), ('subscription_manage','Manage subscription sources'),
 ('user_manage','Manage users'), ('sync_execute','Request subscription synchronization'), ('log_view','View logs'),
 ('rule_manage','Manage rule templates'), ('profile_manage','Manage converter profiles'),
 ('provider_manage','Manage converter providers'), ('integration_manage','Manage external integrations');
INSERT INTO role_permissions(role, permission_code) SELECT 'super_admin', code FROM permissions;
INSERT INTO role_permissions(role, permission_code) SELECT 'admin', code FROM permissions;
INSERT INTO role_permissions(role, permission_code) VALUES
 ('member','subscription_view'), ('member','sync_execute');

-- +goose Down
DROP TABLE IF EXISTS audit_logs, refresh_logs, sync_logs, sync_jobs, sessions, subscription_short_links,
 shortlink_providers, converter_tickets, conversion_cache, tokens, user_profile_assignments, converter_profiles,
 converter_providers, rule_templates, user_source_assignments, source_nodes, subscription_stats, subscription_sources,
 role_permissions, permissions, organization_quotas, organization_members, organizations, plans, users CASCADE;
DROP TYPE IF EXISTS job_status, privacy_level, provider_visibility, provider_status, provider_type, user_status, user_role;
