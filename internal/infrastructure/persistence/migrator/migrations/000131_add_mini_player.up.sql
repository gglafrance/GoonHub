-- Floating mini-player: a video playing on the watch page keeps playing in a corner when the
-- user goes to another page (docs/MINI_PLAYER.md). On by default, existing rows get it on
ALTER TABLE user_settings
    ADD COLUMN mini_player BOOLEAN NOT NULL DEFAULT true;
