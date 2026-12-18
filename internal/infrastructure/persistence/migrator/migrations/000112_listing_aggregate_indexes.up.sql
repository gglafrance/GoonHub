-- Narrow partial indexes for the list and filter endpoints that used to scan the whole scenes
-- heap to count or list distinct values.

-- Studio names of the live scenes (GET /scenes/filters): read by an index-only scan.
CREATE INDEX IF NOT EXISTS idx_scenes_live_studio ON scenes (studio)
    WHERE deleted_at IS NULL AND studio <> '';

-- Live (not deleted, not trashed) scenes per storage path (explorer storage path counts).
CREATE INDEX IF NOT EXISTS idx_scenes_live_storage_path ON scenes (storage_path_id)
    WHERE deleted_at IS NULL AND trashed_at IS NULL;

-- Explorer folder views: prefix search on stored_path within a storage path. The database
-- collation is not C, so LIKE 'prefix%' needs text_pattern_ops. The included columns let the
-- folder aggregates (counts, duration, size) and the scene ids be read without the heap.
CREATE INDEX IF NOT EXISTS idx_scenes_explorer_path
    ON scenes (storage_path_id, stored_path text_pattern_ops) INCLUDE (id, duration, size)
    WHERE deleted_at IS NULL AND trashed_at IS NULL;
