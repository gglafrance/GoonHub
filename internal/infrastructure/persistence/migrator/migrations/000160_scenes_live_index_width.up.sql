-- The resolution of a scene is the short side of its frame (SceneResolutionSideSQL): with its
-- width in the index of the live scenes, the resolution filters read the index only.
DROP INDEX idx_scenes_live;
CREATE INDEX idx_scenes_live ON scenes (id)
    INCLUDE (duration, width, height, size, storage_path_id, studio_id, studio, created_at)
    WHERE deleted_at IS NULL AND trashed_at IS NULL;
