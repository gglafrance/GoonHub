-- Playlist sharing (docs/PLAYLISTS.md): a playlist is seen by an audience, as the privacy
-- items of docs/SOCIAL.md: private, friends, mutuals, followers, or public (every user of the
-- instance, as before). Existing values keep their meaning.
ALTER TABLE playlists DROP CONSTRAINT IF EXISTS playlists_visibility_check;
ALTER TABLE playlists
    ADD CONSTRAINT chk_playlists_visibility
    CHECK (visibility IN ('private', 'friends', 'mutuals', 'followers', 'public'));

-- Explicit shares with some friends of the owner, on top of the audience (a share only counts
-- while both are friends)
CREATE TABLE playlist_user_shares (
    playlist_id BIGINT NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (playlist_id, user_id)
);

CREATE INDEX idx_playlist_user_shares_user_id ON playlist_user_shares (user_id);

-- Like counts and the "most liked" sort read the likes per playlist
CREATE INDEX idx_playlist_likes_playlist_id ON playlist_likes (playlist_id);
