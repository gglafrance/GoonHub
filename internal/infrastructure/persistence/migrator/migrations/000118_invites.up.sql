-- Invitation links to create accounts (docs/INVITES.md). A user with invites:create generates
-- an invite: its code is random and only its SHA-256 is stored (the full link is shown once).
-- An invite gives a role (NULL once the role was deleted: the invite no longer works) and
-- optional permission overrides by name, has a number of uses (NULL = unlimited) and an expiry
-- (NULL = never). The CHECK on uses is the last guard against an over-use: redemptions lock the
-- invite row and increment uses in the same transaction as the account creation.
CREATE TABLE invites (
    id BIGSERIAL PRIMARY KEY,
    code_hash VARCHAR(64) NOT NULL,
    code_prefix VARCHAR(8) NOT NULL,
    created_by BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role VARCHAR(50) REFERENCES roles(name) ON UPDATE CASCADE ON DELETE SET NULL,
    permissions JSONB NOT NULL DEFAULT '[]',
    max_uses INTEGER,
    uses INTEGER NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ,
    note VARCHAR(200),
    username VARCHAR(64),
    auto_friend BOOLEAN NOT NULL DEFAULT TRUE,
    revoked_at TIMESTAMPTZ,
    revoked_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_invites_max_uses CHECK (max_uses IS NULL OR max_uses > 0),
    CONSTRAINT chk_invites_uses CHECK (uses >= 0 AND (max_uses IS NULL OR uses <= max_uses)),
    CONSTRAINT chk_invites_username_single_use CHECK (username IS NULL OR (max_uses IS NOT NULL AND max_uses = 1)),
    CONSTRAINT chk_invites_permissions CHECK (jsonb_typeof(permissions) = 'array')
);

CREATE UNIQUE INDEX idx_invites_code_hash ON invites (code_hash);
CREATE INDEX idx_invites_created_by ON invites (created_by, created_at DESC);
CREATE INDEX idx_invites_created_at ON invites (created_at DESC);

-- The account created through an invite (one row per account): which invite and who invited.
-- Deleting the invite keeps who invited; deleting the inviter keeps the invite link.
CREATE TABLE invite_redemptions (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    invite_id BIGINT REFERENCES invites(id) ON DELETE SET NULL,
    inviter_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_invite_redemptions_invite_id ON invite_redemptions (invite_id);
CREATE INDEX idx_invite_redemptions_inviter_id ON invite_redemptions (inviter_id);
