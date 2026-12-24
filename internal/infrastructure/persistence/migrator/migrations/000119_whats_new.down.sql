ALTER TABLE user_settings
    DROP COLUMN IF EXISTS whats_new_auto_open;

DROP TABLE IF EXISTS announcements;

DROP TABLE IF EXISTS whats_new_reads;
