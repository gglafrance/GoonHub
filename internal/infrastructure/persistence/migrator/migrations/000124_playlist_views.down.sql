ALTER TABLE app_settings
    DROP COLUMN IF EXISTS smart_playlist_max_items;

ALTER TABLE user_settings
    DROP COLUMN IF EXISTS playlist_view;
