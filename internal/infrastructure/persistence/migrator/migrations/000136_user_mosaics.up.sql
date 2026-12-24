-- Saved mosaics (docs/MOSAIC.md): each user keeps several mosaics (a grid of up to 9 scenes,
-- markers or ranges of scenes playing at once, each with its own sound). The tiles are one
-- ordered JSON list, written as a whole: no foreign key to the scenes and markers, a tile whose
-- scene or marker is gone shows as unavailable and can be removed. version is bumped by every
-- change: a change sent with the version it was made on is refused (409) when another tab or
-- device changed the mosaic meanwhile.
CREATE TABLE user_mosaics (
    id BIGSERIAL PRIMARY KEY,
    uuid UUID NOT NULL,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    -- [{kind: scene|marker|range, scene_id, marker_id, start, end, volume (0-100), muted}]
    tiles JSONB NOT NULL DEFAULT '[]',
    master_volume SMALLINT NOT NULL DEFAULT 100,
    -- Index of the big tile, -1 for the plain grid
    focus_index SMALLINT NOT NULL DEFAULT -1,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- Last change or opening: the "Add to mosaic" menus list the most recently used first
    last_used_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_user_mosaics_tiles_array CHECK (jsonb_typeof(tiles) = 'array'),
    CONSTRAINT chk_user_mosaics_master_volume CHECK (master_volume BETWEEN 0 AND 100),
    CONSTRAINT chk_user_mosaics_focus_index CHECK (focus_index >= -1),
    CONSTRAINT chk_user_mosaics_name CHECK (length(btrim(name)) > 0)
);

CREATE UNIQUE INDEX idx_user_mosaics_uuid ON user_mosaics (uuid);
CREATE INDEX idx_user_mosaics_user_last_used ON user_mosaics (user_id, last_used_at DESC);
