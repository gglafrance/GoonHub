-- qBittorrent integration, ops feature (docs/TORRENTS.md, "Health, bulk actions, disk guard,
-- throttling, notifications"): its settings (one row) and the state of the stream-aware
-- throttling (whether GoonHub itself turned the alternative speed limits on, so that it only
-- ever undoes its own change, also after a restart).

CREATE TABLE torrent_ops_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1,
    -- health check, disk guard, throttling and notification settings (core.TorrentOpsConfig);
    -- missing keys take their defaults
    settings JSONB NOT NULL DEFAULT '{}'::jsonb,
    -- GoonHub turned the alternative speed limits on because of video streams
    throttle_engaged BOOLEAN NOT NULL DEFAULT FALSE,
    throttle_engaged_at TIMESTAMPTZ,
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_torrent_ops_settings_singleton CHECK (id = 1),
    CONSTRAINT chk_torrent_ops_settings_object CHECK (jsonb_typeof(settings) = 'object')
);

INSERT INTO torrent_ops_settings (id) VALUES (1);
