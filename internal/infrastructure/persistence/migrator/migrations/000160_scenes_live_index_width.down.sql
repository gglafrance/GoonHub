DROP INDEX idx_scenes_live;
CREATE INDEX idx_scenes_live ON scenes (id)
    INCLUDE (duration, height, size, storage_path_id, studio_id, studio, created_at)
    WHERE deleted_at IS NULL AND trashed_at IS NULL;
