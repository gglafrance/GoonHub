-- Torrent previews (docs/TORRENTS.md, "Previews"): the settings of the previews (one row),
-- the preview state of a torrent (images first session, what GoonHub changed and must
-- restore) and the video peeks (beginning and end of a video downloaded to extract frames).

CREATE TABLE torrent_preview_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1,
    -- bytes of the beginning of a video a peek downloads (MiB)
    peek_head_mib INTEGER NOT NULL DEFAULT 32,
    -- bytes of the end of a video a peek waits for (container index, MP4 moov), MiB; capped
    -- to what qBittorrent's first/last piece priority fetches first (1% of the file)
    peek_tail_mib INTEGER NOT NULL DEFAULT 8,
    peek_frames INTEGER NOT NULL DEFAULT 6,
    max_concurrent_peeks INTEGER NOT NULL DEFAULT 2,
    peek_timeout_minutes INTEGER NOT NULL DEFAULT 30,
    -- size of the thumbnail cache of the images (LRU, GoonHub data only)
    cache_max_mib INTEGER NOT NULL DEFAULT 2048,
    -- extensions treated as images (lower case, no dot)
    image_extensions TEXT[] NOT NULL DEFAULT '{jpg,jpeg,png,gif,webp,bmp,tif,tiff,avif,jfif,heic}',
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_torrent_preview_settings_singleton CHECK (id = 1),
    CONSTRAINT chk_torrent_preview_settings_head CHECK (peek_head_mib BETWEEN 1 AND 1024),
    CONSTRAINT chk_torrent_preview_settings_tail CHECK (peek_tail_mib BETWEEN 0 AND 256),
    CONSTRAINT chk_torrent_preview_settings_frames CHECK (peek_frames BETWEEN 1 AND 24),
    CONSTRAINT chk_torrent_preview_settings_concurrency CHECK (max_concurrent_peeks BETWEEN 1 AND 16),
    CONSTRAINT chk_torrent_preview_settings_timeout CHECK (peek_timeout_minutes BETWEEN 1 AND 1440),
    CONSTRAINT chk_torrent_preview_settings_cache CHECK (cache_max_mib BETWEEN 64 AND 1048576)
);

INSERT INTO torrent_preview_settings (id) VALUES (1);

-- One row per torrent with preview activity: the images first session and the torrent-wide
-- changes the previews made (started torrent, sequential and first/last piece toggles), undone
-- when the previews end.
CREATE TABLE torrent_preview_states (
    torrent_id BIGINT PRIMARY KEY REFERENCES torrents(id) ON DELETE CASCADE,
    images_active BOOLEAN NOT NULL DEFAULT FALSE,
    -- 'add' (images first chosen in the Add dialog) or 'fetch' (Fetch previews on a torrent)
    images_mode VARCHAR(8) NOT NULL DEFAULT '',
    images_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    images_started_at TIMESTAMPTZ,
    -- {"<file index>": priority}: priorities of the files the preview raised, restored by Done
    saved_priorities JSONB NOT NULL DEFAULT '{}'::jsonb,
    -- add mode: the file indexes ticked in the Add dialog, applied by Done
    wanted_indexes JSONB,
    -- the torrent was stopped and a preview started it: stopped again at the end when nothing
    -- else is wanted
    was_stopped BOOLEAN NOT NULL DEFAULT FALSE,
    -- sequential download and first/last piece priority before the peeks changed them (NULL =
    -- untouched): set back when no peek runs on the torrent
    sequential_before BOOLEAN,
    first_last_before BOOLEAN,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_torrent_preview_states_mode CHECK (images_mode IN ('', 'add', 'fetch')),
    CONSTRAINT chk_torrent_preview_states_saved CHECK (jsonb_typeof(saved_priorities) = 'object')
);

CREATE TABLE torrent_peeks (
    id BIGSERIAL PRIMARY KEY,
    torrent_id BIGINT NOT NULL REFERENCES torrents(id) ON DELETE CASCADE,
    file_index INTEGER NOT NULL,
    user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    -- queued, downloading, extracting, ready, failed
    status VARCHAR(16) NOT NULL DEFAULT 'queued',
    error TEXT NOT NULL DEFAULT '',
    -- priority of the file before the peek (set back once the pieces are there)
    original_priority SMALLINT NOT NULL DEFAULT 0,
    -- the priority was raised by the peek and not set back yet
    raised BOOLEAN NOT NULL DEFAULT FALSE,
    head_bytes BIGINT NOT NULL DEFAULT 0,
    tail_bytes BIGINT NOT NULL DEFAULT 0,
    frame_count INTEGER NOT NULL DEFAULT 0,
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_torrent_peeks_file UNIQUE (torrent_id, file_index),
    CONSTRAINT chk_torrent_peeks_status CHECK (status IN ('queued', 'downloading', 'extracting', 'ready', 'failed'))
);

CREATE INDEX idx_torrent_peeks_active ON torrent_peeks (created_at)
    WHERE status IN ('queued', 'downloading', 'extracting') OR raised;
