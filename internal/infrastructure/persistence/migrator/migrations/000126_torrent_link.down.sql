DROP TABLE IF EXISTS torrent_deselect_queue;
DROP TABLE IF EXISTS torrent_link_settings;
DROP INDEX IF EXISTS idx_scene_copies_oshash;
DROP INDEX IF EXISTS idx_scene_copies_size;
DROP INDEX IF EXISTS idx_scenes_file_hash;
DROP INDEX IF EXISTS idx_torrent_files_unlinked;
DROP INDEX IF EXISTS idx_torrent_files_linked_path;
ALTER TABLE torrent_files
    DROP CONSTRAINT IF EXISTS chk_torrent_files_link_level,
    DROP COLUMN IF EXISTS link_checked_at,
    DROP COLUMN IF EXISTS linked_path,
    DROP COLUMN IF EXISTS link_level;
