-- Collaborative playlists (docs/COLLABORATIVE_PLAYLISTS.md): other users edit a playlist with
-- its owner. A collaborator is invited (pending) and accepts (accepted); editors change the
-- items, managers also the name, description and tags, and invite or remove editors.
CREATE TABLE playlist_collaborators (
    playlist_id BIGINT NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role VARCHAR(10) NOT NULL DEFAULT 'editor',
    status VARCHAR(10) NOT NULL DEFAULT 'pending',
    invited_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    accepted_at TIMESTAMPTZ,
    PRIMARY KEY (playlist_id, user_id),
    CONSTRAINT chk_playlist_collaborators_role CHECK (role IN ('editor', 'manager')),
    CONSTRAINT chk_playlist_collaborators_status CHECK (status IN ('pending', 'accepted')),
    CONSTRAINT chk_playlist_collaborators_accepted CHECK ((status = 'accepted') = (accepted_at IS NOT NULL))
);

-- The playlists a user collaborates on (Collaborating tab, visibility checks) and their
-- pending invitations
CREATE INDEX idx_playlist_collaborators_user ON playlist_collaborators (user_id, status);

-- Who added each item (NULL: added before migration 134, by the owner, or by a deleted account)
ALTER TABLE playlist_scenes ADD COLUMN added_by BIGINT REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE playlist_markers ADD COLUMN added_by BIGINT REFERENCES users(id) ON DELETE SET NULL;
CREATE INDEX idx_playlist_scenes_added_by ON playlist_scenes (added_by) WHERE added_by IS NOT NULL;
CREATE INDEX idx_playlist_markers_added_by ON playlist_markers (added_by) WHERE added_by IS NOT NULL;

-- Version of the items, bumped by every change of the items: reorders and bulk removals sent
-- with the version they were made on are refused (409) when someone else changed the items
ALTER TABLE playlists ADD COLUMN items_version BIGINT NOT NULL DEFAULT 0;
