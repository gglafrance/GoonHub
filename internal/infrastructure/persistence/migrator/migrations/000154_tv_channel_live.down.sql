ALTER TABLE tv_channels
    DROP COLUMN IF EXISTS reactions_enabled,
    DROP COLUMN IF EXISTS chat_enabled;
