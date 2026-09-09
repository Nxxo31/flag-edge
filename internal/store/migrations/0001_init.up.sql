-- flag-edge V4 schema migrations
-- Tablas: tenants, flags, audit_log
-- Run order: 0001_init.up.sql

-- Tenants: organizaciones aisladas
CREATE TABLE IF NOT EXISTS tenants (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    api_key     TEXT NOT NULL UNIQUE,
    created_at  DATETIME NOT NULL DEFAULT (datetime('now'))
);

-- Flags: feature flags con multi-tenancy
CREATE TABLE IF NOT EXISTS flags (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    tenant_id           TEXT NOT NULL,
    key                 TEXT NOT NULL,
    enabled             BOOLEAN NOT NULL DEFAULT 0,
    rollout_percentage  INTEGER NOT NULL DEFAULT 0,
    seg_rules           TEXT,        -- JSON
    seg_rules_match     TEXT NOT NULL DEFAULT 'any',
    salt                TEXT NOT NULL DEFAULT '',
    created_at          DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at          DATETIME NOT NULL DEFAULT (datetime('now')),
    deleted_at          DATETIME,
    UNIQUE(tenant_id, key),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id)
);

CREATE INDEX IF NOT EXISTS idx_flags_tenant ON flags(tenant_id);
CREATE INDEX IF NOT EXISTS idx_flags_tenant_key ON flags(tenant_id, key);

-- Audit log: toda mutación queda registrada
CREATE TABLE IF NOT EXISTS audit_log (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    tenant_id   TEXT NOT NULL,
    flag_key    TEXT NOT NULL,
    action      TEXT NOT NULL,  -- 'create', 'update', 'delete'
    user        TEXT NOT NULL,
    diff        TEXT,           -- JSON diff
    timestamp   DATETIME NOT NULL DEFAULT (datetime('now')),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id)
);

CREATE INDEX IF NOT EXISTS idx_audit_tenant ON audit_log(tenant_id);
CREATE INDEX IF NOT EXISTS idx_audit_flag ON audit_log(flag_key);
