-- The most viewed scenes complete the related scenes (watch page, homepage): without an index the
-- whole library is read and sorted at each call. The scenes never viewed (most of them) are not in it.
CREATE INDEX IF NOT EXISTS idx_scenes_live_view_count ON scenes (view_count DESC)
    WHERE view_count > 0 AND deleted_at IS NULL AND trashed_at IS NULL;
