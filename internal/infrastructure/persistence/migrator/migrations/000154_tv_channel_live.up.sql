-- Live chat and reactions of the TV channels (docs/TV_CHANNELS.md): a channel may turn each of
-- them off. The switches of the instance and the limits are in tv_settings.settings; the
-- messages are kept in memory, not in the database.
ALTER TABLE tv_channels
    ADD COLUMN chat_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN reactions_enabled BOOLEAN NOT NULL DEFAULT TRUE;
