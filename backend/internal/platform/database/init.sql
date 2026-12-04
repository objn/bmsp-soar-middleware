-- Create missing tables. Safe to run again without changing existing data.
CREATE TABLE IF NOT EXISTS bmsp_middleware_users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(254) NOT NULL UNIQUE CHECK (email = lower(email)),
    name VARCHAR(120) NOT NULL,
    password_hash TEXT NOT NULL,
    role VARCHAR(20) NOT NULL CHECK (role IN ('admin','developer','user','visitor')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS bmsp_middleware_sessions (
    token_hash CHAR(64) PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES bmsp_middleware_users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS bmsp_middleware_sessions_user_id_idx ON bmsp_middleware_sessions(user_id);
CREATE TABLE IF NOT EXISTS bmsp_middleware_webhook_endpoints (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(120) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    destination_url TEXT NOT NULL DEFAULT '',
    destination_method VARCHAR(10) NOT NULL DEFAULT 'POST',
    body_mode VARCHAR(20) NOT NULL DEFAULT 'original',
    body_template JSONB,
    conditions JSONB NOT NULL DEFAULT '[]'::jsonb,
    token_hash CHAR(64) NOT NULL UNIQUE,
    token_value VARCHAR(64),
    capture_only BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS bmsp_middleware_webhook_samples (
    endpoint_id UUID PRIMARY KEY REFERENCES bmsp_middleware_webhook_endpoints(id) ON DELETE CASCADE,
    request_method VARCHAR(10) NOT NULL,
    content_type TEXT NOT NULL DEFAULT '',
    body BYTEA NOT NULL CHECK (octet_length(body) <= 1048576),
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
-- Keep editor JSONC source separately so existing JSONB payloads need no ALTER.
CREATE TABLE IF NOT EXISTS bmsp_middleware_webhook_templates (
    endpoint_id UUID PRIMARY KEY REFERENCES bmsp_middleware_webhook_endpoints(id) ON DELETE CASCADE,
    source TEXT NOT NULL CHECK (octet_length(source) <= 32768)
);
CREATE TABLE IF NOT EXISTS bmsp_middleware_webhook_results (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    http_status INTEGER NOT NULL DEFAULT 0,
    details JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '24 hours')
);
CREATE INDEX IF NOT EXISTS bmsp_middleware_webhook_results_expiry_idx ON bmsp_middleware_webhook_results(expires_at);

-- Application-level token relations; intentionally no FK or cascading deletes.
CREATE TABLE IF NOT EXISTS bmsp_middleware_webhook_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token_key CHAR(64) NOT NULL,
    metadatas JSONB NOT NULL CHECK (jsonb_typeof(metadatas) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS bmsp_webhook_sessions_token_idx ON bmsp_middleware_webhook_sessions(token_key);
CREATE TABLE IF NOT EXISTS bmsp_middleware_session_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token_key CHAR(64) NOT NULL,
    name VARCHAR(120) NOT NULL,
    metadatas JSONB NOT NULL CHECK (jsonb_typeof(metadatas) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS bmsp_session_templates_token_idx ON bmsp_middleware_session_templates(token_key);
CREATE TABLE IF NOT EXISTS bmsp_middleware_sample_sessions (
    endpoint_id UUID PRIMARY KEY,
    session_id UUID NOT NULL,
    metadatas JSONB NOT NULL
);

-- Metadata templates are global; the legacy token_key column is retained for upgrades.
CREATE TABLE IF NOT EXISTS bmsp_middleware_endpoint_metadata (
 endpoint_id UUID PRIMARY KEY REFERENCES bmsp_middleware_webhook_endpoints(id) ON DELETE CASCADE,
 template_id UUID NOT NULL REFERENCES bmsp_middleware_session_templates(id) ON DELETE CASCADE
);

-- Existing sessions without a limits row retain unlimited use.
CREATE TABLE IF NOT EXISTS bmsp_middleware_session_limits (
 session_id UUID PRIMARY KEY REFERENCES bmsp_middleware_webhook_sessions(id) ON DELETE CASCADE,
 expiration_mode VARCHAR(20) NOT NULL DEFAULT 'unlimited' CHECK (expiration_mode IN ('unlimited','single_use','expires_at','max_uses')),
 expires_at TIMESTAMPTZ,
 max_uses BIGINT CHECK (max_uses BETWEEN 1 AND 1000000000),
 use_count BIGINT NOT NULL DEFAULT 0 CHECK (use_count >= 0),
 CHECK (
  (expiration_mode='unlimited' AND expires_at IS NULL AND max_uses IS NULL) OR
  (expiration_mode='single_use' AND expires_at IS NULL AND max_uses IS NOT NULL AND max_uses=1) OR
  (expiration_mode='expires_at' AND expires_at IS NOT NULL AND max_uses IS NULL) OR
  (expiration_mode='max_uses' AND expires_at IS NULL AND max_uses IS NOT NULL)
 )
);

CREATE TABLE IF NOT EXISTS bmsp_middleware_session_reservations (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 session_id UUID NOT NULL REFERENCES bmsp_middleware_webhook_sessions(id) ON DELETE CASCADE,
 expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS bmsp_session_reservations_session_idx ON bmsp_middleware_session_reservations(session_id,expires_at);

CREATE TABLE IF NOT EXISTS bmsp_middleware_endpoint_rules (
 endpoint_id UUID PRIMARY KEY REFERENCES bmsp_middleware_webhook_endpoints(id) ON DELETE CASCADE,
 rules JSONB NOT NULL CHECK (jsonb_typeof(rules)='object')
);
