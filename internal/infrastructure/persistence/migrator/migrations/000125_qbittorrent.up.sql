-- qBittorrent integration (docs/TORRENTS.md): the integration settings (one row), the
-- torrents known to GoonHub (kept when removed from qBittorrent, with their archived .torrent)
-- and their files (linked to scenes by the link feature).

CREATE TABLE qbittorrent_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    base_url TEXT NOT NULL DEFAULT '',
    username TEXT NOT NULL DEFAULT '',
    -- WebUI password: write-only through the API, never returned nor logged
    -- (GOONHUB_QBITTORRENT_PASSWORD overrides it)
    password TEXT NOT NULL DEFAULT '',
    poll_interval_ms INTEGER NOT NULL DEFAULT 2000,
    default_category TEXT NOT NULL DEFAULT 'goonhub',
    default_storage_path_id INTEGER REFERENCES storage_paths(id) ON DELETE SET NULL,
    -- [{"qbit_path": "/downloads2", "storage_path_id": 3}]: longest prefix wins
    path_mappings JSONB NOT NULL DEFAULT '[]'::jsonb,
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_qbittorrent_settings_singleton CHECK (id = 1),
    CONSTRAINT chk_qbittorrent_settings_poll CHECK (poll_interval_ms BETWEEN 500 AND 60000),
    CONSTRAINT chk_qbittorrent_settings_mappings CHECK (jsonb_typeof(path_mappings) = 'array')
);

INSERT INTO qbittorrent_settings (id) VALUES (1);

CREATE TABLE torrents (
    id BIGSERIAL PRIMARY KEY,
    -- qBittorrent id: the v1 info hash, or the v2 info hash truncated to 40 hex digits
    torrent_id VARCHAR(40) NOT NULL,
    info_hash_v1 VARCHAR(40) NOT NULL DEFAULT '',
    info_hash_v2 VARCHAR(64) NOT NULL DEFAULT '',
    name TEXT NOT NULL DEFAULT '',
    -- archived .torrent (NULL until known for a magnet); contains the tracker passkeys
    metainfo BYTEA,
    comment TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL DEFAULT '',
    creation_date TIMESTAMPTZ,
    is_private BOOLEAN NOT NULL DEFAULT FALSE,
    piece_length BIGINT NOT NULL DEFAULT 0,
    total_size BIGINT NOT NULL DEFAULT 0,
    file_count INTEGER NOT NULL DEFAULT 0,
    -- host of the main tracker, without scheme, port nor passkey
    tracker_host TEXT NOT NULL DEFAULT '',
    category TEXT NOT NULL DEFAULT '',
    tags TEXT[] NOT NULL DEFAULT '{}',
    -- qBittorrent side save path, and the storage path it maps to
    save_path TEXT NOT NULL DEFAULT '',
    storage_path_id INTEGER REFERENCES storage_paths(id) ON DELETE SET NULL,
    state VARCHAR(32) NOT NULL DEFAULT '',
    progress DOUBLE PRECISION NOT NULL DEFAULT 0,
    ratio DOUBLE PRECISION NOT NULL DEFAULT 0,
    uploaded BIGINT NOT NULL DEFAULT 0,
    downloaded BIGINT NOT NULL DEFAULT 0,
    seeding_time BIGINT NOT NULL DEFAULT 0,
    completed_at TIMESTAMPTZ,
    added_at TIMESTAMPTZ,
    added_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    last_synced_at TIMESTAMPTZ,
    -- set when the torrent disappeared from qBittorrent (row and archive kept); cleared if it
    -- comes back
    removed_from_client_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_torrents_torrent_id UNIQUE (torrent_id),
    CONSTRAINT chk_torrents_progress CHECK (progress >= 0 AND progress <= 1)
);

CREATE INDEX idx_torrents_info_hash_v1 ON torrents (info_hash_v1) WHERE info_hash_v1 <> '';
CREATE INDEX idx_torrents_info_hash_v2 ON torrents (info_hash_v2) WHERE info_hash_v2 <> '';
CREATE INDEX idx_torrents_storage_path_id ON torrents (storage_path_id);
CREATE INDEX idx_torrents_present ON torrents (id) WHERE removed_from_client_at IS NULL;

CREATE TABLE torrent_files (
    id BIGSERIAL PRIMARY KEY,
    torrent_id BIGINT NOT NULL REFERENCES torrents(id) ON DELETE CASCADE,
    -- qBittorrent file index (padding files excluded)
    file_index INTEGER NOT NULL,
    -- path relative to the save path, "/" separated, as qBittorrent names it
    path TEXT NOT NULL,
    size BIGINT NOT NULL DEFAULT 0,
    -- offset in the v1 piece space (padding accounted for)
    "offset" BIGINT NOT NULL DEFAULT 0,
    first_piece INTEGER NOT NULL DEFAULT 0,
    last_piece INTEGER NOT NULL DEFAULT 0,
    -- BEP 52 pieces root (hex), v2 and hybrid torrents
    pieces_root VARCHAR(64),
    priority SMALLINT NOT NULL DEFAULT 1,
    progress DOUBLE PRECISION NOT NULL DEFAULT 0,
    scene_id BIGINT REFERENCES scenes(id) ON DELETE SET NULL,
    link_method VARCHAR(16),
    linked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_torrent_files_torrent_index UNIQUE (torrent_id, file_index),
    CONSTRAINT chk_torrent_files_link_method CHECK (
        link_method IS NULL OR link_method IN ('path', 'pieces', 'pieces_root', 'oshash', 'manual')
    ),
    CONSTRAINT chk_torrent_files_progress CHECK (progress >= 0 AND progress <= 1)
);

CREATE INDEX idx_torrent_files_scene_id ON torrent_files (scene_id) WHERE scene_id IS NOT NULL;
CREATE INDEX idx_torrent_files_size ON torrent_files (size);
