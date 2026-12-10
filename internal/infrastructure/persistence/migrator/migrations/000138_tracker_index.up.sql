-- Tracker index (docs/TRACKER_INDEX.md): the user's accounts on private trackers, the proxies
-- their requests go through, a local index of their torrents (searched locally, or the tracker
-- is searched live when the index of an account is off) and the exclusion rules.

-- Outgoing proxies of the tracker requests. The password is write-only through the API.
CREATE TABLE tracker_proxies (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    -- socks5h: the proxy resolves the host names (no DNS request leaves without it)
    scheme TEXT NOT NULL DEFAULT 'socks5h',
    host TEXT NOT NULL,
    port INTEGER NOT NULL,
    username TEXT NOT NULL DEFAULT '',
    password TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_tracker_proxies_scheme CHECK (scheme IN ('socks5h', 'socks5', 'http', 'https')),
    CONSTRAINT chk_tracker_proxies_port CHECK (port BETWEEN 1 AND 65535),
    CONSTRAINT chk_tracker_proxies_name CHECK (name <> '')
);

CREATE UNIQUE INDEX idx_tracker_proxies_name ON tracker_proxies (lower(name));

-- One account per tracker (the driver id). Password and cookies are write-only through the API.
CREATE TABLE tracker_accounts (
    id BIGSERIAL PRIMARY KEY,
    tracker TEXT NOT NULL UNIQUE,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    auth_kind TEXT NOT NULL DEFAULT 'cookie',
    username TEXT NOT NULL DEFAULT '',
    password TEXT NOT NULL DEFAULT '',
    -- Cookie header of a signed-in browser (cookie accounts), or the session GoonHub got by
    -- signing in (credentials accounts)
    cookies TEXT NOT NULL DEFAULT '',
    user_agent TEXT NOT NULL DEFAULT '',
    -- NULL: direct connection. A proxy in use cannot be deleted (never a silent switch to direct)
    proxy_id BIGINT REFERENCES tracker_proxies(id) ON DELETE RESTRICT,
    -- false: nothing is stored, the search asks the tracker live
    index_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    -- pause between two background requests
    request_interval_ms INTEGER NOT NULL DEFAULT 3000,
    -- how often the newest torrents are read
    refresh_minutes INTEGER NOT NULL DEFAULT 30,
    -- details pages read in the background: off, new (torrents found by the refresh), all
    details_mode TEXT NOT NULL DEFAULT 'new',
    -- the whole list is read again after this many days (0: never) for the seeders and removals
    resync_days INTEGER NOT NULL DEFAULT 14,
    account_name TEXT NOT NULL DEFAULT '',
    -- '', ok, signed_out, error
    status TEXT NOT NULL DEFAULT '',
    last_error TEXT NOT NULL DEFAULT '',
    last_check_at TIMESTAMPTZ,
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_tracker_accounts_auth CHECK (auth_kind IN ('cookie', 'credentials')),
    CONSTRAINT chk_tracker_accounts_interval CHECK (request_interval_ms BETWEEN 1000 AND 600000),
    CONSTRAINT chk_tracker_accounts_refresh CHECK (refresh_minutes BETWEEN 5 AND 10080),
    CONSTRAINT chk_tracker_accounts_details CHECK (details_mode IN ('off', 'new', 'all')),
    CONSTRAINT chk_tracker_accounts_resync CHECK (resync_days BETWEEN 0 AND 365),
    CONSTRAINT chk_tracker_accounts_status CHECK (status IN ('', 'ok', 'signed_out', 'error'))
);

