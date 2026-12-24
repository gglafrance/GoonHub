-- Playlist views (docs/PLAYLISTS.md, "Views"): the view the playlist page opens in for each
-- account (player, gallery, list or compact)
ALTER TABLE user_settings
    ADD COLUMN playlist_view VARCHAR(10) NOT NULL DEFAULT 'player'
        CONSTRAINT chk_user_settings_playlist_view CHECK (playlist_view IN ('player', 'gallery', 'list', 'compact'));

-- Accounts that chose the table on the playlist page keep a dense view (the compact view is
-- that table)
UPDATE user_settings SET playlist_view = 'compact'
WHERE scene_list_view -> 'pages' ->> 'playlist' = 'table';

-- Cap of the smart playlists set by an administrator (Settings > App > Advanced,
-- docs/SMART_PLAYLISTS.md); NULL keeps the config value playlists.smart_max_items
ALTER TABLE app_settings
    ADD COLUMN smart_playlist_max_items INTEGER
        CONSTRAINT chk_app_settings_smart_playlist_max_items
            CHECK (smart_playlist_max_items IS NULL OR smart_playlist_max_items BETWEEN 1 AND 100000);
