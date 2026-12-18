DROP INDEX IF EXISTS idx_playlist_likes_playlist_id;
DROP TABLE IF EXISTS playlist_user_shares;

-- The audiences narrower than public become private (the narrowest meaning)
UPDATE playlists SET visibility = 'private' WHERE visibility IN ('friends', 'mutuals', 'followers');
ALTER TABLE playlists DROP CONSTRAINT IF EXISTS chk_playlists_visibility;
ALTER TABLE playlists
    ADD CONSTRAINT playlists_visibility_check CHECK (visibility IN ('private', 'public'));
