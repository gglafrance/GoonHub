-- Watch later (docs/WATCH_LATER.md): a personal ordered queue of scenes and markers, separate
-- from the playlists. Each row is a scene or a marker (exactly one of them); a scene or a
-- marker is in the queue of a user at most once, and leaves it when deleted. A marker row does
-- not copy its scene: markers can move to another scene (duplicate merges).
CREATE TABLE watch_later_items (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    scene_id BIGINT REFERENCES scenes(id) ON DELETE CASCADE,
    marker_id BIGINT REFERENCES user_scene_markers(id) ON DELETE CASCADE,
    position INT NOT NULL,
    added_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- Set when the item was watched to the end and the user keeps watched items
    watched_at TIMESTAMPTZ,
    CONSTRAINT chk_watch_later_items_one_ref CHECK ((scene_id IS NULL) <> (marker_id IS NULL))
);

CREATE UNIQUE INDEX idx_watch_later_items_user_scene ON watch_later_items (user_id, scene_id)
    WHERE scene_id IS NOT NULL;
CREATE UNIQUE INDEX idx_watch_later_items_user_marker ON watch_later_items (user_id, marker_id)
    WHERE marker_id IS NOT NULL;
CREATE INDEX idx_watch_later_items_user_position ON watch_later_items (user_id, position);
-- The deletion cascades of scenes and markers look the rows up by their reference
CREATE INDEX idx_watch_later_items_scene_id ON watch_later_items (scene_id) WHERE scene_id IS NOT NULL;
CREATE INDEX idx_watch_later_items_marker_id ON watch_later_items (marker_id) WHERE marker_id IS NOT NULL;

-- Settings of the queue: remove an item once watched to the end (on by default), and where
-- new items go (bottom by default)
ALTER TABLE user_settings
    ADD COLUMN watch_later_auto_remove BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN watch_later_add_position VARCHAR(10) NOT NULL DEFAULT 'bottom'
        CONSTRAINT chk_user_settings_watch_later_add_position CHECK (watch_later_add_position IN ('top', 'bottom'));
