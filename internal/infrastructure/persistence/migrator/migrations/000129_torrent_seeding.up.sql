-- Seeding policies, tracker statistics history and RSS follows of the qBittorrent integration
-- (docs/TORRENTS.md, "Seeding policies, trackers and RSS").

-- Rotation settings (one row): off by default.
CREATE TABLE torrent_seeding_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    -- how often the rotation runs
    interval_seconds INTEGER NOT NULL DEFAULT 300,
    -- global cap of seeding torrents (every running complete torrent counts, managed or not)
    max_active INTEGER NOT NULL DEFAULT 180,
    -- a torrent the rotation started stays at least this long before being rotated out
    min_active_minutes INTEGER NOT NULL DEFAULT 60,
    -- starts (and stops) per run at most
    max_changes_per_run INTEGER NOT NULL DEFAULT 50,
    -- qBittorrent tag of the torrents the rotation manages
    managed_tag TEXT NOT NULL DEFAULT 'goonhub:seeding',
    -- how often the tracker messages of the running torrents are read
    tracker_check_minutes INTEGER NOT NULL DEFAULT 15,
    snapshot_retention_days INTEGER NOT NULL DEFAULT 365,
    log_retention_days INTEGER NOT NULL DEFAULT 30,
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_torrent_seeding_settings_singleton CHECK (id = 1),
    CONSTRAINT chk_torrent_seeding_settings_interval CHECK (interval_seconds BETWEEN 30 AND 86400),
    CONSTRAINT chk_torrent_seeding_settings_max_active CHECK (max_active BETWEEN 0 AND 100000),
    CONSTRAINT chk_torrent_seeding_settings_changes CHECK (max_changes_per_run BETWEEN 1 AND 5000),
    CONSTRAINT chk_torrent_seeding_settings_tag CHECK (managed_tag <> '' AND position(',' IN managed_tag) = 0),
    CONSTRAINT chk_torrent_seeding_settings_retention CHECK (
        snapshot_retention_days BETWEEN 1 AND 3650 AND log_retention_days BETWEEN 1 AND 3650
    )
);

INSERT INTO torrent_seeding_settings (id) VALUES (1);

-- One policy per tracker host; tracker_host '' is the default policy (cannot be deleted).
CREATE TABLE torrent_seeding_policies (
    id BIGSERIAL PRIMARY KEY,
    tracker_host TEXT NOT NULL,
    -- false: the rotation never starts nor stops the torrents of this tracker
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    -- hit-and-run rule: seeding time required on the tracker
    min_seeding_minutes INTEGER NOT NULL DEFAULT 4320,
    -- ratio to reach (0: none)
    target_ratio DOUBLE PRECISION NOT NULL DEFAULT 1,
    -- stop seeding past this seeding time once the minimum and the ratio are met (NULL: never)
    max_seeding_minutes INTEGER,
    -- per tracker cap of seeding torrents (0: only the global cap)
    max_active INTEGER NOT NULL DEFAULT 0,
    -- keep seeding torrents that met their targets when slots are free
    seed_satisfied BOOLEAN NOT NULL DEFAULT TRUE,
    -- rotate out managed torrents without upload for this long (0: never); never before the
    -- minimum seeding time is met
    idle_minutes INTEGER NOT NULL DEFAULT 360,
    -- a torrent rotated out is not started again before this delay
    cooldown_minutes INTEGER NOT NULL DEFAULT 1440,
    -- ordered criteria inside a priority group (core.SeedCriteria)
    priority_order TEXT[] NOT NULL DEFAULT '{hnr,ratio,leechers,oldest}',
    exclude_categories TEXT[] NOT NULL DEFAULT '{}',
    exclude_tags TEXT[] NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_torrent_seeding_policies_host UNIQUE (tracker_host),
    CONSTRAINT chk_torrent_seeding_policies_values CHECK (
        min_seeding_minutes >= 0 AND target_ratio >= 0 AND max_active >= 0 AND idle_minutes >= 0
        AND cooldown_minutes >= 0 AND (max_seeding_minutes IS NULL OR max_seeding_minutes >= min_seeding_minutes)
    )
);

INSERT INTO torrent_seeding_policies (tracker_host) VALUES ('');

-- Rotation state of a torrent: user toggles, manual overrides, last action of the rotation.
CREATE TABLE torrent_seeding_states (
    torrent_id BIGINT PRIMARY KEY REFERENCES torrents(id) ON DELETE CASCADE,
    -- always seed / never touched by the rotation
    pinned BOOLEAN NOT NULL DEFAULT FALSE,
    excluded BOOLEAN NOT NULL DEFAULT FALSE,
    -- the user stopped ('stopped') or started ('started') a managed torrent by hand: the
    -- rotation leaves it alone until the user re-enables it
    override VARCHAR(16) NOT NULL DEFAULT '',
    override_at TIMESTAMPTZ,
    -- last action of the rotation ('start', 'stop') and when
    last_action VARCHAR(16) NOT NULL DEFAULT '',
    last_action_at TIMESTAMPTZ,
    -- when the rotation last rotated it out (cooldown)
    rotated_out_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_torrent_seeding_states_override CHECK (override IN ('', 'stopped', 'started')),
    CONSTRAINT chk_torrent_seeding_states_action CHECK (last_action IN ('', 'start', 'stop'))
);

-- Activity log of the rotation (bounded: log_retention_days and 20000 rows).
CREATE TABLE torrent_seeding_log (
    id BIGSERIAL PRIMARY KEY,
    torrent_id BIGINT REFERENCES torrents(id) ON DELETE SET NULL,
    torrent_name TEXT NOT NULL DEFAULT '',
    tracker_host TEXT NOT NULL DEFAULT '',
    -- start, stop, override, error
    action VARCHAR(16) NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    -- user who asked for the run (NULL: the scheduled rotation)
    user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_torrent_seeding_log_created ON torrent_seeding_log (created_at DESC);
CREATE INDEX idx_torrent_seeding_log_torrent ON torrent_seeding_log (torrent_id, created_at DESC) WHERE torrent_id IS NOT NULL;

-- Daily statistics per tracker host (the row of the day is rewritten during the day).
CREATE TABLE torrent_tracker_snapshots (
    day DATE NOT NULL,
    tracker_host TEXT NOT NULL,
    torrents INTEGER NOT NULL DEFAULT 0,
    total_size BIGINT NOT NULL DEFAULT 0,
    uploaded BIGINT NOT NULL DEFAULT 0,
    downloaded BIGINT NOT NULL DEFAULT 0,
    seeding INTEGER NOT NULL DEFAULT 0,
    seeding_time BIGINT NOT NULL DEFAULT 0,
    hnr_risk INTEGER NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (day, tracker_host)
);

-- "Follow a performer": an RSS auto-download rule of qBittorrent kept in sync with an actor's
-- name and aliases.
CREATE TABLE torrent_rss_follows (
    id BIGSERIAL PRIMARY KEY,
    actor_id BIGINT NOT NULL REFERENCES actors(id) ON DELETE CASCADE,
    -- name of the qBittorrent rule (stable when the actor is renamed)
    rule_name TEXT NOT NULL,
    -- names the rule was last built from (actor name and aliases)
    synced_names TEXT[] NOT NULL DEFAULT '{}',
    synced_at TIMESTAMPTZ,
    -- last sync problem ('' when fine), e.g. the rule was removed in qBittorrent
    sync_error TEXT NOT NULL DEFAULT '',
    created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_torrent_rss_follows_actor UNIQUE (actor_id),
    CONSTRAINT uq_torrent_rss_follows_rule UNIQUE (rule_name)
);
