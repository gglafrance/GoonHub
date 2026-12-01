-- Partial indexes on scenes for the homepage widgets and the profile blocks (docs/DATABASE.md,
-- scenes indexes). They let those queries filter the library (deleted_at / trashed_at) and
-- aggregate it with index-only scans instead of reading every scene row. The queries repeat
-- each predicate word for word (internal/data/scene_live_sql.go, visibleScenesSQL).

-- Live scenes (neither soft deleted nor trashed) with the columns the widgets filter, sort or
-- sum: library counts and totals, duration/height/storage path filters, newest first, studio.
CREATE INDEX idx_scenes_live ON scenes (id)
    INCLUDE (duration, height, size, storage_path_id, studio_id, studio, created_at)
    WHERE deleted_at IS NULL AND trashed_at IS NULL;

-- The few scenes soft deleted or trashed: "the scene of this row is live" becomes an anti join
-- on this small index (scene_id is a foreign key, the row always exists).
CREATE INDEX idx_scenes_gone ON scenes (id)
    WHERE deleted_at IS NOT NULL OR trashed_at IS NOT NULL;

-- Scenes the display widgets may show (not corrupted, with a thumbnail), and those of them with
-- a preview video: random picks read the IDs here, then load only the picked rows.
CREATE INDEX idx_scenes_visible ON scenes (id) INCLUDE (duration, created_at)
    WHERE deleted_at IS NULL AND trashed_at IS NULL AND is_corrupted = false AND thumbnail_path <> '';
CREATE INDEX idx_scenes_visible_preview ON scenes (id) INCLUDE (created_at)
    WHERE deleted_at IS NULL AND trashed_at IS NULL AND is_corrupted = false AND thumbnail_path <> ''
        AND preview_video_path <> '';

-- Live scenes missing a thumbnail, sprites, a preview or a fingerprint (curation and coverage
-- counts).
CREATE INDEX idx_scenes_incomplete ON scenes (id)
    WHERE deleted_at IS NULL AND trashed_at IS NULL AND (COALESCE(thumbnail_path, '') = ''
        OR COALESCE(sprite_sheet_path, '') = '' OR COALESCE(preview_video_path, '') = '' OR fingerprint_type IS NULL);
