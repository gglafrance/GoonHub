-- Link feature of the qBittorrent integration (docs/TORRENTS.md, "Linking, adoption and
-- import"): how far a torrent file <-> scene link was verified, the library file it points at,
-- the settings of the feature (auto link, auto import, metadata inheritance, deletion sync) and
-- the queue of file deselections to send to qBittorrent (retried while it is unreachable).

-- link_level: piece verification reached for the link (sampled: a few pieces, full: every
-- piece lying in the file or the whole v2 merkle root); NULL = not piece-verified.
-- linked_path: GoonHub path of the library file the link points at (the scene's file or one
-- of its copies), kept so that a deleted file finds its torrent files after the scene is gone.
-- link_checked_at: last deep automatic match (oshash, pieces) that found nothing (the backfill
-- skips these files unless asked to recheck them).
ALTER TABLE torrent_files
    ADD COLUMN link_level VARCHAR(16),
    ADD COLUMN linked_path TEXT,
    ADD COLUMN link_checked_at TIMESTAMPTZ,
    ADD CONSTRAINT chk_torrent_files_link_level CHECK (link_level IS NULL OR link_level IN ('sampled', 'full'));

CREATE INDEX idx_torrent_files_linked_path ON torrent_files (linked_path) WHERE linked_path IS NOT NULL;
CREATE INDEX idx_torrent_files_unlinked ON torrent_files (torrent_id) WHERE scene_id IS NULL;

-- Matching library files by size (pieces) and oshash
CREATE INDEX IF NOT EXISTS idx_scenes_file_hash ON scenes (file_hash) WHERE file_hash <> '';
CREATE INDEX IF NOT EXISTS idx_scene_copies_size ON scene_copies (size);
CREATE INDEX IF NOT EXISTS idx_scene_copies_oshash ON scene_copies (oshash);

CREATE TABLE torrent_link_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1,
    -- link the files of new and changed torrents during the sync
    auto_link BOOLEAN NOT NULL DEFAULT TRUE,
    -- import completed torrent files into the library, and which extensions count
    auto_import BOOLEAN NOT NULL DEFAULT TRUE,
    import_extensions TEXT[] NOT NULL DEFAULT '{.mp4,.mkv,.avi,.mov,.webm,.wmv,.m4v}',
    -- metadata inherited by the scenes imported from a torrent (TorrentInheritanceRules)
    inheritance JSONB NOT NULL DEFAULT '{"category_as_tag": false, "tags_as_tags": false, "tag_prefix": "", "tracker_rules": [], "comment_as_source_url": true, "torrent_name": "title"}'::jsonb,
    -- what a deleted scene file does to its torrent file: off, deselect, deselect_stop
    deletion_sync VARCHAR(16) NOT NULL DEFAULT 'deselect',
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_torrent_link_settings_singleton CHECK (id = 1),
    CONSTRAINT chk_torrent_link_settings_deletion CHECK (deletion_sync IN ('off', 'deselect', 'deselect_stop')),
    CONSTRAINT chk_torrent_link_settings_inheritance CHECK (jsonb_typeof(inheritance) = 'object')
);

INSERT INTO torrent_link_settings (id) VALUES (1);

-- Files to deselect (priority 0) in qBittorrent because GoonHub trashed or deleted the
-- library file they are linked to. Processed by the link worker, retried with a backoff while
-- qBittorrent is unreachable. Nothing is ever deleted in qBittorrent.
CREATE TABLE torrent_deselect_queue (
    id BIGSERIAL PRIMARY KEY,
    -- qBittorrent id of the torrent and file index
    torrent_id VARCHAR(40) NOT NULL,
    file_index INTEGER NOT NULL,
    -- informative (the scene may be gone): no foreign key
    scene_id BIGINT,
    reason VARCHAR(16) NOT NULL,
    stop_when_empty BOOLEAN NOT NULL DEFAULT FALSE,
    attempts INTEGER NOT NULL DEFAULT 0,
    last_error TEXT NOT NULL DEFAULT '',
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_torrent_deselect_queue UNIQUE (torrent_id, file_index)
);

CREATE INDEX idx_torrent_deselect_queue_due ON torrent_deselect_queue (next_attempt_at);
