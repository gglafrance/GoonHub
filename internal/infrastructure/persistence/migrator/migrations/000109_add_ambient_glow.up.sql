-- Blurred glow in the video colours behind the watch page player: on by default, existing
-- rows keep it on
ALTER TABLE user_settings
    ADD COLUMN ambient_glow BOOLEAN NOT NULL DEFAULT true;
