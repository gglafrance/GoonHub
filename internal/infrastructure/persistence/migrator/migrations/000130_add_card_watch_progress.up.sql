-- Watch progress bar at the bottom of the scene cards (scenes watched partway): on by
-- default, existing rows get it on
ALTER TABLE user_settings
    ADD COLUMN card_watch_progress BOOLEAN NOT NULL DEFAULT true;
