-- Library map (docs/LIBRARY_MAP.md): the library as a treemap covered by a fog that recedes
-- where the user has watched the scenes.

-- Instance settings, one JSON object (core.LibraryMapConfig); missing keys take their defaults
CREATE TABLE library_map_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1,
    settings JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_library_map_settings_singleton CHECK (id = 1),
    CONSTRAINT chk_library_map_settings_object CHECK (jsonb_typeof(settings) = 'object')
);
INSERT INTO library_map_settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

-- Per account: show the names of the zones and scenes never watched ("???" otherwise)
ALTER TABLE user_settings
    ADD COLUMN library_map_show_names BOOLEAN NOT NULL DEFAULT false;
