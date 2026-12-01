-- Active sessions (docs/SESSIONS.md): one row per issued session token. The token carries the
-- session's public_id (its "sid" claim); the tokens issued before this migration have no sid
-- and are adopted on their first request: a row is created from the token hash (token_hash,
-- legacy = true), so the devices already signed in appear in the list and can be signed out.
CREATE TABLE user_sessions (
    id BIGSERIAL PRIMARY KEY,
    -- public identifier: the sid claim of the token and the ID of the API
    public_id UUID NOT NULL,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    -- SHA-256 (hex) of the token, only for the adopted tokens issued before this migration
    token_hash VARCHAR(64),
    -- adopted token: created_at is the token's issue time, the client was first seen after
    -- the update
    legacy BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- last request seen (saved at most every auth.sessions.touch_interval)
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- expiry of the token
    expires_at TIMESTAMPTZ NOT NULL,
    -- client of the last saved request
    ip_address VARCHAR(64) NOT NULL DEFAULT '',
    user_agent VARCHAR(512) NOT NULL DEFAULT '',
    -- ISO country code from a trusted proxy header (auth.sessions.country_header), '' = unknown
    country VARCHAR(8) NOT NULL DEFAULT '',
    revoked_at TIMESTAMPTZ,
    -- logout, revoked, password_changed, password_reset, sign_out_everyone...
    revoked_reason VARCHAR(32) NOT NULL DEFAULT '',
    -- user who revoked it (the owner or an administrator), NULL when unknown or deleted
    revoked_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    CONSTRAINT uq_user_sessions_public_id UNIQUE (public_id),
    CONSTRAINT uq_user_sessions_token_hash UNIQUE (token_hash)
);

-- Active sessions of a user (Settings > Account > Sessions), most recent first
CREATE INDEX idx_user_sessions_user_active ON user_sessions (user_id, last_seen_at DESC) WHERE revoked_at IS NULL;
-- Every active session (admin list) and the cleanup of the expired ones
CREATE INDEX idx_user_sessions_expires_at ON user_sessions (expires_at);
-- Cleanup of the revoked sessions past the retention
CREATE INDEX idx_user_sessions_revoked_at ON user_sessions (revoked_at) WHERE revoked_at IS NOT NULL;
