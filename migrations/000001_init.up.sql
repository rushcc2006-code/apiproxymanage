-- API 代理 / 数据接口平台 — 初始核心表结构（PostgreSQL 16）
-- 金额统一采用最小货币单位（分，BIGINT），禁止浮点数；时间统一 TIMESTAMPTZ（存储 UTC，展示默认 Asia/Shanghai）

BEGIN;

CREATE TABLE IF NOT EXISTS users (
    id              BIGSERIAL PRIMARY KEY,
    email           TEXT NOT NULL UNIQUE,
    password_hash   TEXT NOT NULL,
    display_name    TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS workspaces (
    id                      BIGSERIAL PRIMARY KEY,
    name                    TEXT NOT NULL,
    workspace_type          TEXT NOT NULL DEFAULT 'personal' CHECK (workspace_type IN ('personal', 'team')),
    tier                    TEXT NOT NULL DEFAULT 'standard' CHECK (tier IN ('standard', 'enterprise')),
    tier_expires_at         TIMESTAMPTZ,
    discount_bps            INTEGER NOT NULL DEFAULT 10000 CHECK (discount_bps > 0 AND discount_bps <= 10000),
    ttl_override_seconds    INTEGER CHECK (ttl_override_seconds IS NULL OR ttl_override_seconds BETWEEN 30 AND 3600),
    -- 预留：大客户自动升级规则与二期客户自挂网关角色
    auto_upgrade_rule_id    BIGINT,
    provider_type           TEXT NOT NULL DEFAULT 'platform' CHECK (provider_type IN ('platform', 'customer')),
    status                  TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS memberships (
    id              BIGSERIAL PRIMARY KEY,
    workspace_id    BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id         BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role            TEXT NOT NULL CHECK (role IN ('owner', 'admin', 'developer', 'billing')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, user_id)
);

CREATE TABLE IF NOT EXISTS api_tokens (
    id              BIGSERIAL PRIMARY KEY,
    workspace_id    BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    created_by      BIGINT REFERENCES users(id),
    name            TEXT NOT NULL,
    remark          TEXT NOT NULL DEFAULT '',
    token_hash      TEXT NOT NULL UNIQUE,
    token_suffix    TEXT NOT NULL,
    disabled_groups TEXT[] NOT NULL DEFAULT '{}',
    expires_at      TIMESTAMPTZ,
    revoked_at      TIMESTAMPTZ,
    last_used_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_api_tokens_workspace ON api_tokens(workspace_id);

CREATE TABLE IF NOT EXISTS ip_pools (
    id              BIGSERIAL PRIMARY KEY,
    code            TEXT NOT NULL UNIQUE,
    name            TEXT NOT NULL,
    pool_type       TEXT NOT NULL CHECK (pool_type IN ('shared', 'enterprise_shared', 'dedicated')),
    region          TEXT NOT NULL DEFAULT 'cn-east',
    default_ttl_sec INTEGER NOT NULL DEFAULT 120 CHECK (default_ttl_sec BETWEEN 60 AND 300),
    enabled         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS workspace_dedicated_pools (
    workspace_id    BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    pool_id         BIGINT NOT NULL REFERENCES ip_pools(id) ON DELETE CASCADE,
    bound_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (workspace_id, pool_id)
);

CREATE TABLE IF NOT EXISTS ip_nodes (
    id              BIGSERIAL PRIMARY KEY,
    node_id         TEXT NOT NULL UNIQUE,
    pool_id         BIGINT NOT NULL REFERENCES ip_pools(id) ON DELETE RESTRICT,
    ip              INET NOT NULL,
    port            INTEGER NOT NULL DEFAULT 443 CHECK (port BETWEEN 1 AND 65535),
    region          TEXT NOT NULL DEFAULT 'cn-east',
    weight          INTEGER NOT NULL DEFAULT 100 CHECK (weight >= 0),
    health_status   TEXT NOT NULL DEFAULT 'unknown' CHECK (health_status IN ('healthy', 'unhealthy', 'draining', 'unknown')),
    cert_status     TEXT NOT NULL DEFAULT 'pending' CHECK (cert_status IN ('valid', 'expiring', 'invalid', 'pending')),
    cert_not_after  TIMESTAMPTZ,
    enabled         BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (ip, port)
);

CREATE INDEX IF NOT EXISTS idx_ip_nodes_pool_health ON ip_nodes(pool_id, enabled, health_status, cert_status);

CREATE TABLE IF NOT EXISTS api_definitions (
    id                      BIGSERIAL PRIMARY KEY,
    code                    TEXT NOT NULL UNIQUE,
    service_group           TEXT NOT NULL,
    version                 TEXT NOT NULL DEFAULT 'v1',
    http_method             TEXT NOT NULL CHECK (http_method IN ('GET', 'POST', 'PUT', 'DELETE')),
    path                    TEXT NOT NULL,
    status                  TEXT NOT NULL DEFAULT 'recommended' CHECK (status IN ('recommended', 'deprecated', 'maintenance', 'offline')),
    billing_mode            TEXT NOT NULL DEFAULT 'on_success' CHECK (billing_mode IN ('on_success', 'on_request')),
    list_price_standard     BIGINT NOT NULL CHECK (list_price_standard >= 0),
    list_price_enterprise   BIGINT NOT NULL CHECK (list_price_enterprise >= 0),
    provider_type           TEXT NOT NULL DEFAULT 'platform' CHECK (provider_type IN ('platform', 'customer')),
    provider_workspace_id   BIGINT REFERENCES workspaces(id),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (http_method, path, version)
);

CREATE TABLE IF NOT EXISTS api_channel_bindings (
    id                  BIGSERIAL PRIMARY KEY,
    api_id              BIGINT NOT NULL REFERENCES api_definitions(id) ON DELETE CASCADE,
    tier                TEXT NOT NULL CHECK (tier IN ('standard', 'enterprise')),
    channel_name        TEXT NOT NULL CHECK (channel_name IN ('standard', 'premium')),
    timeout_ms          INTEGER NOT NULL DEFAULT 5000,
    max_retries         INTEGER NOT NULL DEFAULT 1,
    qps_limit           INTEGER NOT NULL DEFAULT 20,
    fallback_enabled    BOOLEAN NOT NULL DEFAULT FALSE,
    upstream_pool_ref   TEXT NOT NULL,
    UNIQUE (api_id, tier)
);

CREATE TABLE IF NOT EXISTS wallets (
    workspace_id        BIGINT PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    currency            TEXT NOT NULL DEFAULT 'CNY',
    balance_fen         BIGINT NOT NULL DEFAULT 0,
    frozen_fen          BIGINT NOT NULL DEFAULT 0 CHECK (frozen_fen >= 0),
    alert_threshold_fen BIGINT NOT NULL DEFAULT 0,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS call_meters (
    id              BIGSERIAL PRIMARY KEY,
    request_id      TEXT NOT NULL UNIQUE,
    workspace_id    BIGINT NOT NULL REFERENCES workspaces(id),
    api_id          BIGINT NOT NULL REFERENCES api_definitions(id),
    tier            TEXT NOT NULL CHECK (tier IN ('standard', 'enterprise')),
    channel         TEXT NOT NULL CHECK (channel IN ('standard', 'premium')),
    node_ip         INET NOT NULL,
    billing_mode    TEXT NOT NULL CHECK (billing_mode IN ('on_success', 'on_request')),
    list_price_fen  BIGINT NOT NULL,
    discount_bps    INTEGER NOT NULL,
    amount_fen      BIGINT NOT NULL,
    charged         BOOLEAN NOT NULL,
    result_code     INTEGER NOT NULL,
    latency_ms      INTEGER NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_call_meters_ws_time ON call_meters(workspace_id, created_at DESC);

CREATE TABLE IF NOT EXISTS payment_orders (
    id                  BIGSERIAL PRIMARY KEY,
    order_no            TEXT NOT NULL UNIQUE,
    workspace_id        BIGINT NOT NULL REFERENCES workspaces(id),
    channel             TEXT NOT NULL CHECK (channel IN ('wechat', 'alipay', 'manual')),
    channel_trade_no    TEXT UNIQUE,
    amount_fen          BIGINT NOT NULL CHECK (amount_fen > 0),
    status              TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'paid', 'closed', 'refunded')),
    operator_id         BIGINT REFERENCES users(id),
    remark              TEXT NOT NULL DEFAULT '',
    paid_at             TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS invoice_profiles (
    id              BIGSERIAL PRIMARY KEY,
    workspace_id    BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    title_type      TEXT NOT NULL CHECK (title_type IN ('company', 'personal')),
    title_name      TEXT NOT NULL,
    tax_no          TEXT NOT NULL DEFAULT '',
    receive_email   TEXT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS invoice_requests (
    id              BIGSERIAL PRIMARY KEY,
    workspace_id    BIGINT NOT NULL REFERENCES workspaces(id),
    profile_id      BIGINT NOT NULL REFERENCES invoice_profiles(id),
    amount_fen      BIGINT NOT NULL CHECK (amount_fen > 0),
    source_type     TEXT NOT NULL CHECK (source_type IN ('payment_order', 'period_usage')),
    source_ref      TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'issued', 'rejected')),
    invoice_url     TEXT NOT NULL DEFAULT '',
    reject_reason   TEXT NOT NULL DEFAULT '',
    handled_by      BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS audit_logs (
    id              BIGSERIAL PRIMARY KEY,
    actor_id        BIGINT REFERENCES users(id),
    workspace_id    BIGINT REFERENCES workspaces(id),
    action          TEXT NOT NULL,
    target_type     TEXT NOT NULL,
    target_id       TEXT NOT NULL,
    before_json     JSONB,
    after_json      JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_audit_logs_time ON audit_logs(created_at DESC);

COMMIT;
