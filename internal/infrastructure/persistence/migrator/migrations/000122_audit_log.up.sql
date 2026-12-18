-- Audit log (docs/AUDIT_LOG.md): who did what. Rows are written by the audit service in
-- batches (API middleware, login, background workers) and purged after audit.retention_days.
-- Details never hold secrets (passwords, tokens, webhook URLs, API keys).
CREATE TABLE audit_log (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- NULL for the system (background workers) and for failed sign-ins
    actor_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    -- Snapshot of the username (kept when the account is deleted or renamed)
    actor_username VARCHAR(100) NOT NULL DEFAULT '',
    actor_kind VARCHAR(16) NOT NULL DEFAULT 'user',
    action VARCHAR(100) NOT NULL,
    category VARCHAR(50) NOT NULL,
    severity VARCHAR(16) NOT NULL DEFAULT 'info',
    status VARCHAR(16) NOT NULL DEFAULT 'success',
    resource_type VARCHAR(50) NOT NULL DEFAULT '',
    resource_id VARCHAR(100) NOT NULL DEFAULT '',
    -- Snapshot of the resource's name or title when the action happened
    resource_label VARCHAR(255) NOT NULL DEFAULT '',
    summary VARCHAR(500) NOT NULL DEFAULT '',
    details JSONB NOT NULL DEFAULT '{}'::jsonb,
    http_method VARCHAR(10) NOT NULL DEFAULT '',
    http_route VARCHAR(255) NOT NULL DEFAULT '',
    http_status SMALLINT,
    ip VARCHAR(64) NOT NULL DEFAULT '',
    user_agent VARCHAR(512) NOT NULL DEFAULT '',
    request_id VARCHAR(64) NOT NULL DEFAULT '',
    CONSTRAINT chk_audit_log_actor_kind CHECK (actor_kind IN ('user', 'system', 'anonymous')),
    CONSTRAINT chk_audit_log_severity CHECK (severity IN ('info', 'notice', 'warning', 'critical')),
    CONSTRAINT chk_audit_log_status CHECK (status IN ('success', 'failure')),
    CONSTRAINT chk_audit_log_details CHECK (jsonb_typeof(details) = 'object')
);

-- Newest first (the default listing), the retention purge and the date range filter
CREATE INDEX idx_audit_log_created_at ON audit_log (created_at DESC, id DESC);
-- Filters: one user's actions, one action, one category, one resource, the failures
CREATE INDEX idx_audit_log_actor_created ON audit_log (actor_user_id, created_at DESC) WHERE actor_user_id IS NOT NULL;
CREATE INDEX idx_audit_log_action_created ON audit_log (action, created_at DESC);
CREATE INDEX idx_audit_log_category_created ON audit_log (category, created_at DESC);
CREATE INDEX idx_audit_log_resource ON audit_log (resource_type, resource_id, created_at DESC) WHERE resource_type <> '';
CREATE INDEX idx_audit_log_failures ON audit_log (created_at DESC) WHERE status = 'failure';
