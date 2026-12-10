-- Images attached to the Discord messages of a webhook (docs/WEBHOOKS.md): off, a thumbnail
-- on the right of the embed, or a large image under it.
ALTER TABLE webhooks
    ADD COLUMN image_mode VARCHAR(16) NOT NULL DEFAULT 'off'
        CONSTRAINT chk_webhooks_image_mode CHECK (image_mode IN ('off', 'thumbnail', 'large'));