-- Progress of the crawl of an account.
CREATE TABLE tracker_crawl_states (
    account_id BIGINT PRIMARY KEY REFERENCES tracker_accounts(id) ON DELETE CASCADE,
    paused BOOLEAN NOT NULL DEFAULT FALSE,
    -- full read of the list (resumable): cursor of the next page
    backfill_cursor TEXT NOT NULL DEFAULT '',
    backfill_done BOOLEAN NOT NULL DEFAULT FALSE,
    backfill_pages INTEGER NOT NULL DEFAULT 0,
    backfill_started_at TIMESTAMPTZ,
    backfill_finished_at TIMESTAMPTZ,
    -- number of torrents the tracker says it has
    remote_total INTEGER NOT NULL DEFAULT 0,
    last_refresh_at TIMESTAMPTZ,
    last_refresh_new INTEGER NOT NULL DEFAULT 0,
    last_error TEXT NOT NULL DEFAULT '',
    last_error_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- The indexed torrents. search_tsv and meta_text are written by the trigger below.
CREATE TABLE tracker_torrents (
    id BIGSERIAL PRIMARY KEY,
    account_id BIGINT NOT NULL REFERENCES tracker_accounts(id) ON DELETE CASCADE,
    external_id TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    category TEXT NOT NULL DEFAULT '',
    category_name TEXT NOT NULL DEFAULT '',
    subcategories TEXT[] NOT NULL DEFAULT '{}',
    -- lower case
    tags TEXT[] NOT NULL DEFAULT '{}',
    tags_known BOOLEAN NOT NULL DEFAULT FALSE,
    description TEXT NOT NULL DEFAULT '',
    size_bytes BIGINT NOT NULL DEFAULT 0,
    size_exact BOOLEAN NOT NULL DEFAULT FALSE,
    file_count INTEGER NOT NULL DEFAULT 0,
    seeders INTEGER NOT NULL DEFAULT 0,
    leechers INTEGER NOT NULL DEFAULT 0,
    snatched INTEGER NOT NULL DEFAULT 0,
    uploader TEXT NOT NULL DEFAULT '',
    added_at TIMESTAMPTZ,
    freeleech BOOLEAN NOT NULL DEFAULT FALSE,
    -- [{thumb, full}] (addresses on the tracker, shown through the image proxy)
    images JSONB NOT NULL DEFAULT '[]',
    -- tracker specific facts (studio, starring, resolution, info_url...)
    extra JSONB NOT NULL DEFAULT '{}',
    -- [{path, size}], NULL until read
    files JSONB,
    files_fetched_at TIMESTAMPTZ,
    -- the refresh found it: its details page is read first
    details_wanted BOOLEAN NOT NULL DEFAULT FALSE,
    details_fetched_at TIMESTAMPTZ,
    details_failed_at TIMESTAMPTZ,
    -- an index exclusion rule matches: kept as a tombstone (title, size) so that the crawl does
    -- not read it again, its content is emptied and it never shows in the search
    excluded BOOLEAN NOT NULL DEFAULT FALSE,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    meta_text TEXT NOT NULL DEFAULT '',
    search_tsv TSVECTOR,
    CONSTRAINT uq_tracker_torrents_external UNIQUE (account_id, external_id)
);

CREATE FUNCTION tracker_torrents_search_text() RETURNS trigger AS $$
DECLARE
    title_words TEXT := regexp_replace(lower(coalesce(NEW.title, '')), '[._\-\[\](){}|/+,:;!?"]+', ' ', 'g');
BEGIN
    NEW.meta_text := lower(concat_ws(' ', NEW.category_name, array_to_string(NEW.subcategories, ' '),
        array_to_string(NEW.tags, ' '), NEW.uploader, NEW.extra ->> 'studio', NEW.extra ->> 'starring',
        NEW.extra ->> 'performers', NEW.extra ->> 'categories'));
    NEW.search_tsv :=
        setweight(to_tsvector('simple', title_words), 'A') ||
        setweight(to_tsvector('simple', regexp_replace(NEW.meta_text, '[._\-\[\](){}|/+,:;!?"]+', ' ', 'g')), 'B') ||
        setweight(to_tsvector('simple', left(lower(NEW.description), 4000)), 'C');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_tracker_torrents_search_text
    BEFORE INSERT OR UPDATE OF title, category_name, subcategories, tags, uploader, extra, description
    ON tracker_torrents FOR EACH ROW EXECUTE FUNCTION tracker_torrents_search_text();

CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX idx_tracker_torrents_tsv ON tracker_torrents USING GIN (search_tsv);
CREATE INDEX idx_tracker_torrents_title_trgm ON tracker_torrents USING GIN (lower(title) gin_trgm_ops);
CREATE INDEX idx_tracker_torrents_meta_trgm ON tracker_torrents USING GIN (meta_text gin_trgm_ops);
CREATE INDEX idx_tracker_torrents_tags ON tracker_torrents USING GIN (tags);
CREATE INDEX idx_tracker_torrents_added ON tracker_torrents (added_at DESC NULLS LAST, id DESC);
CREATE INDEX idx_tracker_torrents_account_added ON tracker_torrents (account_id, added_at DESC NULLS LAST);
CREATE INDEX idx_tracker_torrents_details_pending ON tracker_torrents (account_id, details_wanted DESC, added_at DESC)
    WHERE details_fetched_at IS NULL AND details_failed_at IS NULL AND NOT excluded;

-- Exclusion rules. scope 'search': hidden from the search (unless asked); 'index': never stored
-- (tombstone) and hidden. account_id NULL: every tracker.
CREATE TABLE tracker_exclusions (
    id BIGSERIAL PRIMARY KEY,
    account_id BIGINT REFERENCES tracker_accounts(id) ON DELETE CASCADE,
    field TEXT NOT NULL,
    value TEXT NOT NULL,
    scope TEXT NOT NULL DEFAULT 'search',
    created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_tracker_exclusions_field CHECK (field IN ('tag', 'category', 'keyword', 'uploader')),
    CONSTRAINT chk_tracker_exclusions_scope CHECK (scope IN ('search', 'index')),
    CONSTRAINT chk_tracker_exclusions_value CHECK (value <> '' AND value = lower(value))
);

CREATE UNIQUE INDEX idx_tracker_exclusions_rule ON tracker_exclusions (COALESCE(account_id, 0), field, value);

-- Permissions (docs/RBAC.md): the catalog in core/rbac_catalog.go inserts them at start; the
-- admin role has every permission.
