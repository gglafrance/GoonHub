-- Wishlist of tracker torrents to download later (docs/TRACKER_INDEX.md, "Wishlist"): per user;
-- title, size and category are copied when the torrent is added so the list stays readable when
-- the torrent leaves the index or the tracker. status 'gone': the tracker no longer has it.
CREATE TABLE tracker_wishlist (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account_id BIGINT NOT NULL REFERENCES tracker_accounts(id) ON DELETE CASCADE,
    external_id TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    size_bytes BIGINT NOT NULL DEFAULT 0,
    category_name TEXT NOT NULL DEFAULT '',
    note TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'wanted',
    gone_at TIMESTAMPTZ,
    last_checked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_tracker_wishlist_torrent UNIQUE (user_id, account_id, external_id),
    CONSTRAINT chk_tracker_wishlist_status CHECK (status IN ('wanted', 'gone')),
    CONSTRAINT chk_tracker_wishlist_note CHECK (length(note) <= 500)
);

CREATE INDEX idx_tracker_wishlist_user ON tracker_wishlist (user_id, created_at DESC);
CREATE INDEX idx_tracker_wishlist_check ON tracker_wishlist (last_checked_at NULLS FIRST) WHERE status = 'wanted';
