-- Discord webhooks (docs/WEBHOOKS.md): channels notified of a chosen set of events, and the
-- log of the last deliveries of each. The URL is a secret: never returned in full by the API
-- nor logged.
CREATE TABLE webhooks (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    kind VARCHAR(16) NOT NULL DEFAULT 'discord',
    url TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    -- Selected event types (webhook event catalog keys)
    events JSONB NOT NULL DEFAULT '[]'::jsonb,
    -- Per event type: {"only_failures", "min_count", "min_severity", "actions", "categories", "types"}
    filters JSONB NOT NULL DEFAULT '{}'::jsonb,
    -- Discord mention added to each message ("<@&role>", "<@user>", "@here", "@everyone")
    mention VARCHAR(100) NOT NULL DEFAULT '',
    username VARCHAR(80) NOT NULL DEFAULT '',
    avatar_url VARCHAR(500) NOT NULL DEFAULT '',
    -- Window of the digests (new scenes, failed jobs...), minutes
    digest_minutes INTEGER NOT NULL DEFAULT 10,
    created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- Set when the webhook was turned off automatically (Discord answered 404/401 repeatedly)
    disabled_reason VARCHAR(255) NOT NULL DEFAULT '',
    disabled_at TIMESTAMPTZ,
    consecutive_failures INTEGER NOT NULL DEFAULT 0,
    last_success_at TIMESTAMPTZ,
    last_failure_at TIMESTAMPTZ,
    CONSTRAINT chk_webhooks_kind CHECK (kind IN ('discord')),
    CONSTRAINT chk_webhooks_events CHECK (jsonb_typeof(events) = 'array'),
    CONSTRAINT chk_webhooks_filters CHECK (jsonb_typeof(filters) = 'object'),
    CONSTRAINT chk_webhooks_digest_minutes CHECK (digest_minutes BETWEEN 1 AND 1440)
);

CREATE TABLE webhook_deliveries (
    id BIGSERIAL PRIMARY KEY,
    webhook_id BIGINT NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
    event_type VARCHAR(100) NOT NULL,
    title VARCHAR(255) NOT NULL DEFAULT '',
    status VARCHAR(16) NOT NULL,
    http_status SMALLINT,
    attempts SMALLINT NOT NULL DEFAULT 1,
    error VARCHAR(500) NOT NULL DEFAULT '',
    duration_ms INTEGER NOT NULL DEFAULT 0,
    test BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_webhook_deliveries_status CHECK (status IN ('success', 'failed'))
);

-- The last deliveries of a webhook (and the pruning to the last N)
CREATE INDEX idx_webhook_deliveries_webhook ON webhook_deliveries (webhook_id, id DESC);
