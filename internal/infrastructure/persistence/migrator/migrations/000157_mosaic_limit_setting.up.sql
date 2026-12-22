-- Most mosaics per account, set by an admin (docs/MOSAIC.md): NULL uses the config value
-- mosaic.max_per_user, 0 is no limit
ALTER TABLE app_settings
    ADD COLUMN mosaic_max_per_user INTEGER
        CONSTRAINT chk_app_settings_mosaic_max_per_user
            CHECK (mosaic_max_per_user IS NULL OR mosaic_max_per_user BETWEEN 0 AND 100000);
