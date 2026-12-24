-- Smart playlists (docs/SMART_PLAYLISTS.md): a playlist of kind 'smart' holds rules instead of
-- items: the filters of a saved search (same JSON as saved_searches.filters, sort included), an
-- optional item limit and the seed of the random sort. Its scenes are resolved when read, for
-- the viewer.
ALTER TABLE playlists DROP CONSTRAINT IF EXISTS chk_playlists_kind;
ALTER TABLE playlists
    ADD CONSTRAINT chk_playlists_kind CHECK (kind IN ('scenes', 'markers', 'smart'));

ALTER TABLE playlists
    ADD COLUMN smart_filters JSONB,
    ADD COLUMN smart_limit INT,
    ADD COLUMN smart_seed BIGINT NOT NULL DEFAULT 0;

-- A smart playlist has rules, the others none; a limit is positive
ALTER TABLE playlists
    ADD CONSTRAINT chk_playlists_smart_filters CHECK ((kind = 'smart') = (smart_filters IS NOT NULL));
ALTER TABLE playlists
    ADD CONSTRAINT chk_playlists_smart_limit CHECK (smart_limit IS NULL OR smart_limit > 0);
