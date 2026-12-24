ALTER TABLE playlists DROP COLUMN IF EXISTS items_version;
DROP INDEX IF EXISTS idx_playlist_markers_added_by;
DROP INDEX IF EXISTS idx_playlist_scenes_added_by;
ALTER TABLE playlist_markers DROP COLUMN IF EXISTS added_by;
ALTER TABLE playlist_scenes DROP COLUMN IF EXISTS added_by;
DROP TABLE IF EXISTS playlist_collaborators;
