-- Friends activity feed (docs/ACTIVITY_FEED.md). One row per action of a user (the actor),
-- written by the services when the action happens and filtered at READ time for each viewer
-- (privacy of the actor, relation, permissions and visibility of the content). Spammy actions
-- are coalesced on write (a rating changed several times, O counted again, playlist items
-- added) by updating the recent row instead of inserting.
CREATE TABLE user_activities (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind VARCHAR(32) NOT NULL,
    -- What the action is about: a scene, marker, playlist, profile list, user or lobby. No
    -- foreign key (several tables): a deleted subject is left out when the feed is read and
    -- the row goes away with the retention.
    subject_type VARCHAR(16) NOT NULL,
    subject_id BIGINT NOT NULL,
    -- The scene shown with the activity (likes, ratings, O, markers); gone with the scene
    scene_id BIGINT REFERENCES scenes(id) ON DELETE CASCADE,
    -- Small snapshot of the action: rating value, O count, items added, titles
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_user_activities_kind CHECK (kind IN ('scene_liked', 'scene_rated', 'scene_jizzed',
        'marker_created', 'playlist_published', 'playlist_updated', 'list_created', 'friendship',
        'follow', 'lobby_opened')),
    CONSTRAINT chk_user_activities_subject_type CHECK (subject_type IN ('scene', 'marker', 'playlist',
        'list', 'user', 'lobby'))
);

-- The feed: the activities of a set of users, newest first (keyset pagination on created_at, id)
CREATE INDEX idx_user_activities_user_created ON user_activities (user_id, created_at DESC, id DESC);
-- Coalescing and retraction look up the recent activity of a user on a subject
CREATE INDEX idx_user_activities_user_kind_subject ON user_activities (user_id, kind, subject_id, created_at DESC);
-- The retention cleanup deletes the oldest rows
CREATE INDEX idx_user_activities_created ON user_activities (created_at);
-- The scene deletion cascade looks the rows up by scene
CREATE INDEX idx_user_activities_scene_id ON user_activities (scene_id) WHERE scene_id IS NOT NULL;

-- When each user last opened their feed (unread badge of the Feed entry)
CREATE TABLE user_feed_state (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- One-time backfill of the last 30 days so the feed is not empty after the deployment: likes,
-- ratings, O (grouped per scene and hour), markers, playlists shared beyond their owner,
-- custom lists not private, friendships and follows. At most 50 rows per user and kind (the
-- newest), so a bulk import made recently does not flood the feed. Watches and lobbies have
-- no reliable history and are not backfilled.
INSERT INTO user_activities (user_id, kind, subject_type, subject_id, scene_id, payload, created_at, updated_at)
SELECT user_id, kind, subject_type, subject_id, scene_id, payload, at, at FROM (
    SELECT b.*, ROW_NUMBER() OVER (PARTITION BY b.user_id, b.kind ORDER BY b.at DESC) AS rn FROM (
        SELECT l.user_id, 'scene_liked' AS kind, 'scene' AS subject_type, l.scene_id AS subject_id,
            l.scene_id, '{}'::jsonb AS payload, l.created_at::timestamptz AS at
        FROM user_scene_likes l
        WHERE l.created_at >= NOW() - INTERVAL '30 days'
        UNION ALL
        SELECT r.user_id, 'scene_rated', 'scene', r.scene_id, r.scene_id,
            jsonb_build_object('rating', r.rating), r.updated_at::timestamptz
        FROM user_scene_ratings r
        WHERE r.updated_at >= NOW() - INTERVAL '30 days'
        UNION ALL
        SELECT j.user_id, 'scene_jizzed', 'scene', j.scene_id, j.scene_id,
            jsonb_build_object('count', COUNT(*)), MAX(j.jizzed_at)
        FROM user_scene_jizz_events j
        WHERE j.jizzed_at >= NOW() - INTERVAL '30 days' AND j.jizzed_at <= NOW()
        GROUP BY j.user_id, j.scene_id, date_trunc('hour', j.jizzed_at)
        UNION ALL
        SELECT m.user_id, 'marker_created', 'marker', m.id, m.scene_id, '{}'::jsonb, m.created_at::timestamptz
        FROM user_scene_markers m
        WHERE m.created_at >= NOW() - INTERVAL '30 days'
        UNION ALL
        SELECT p.user_id, 'playlist_published', 'playlist', p.id, NULL,
            jsonb_build_object('title', p.name), p.created_at::timestamptz
        FROM playlists p
        WHERE p.visibility <> 'private' AND p.created_at >= NOW() - INTERVAL '30 days'
        UNION ALL
        SELECT pl.user_id, 'list_created', 'list', pl.id, NULL,
            jsonb_build_object('title', pl.title), pl.created_at::timestamptz
        FROM user_profile_lists pl
        WHERE pl.audience <> 'private' AND pl.created_at >= NOW() - INTERVAL '30 days'
        UNION ALL
        SELECT f.user_low_id, 'friendship', 'user', f.user_high_id, NULL, '{}'::jsonb, f.created_at::timestamptz
        FROM user_friendships f
        WHERE f.created_at >= NOW() - INTERVAL '30 days'
        UNION ALL
        SELECT f.user_high_id, 'friendship', 'user', f.user_low_id, NULL, '{}'::jsonb, f.created_at::timestamptz
        FROM user_friendships f
        WHERE f.created_at >= NOW() - INTERVAL '30 days'
        UNION ALL
        SELECT fo.follower_id, 'follow', 'user', fo.followed_id, NULL, '{}'::jsonb, fo.created_at::timestamptz
        FROM user_follows fo
        WHERE fo.created_at >= NOW() - INTERVAL '30 days'
    ) b
) ranked
WHERE rn <= 50;
