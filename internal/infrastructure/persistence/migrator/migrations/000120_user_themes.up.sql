-- Per-account color theme and accent color (docs/THEMES.md). '' follows the instance default
-- (instance_appearance below), so users who never picked one follow it when it changes. The
-- theme ids are validated by the application (core.AppearanceThemes): a theme removed later
-- falls back to the default when read.
ALTER TABLE user_settings
    ADD COLUMN theme VARCHAR(32) NOT NULL DEFAULT '',
    ADD COLUMN accent_color VARCHAR(7) NOT NULL DEFAULT '',
    ADD CONSTRAINT chk_user_settings_accent_color
        CHECK (accent_color = '' OR accent_color ~ '^#[0-9a-f]{6}$');

-- Instance default theme and accent color: used by the accounts that did not pick their own
-- and by the login page. One row.
CREATE TABLE instance_appearance (
    id SMALLINT PRIMARY KEY DEFAULT 1,
    theme VARCHAR(32) NOT NULL DEFAULT 'deep-space',
    accent_color VARCHAR(7) NOT NULL DEFAULT '#ff4d4d',
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_instance_appearance_singleton CHECK (id = 1),
    CONSTRAINT chk_instance_appearance_theme CHECK (theme <> ''),
    CONSTRAINT chk_instance_appearance_accent_color CHECK (accent_color ~ '^#[0-9a-f]{6}$')
);

INSERT INTO instance_appearance (id) VALUES (1);
