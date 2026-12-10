-- Saved searches of Torrents > Search (docs/TRACKER_INDEX.md, "Saved searches"): the query of
-- the search page (text, mode, filters, sort) under a name, per user; one may be the default
-- applied when the page opens without a query.
CREATE TABLE tracker_saved_searches (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    -- the URL query of the page: {key: value or [values]}
    params JSONB NOT NULL DEFAULT '{}',
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_tracker_saved_searches_name CHECK (name <> '' AND length(name) <= 100)
);

CREATE UNIQUE INDEX idx_tracker_saved_searches_name ON tracker_saved_searches (user_id, lower(name));
CREATE UNIQUE INDEX idx_tracker_saved_searches_default ON tracker_saved_searches (user_id) WHERE is_default;
