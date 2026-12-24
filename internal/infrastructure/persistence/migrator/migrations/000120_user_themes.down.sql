DROP TABLE IF EXISTS instance_appearance;

ALTER TABLE user_settings
    DROP CONSTRAINT IF EXISTS chk_user_settings_accent_color,
    DROP COLUMN IF EXISTS accent_color,
    DROP COLUMN IF EXISTS theme;
