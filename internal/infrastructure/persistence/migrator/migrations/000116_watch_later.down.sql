ALTER TABLE user_settings
    DROP COLUMN IF EXISTS watch_later_add_position,
    DROP COLUMN IF EXISTS watch_later_auto_remove;

DROP TABLE IF EXISTS watch_later_items;
