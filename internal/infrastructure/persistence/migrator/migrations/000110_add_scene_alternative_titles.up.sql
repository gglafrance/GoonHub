-- Names of the files of deleted copies (scene_copies), kept on the scene the copy belonged to
-- so that the information of a file name (performer, studio, title...) is never lost when a
-- duplicate file is deleted. Recorded right before the file is removed; searchable for the
-- users who may see file names (files:view_paths).
CREATE TABLE scene_alternative_titles (
    id BIGSERIAL PRIMARY KEY,
    scene_id BIGINT NOT NULL REFERENCES scenes(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_scene_alternative_titles_scene_title UNIQUE (scene_id, title)
);
