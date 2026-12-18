-- The smart playlists go (their likes, progress, tags and shares with them)
DELETE FROM playlists WHERE kind = 'smart';

ALTER TABLE playlists DROP CONSTRAINT IF EXISTS chk_playlists_smart_limit;
ALTER TABLE playlists DROP CONSTRAINT IF EXISTS chk_playlists_smart_filters;
ALTER TABLE playlists
    DROP COLUMN IF EXISTS smart_seed,
    DROP COLUMN IF EXISTS smart_limit,
    DROP COLUMN IF EXISTS smart_filters;

ALTER TABLE playlists DROP CONSTRAINT IF EXISTS chk_playlists_kind;
ALTER TABLE playlists
    ADD CONSTRAINT chk_playlists_kind CHECK (kind IN ('scenes', 'markers'));
