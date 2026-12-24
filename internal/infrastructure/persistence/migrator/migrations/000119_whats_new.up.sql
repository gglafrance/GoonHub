-- What's new (docs/WHATS_NEW.md). The changelog itself is embedded in the binary; the database
-- only keeps what each user has read, the announcements published by the users holding
-- announcements:publish, and whether the window opens on its own.

-- Items a user has read: a changelog entry id, or "announcement:<id>". An entry or an
-- announcement older than the account (or of a release marked history) never counts as unread,
-- so there is no row to create for new accounts nor, on the first deploy, for existing ones.
CREATE TABLE whats_new_reads (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    item_key VARCHAR(80) NOT NULL,
    read_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, item_key)
);

-- Announcements shown in the What's new window to every user (newest first)
CREATE TABLE announcements (
    id BIGSERIAL PRIMARY KEY,
    title VARCHAR(120) NOT NULL,
    body TEXT NOT NULL DEFAULT '',
    author_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_announcements_title CHECK (length(btrim(title)) > 0),
    CONSTRAINT chk_announcements_body CHECK (length(body) <= 5000)
);

CREATE INDEX idx_announcements_created_at ON announcements (created_at DESC);

-- Open the What's new window on its own after an update (off: only the unread dot)
ALTER TABLE user_settings
    ADD COLUMN whats_new_auto_open BOOLEAN NOT NULL DEFAULT true;
