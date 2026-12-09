-- Trigram indexes for the "Exact text" mode of the scene search (docs/SEARCH.md): a literal,
-- case-insensitive substring searched with ILIKE '%text%' in the scene fields. pg_trgm GIN
-- indexes serve these patterns (3 characters or more) instead of a scan of every scene.
--
-- CREATE EXTENSION needs a role allowed to create it (a superuser, or the owner of the database
-- on PostgreSQL 13+ since pg_trgm is a trusted extension). When it is refused, the migration
-- does not fail: it skips the indexes with a NOTICE and the exact search still works, with a
-- sequential scan. Run "CREATE EXTENSION pg_trgm;" as a superuser and re-create the indexes
-- below by hand to get them later.
DO $$
BEGIN
    BEGIN
        CREATE EXTENSION IF NOT EXISTS pg_trgm;
    EXCEPTION WHEN OTHERS THEN
        RAISE NOTICE 'pg_trgm unavailable (%), exact text search runs without trigram indexes', SQLERRM;
        RETURN;
    END;

    -- Partial on the scenes the search shows, like the queries (data/scene_text_repository.go)
    EXECUTE 'CREATE INDEX IF NOT EXISTS idx_scenes_title_trgm ON scenes USING gin (title gin_trgm_ops) WHERE deleted_at IS NULL AND trashed_at IS NULL';
    EXECUTE 'CREATE INDEX IF NOT EXISTS idx_scenes_original_filename_trgm ON scenes USING gin (original_filename gin_trgm_ops) WHERE deleted_at IS NULL AND trashed_at IS NULL';
    EXECUTE 'CREATE INDEX IF NOT EXISTS idx_scenes_stored_path_trgm ON scenes USING gin (stored_path gin_trgm_ops) WHERE deleted_at IS NULL AND trashed_at IS NULL';
    EXECUTE 'CREATE INDEX IF NOT EXISTS idx_scenes_description_trgm ON scenes USING gin (description gin_trgm_ops) WHERE deleted_at IS NULL AND trashed_at IS NULL';
    EXECUTE 'CREATE INDEX IF NOT EXISTS idx_scenes_studio_trgm ON scenes USING gin (studio gin_trgm_ops) WHERE deleted_at IS NULL AND trashed_at IS NULL';
    EXECUTE 'CREATE INDEX IF NOT EXISTS idx_scene_alternative_titles_title_trgm ON scene_alternative_titles USING gin (title gin_trgm_ops)';
END
$$;
