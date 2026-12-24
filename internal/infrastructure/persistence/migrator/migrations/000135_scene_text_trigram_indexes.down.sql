-- The pg_trgm extension is left installed: other objects may use it, and dropping it needs the
-- same rights as creating it.
DROP INDEX IF EXISTS idx_scene_alternative_titles_title_trgm;
DROP INDEX IF EXISTS idx_scenes_studio_trgm;
DROP INDEX IF EXISTS idx_scenes_description_trgm;
DROP INDEX IF EXISTS idx_scenes_stored_path_trgm;
DROP INDEX IF EXISTS idx_scenes_original_filename_trgm;
DROP INDEX IF EXISTS idx_scenes_title_trgm;
