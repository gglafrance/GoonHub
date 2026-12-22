-- Duels and tier lists (docs/DUELS.md, docs/TIER_LISTS.md).
--
-- Items are scenes, actors, studios or markers: item_type + item_id, without a foreign key (four
-- tables; and the duels of a deleted item stay, they made the rating of its opponents). The
-- triggers below forget the ratings, hidden items and tier list entries of deleted items.

-- Current rating of each compared item, per account and type. A row exists once the item has a
-- counted duel; it can always be computed again from the duels.
CREATE TABLE duel_ratings (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    item_type VARCHAR(10) NOT NULL,
    item_id BIGINT NOT NULL,
    -- Glicko rating (1500 = average) and its deviation (the uncertainty)
    rating DOUBLE PRECISION NOT NULL,
    deviation DOUBLE PRECISION NOT NULL,
    duels INTEGER NOT NULL DEFAULT 0,
    wins INTEGER NOT NULL DEFAULT 0,
    losses INTEGER NOT NULL DEFAULT 0,
    ties INTEGER NOT NULL DEFAULT 0,
    last_duel_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, item_type, item_id),
    CONSTRAINT chk_duel_ratings_item_type CHECK (item_type IN ('scene', 'actor', 'studio', 'marker')),
    CONSTRAINT chk_duel_ratings_deviation CHECK (deviation > 0),
    CONSTRAINT chk_duel_ratings_duels CHECK (duels = wins + losses + ties)
);

CREATE INDEX idx_duel_ratings_rank ON duel_ratings (user_id, item_type, rating DESC, item_id);
CREATE INDEX idx_duel_ratings_item ON duel_ratings (item_type, item_id);

-- A session freezes its pool: the items are resolved once when it starts, so that finding the
-- next pair only reads these items and the progress means something.
CREATE TABLE duel_sessions (
    id BIGSERIAL PRIMARY KEY,
    uuid UUID NOT NULL,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    item_type VARCHAR(10) NOT NULL,
    mode VARCHAR(10) NOT NULL,
    -- What the items were taken from: {source, id, uuid, scope, order, limit}, and its name then
    pool JSONB NOT NULL,
    label VARCHAR(200) NOT NULL DEFAULT '',
    item_ids BIGINT[] NOT NULL,
    -- Bracket: {entrants: [ids], winners: [ids, 0 = to play]}; NULL for an endless session
    bracket JSONB,
    finished_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_duel_sessions_item_type CHECK (item_type IN ('scene', 'actor', 'studio', 'marker')),
    CONSTRAINT chk_duel_sessions_mode CHECK (mode IN ('endless', 'bracket')),
    CONSTRAINT chk_duel_sessions_bracket CHECK ((mode = 'bracket') = (bracket IS NOT NULL))
);

CREATE UNIQUE INDEX idx_duel_sessions_uuid ON duel_sessions (uuid);
CREATE INDEX idx_duel_sessions_user ON duel_sessions (user_id, updated_at DESC);

-- Every answer, in order (id). The state of both items before it undoes it exactly.
CREATE TABLE duels (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    item_type VARCHAR(10) NOT NULL,
    -- NULL once the session was deleted: the duel still counts
    session_id BIGINT REFERENCES duel_sessions(id) ON DELETE SET NULL,
    -- Given by the client: the same answer sent twice counts once
    client_id UUID NOT NULL,
    left_id BIGINT NOT NULL,
    right_id BIGINT NOT NULL,
    result VARCHAR(12) NOT NULL,
    left_rating DOUBLE PRECISION NOT NULL,
    left_deviation DOUBLE PRECISION NOT NULL,
    right_rating DOUBLE PRECISION NOT NULL,
    right_deviation DOUBLE PRECISION NOT NULL,
    -- Match of the bracket
    match_index SMALLINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_duels_item_type CHECK (item_type IN ('scene', 'actor', 'studio', 'marker')),
    CONSTRAINT chk_duels_result CHECK (result IN ('left', 'right', 'tie', 'skip', 'hide_left', 'hide_right')),
    CONSTRAINT chk_duels_two_items CHECK (left_id <> right_id)
);

CREATE UNIQUE INDEX idx_duels_client_id ON duels (user_id, client_id);
CREATE INDEX idx_duels_user_type ON duels (user_id, item_type, id);
CREATE INDEX idx_duels_user_left ON duels (user_id, item_type, left_id);
CREATE INDEX idx_duels_user_right ON duels (user_id, item_type, right_id);
CREATE INDEX idx_duels_left ON duels (item_type, left_id);
CREATE INDEX idx_duels_right ON duels (item_type, right_id);
CREATE INDEX idx_duels_session ON duels (session_id, id);

-- "Never show again": left out of every pair
CREATE TABLE duel_hidden_items (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    item_type VARCHAR(10) NOT NULL,
    item_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, item_type, item_id),
    CONSTRAINT chk_duel_hidden_items_item_type CHECK (item_type IN ('scene', 'actor', 'studio', 'marker'))
);

CREATE INDEX idx_duel_hidden_items_item ON duel_hidden_items (item_type, item_id);

CREATE TABLE tier_lists (
    id BIGSERIAL PRIMARY KEY,
    uuid UUID NOT NULL,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    item_type VARCHAR(10) NOT NULL,
    name VARCHAR(120) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    -- Audience, as the playlists and the privacy items (docs/SOCIAL.md)
    visibility VARCHAR(16) NOT NULL DEFAULT 'private',
    -- Best tier first: [{key, name, color, share (percent), min_rating (null: no floor)}]
    tiers JSONB NOT NULL,
    -- How a refresh cuts the ranking: by share or by rating
    auto_by VARCHAR(10) NOT NULL DEFAULT 'share',
    -- What a refresh takes the items from (as duel_sessions.pool); NULL: only the items there
    pool JSONB,
    version BIGINT NOT NULL DEFAULT 1,
    refreshed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_tier_lists_item_type CHECK (item_type IN ('scene', 'actor', 'studio', 'marker')),
    CONSTRAINT chk_tier_lists_visibility CHECK (visibility IN ('private', 'friends', 'mutuals', 'followers', 'public')),
    CONSTRAINT chk_tier_lists_name CHECK (length(btrim(name)) > 0),
    CONSTRAINT chk_tier_lists_tiers CHECK (jsonb_typeof(tiers) = 'array'),
    CONSTRAINT chk_tier_lists_auto_by CHECK (auto_by IN ('share', 'rating'))
);

CREATE UNIQUE INDEX idx_tier_lists_uuid ON tier_lists (uuid);
CREATE INDEX idx_tier_lists_user ON tier_lists (user_id, updated_at DESC);
CREATE INDEX idx_tier_lists_visible ON tier_lists (updated_at DESC) WHERE visibility <> 'private';

CREATE TABLE tier_list_items (
    tier_list_id BIGINT NOT NULL REFERENCES tier_lists(id) ON DELETE CASCADE,
    item_id BIGINT NOT NULL,
    -- Key of its tier, NULL in the tray
    tier_key VARCHAR(16),
    position INTEGER NOT NULL DEFAULT 0,
    -- Placed by hand: a refresh leaves it where it is
    manual BOOLEAN NOT NULL DEFAULT false,
    -- Taken from the pool by a refresh: the next one removes it when it left the pool
    from_pool BOOLEAN NOT NULL DEFAULT false,
    added_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tier_list_id, item_id)
);

CREATE INDEX idx_tier_list_items_item ON tier_list_items (item_id);

-- Forget the deleted items (the duels stay, see above)
CREATE FUNCTION forget_ranked_items() RETURNS trigger AS $$
BEGIN
    DELETE FROM duel_ratings r USING old_rows o WHERE r.item_type = TG_ARGV[0] AND r.item_id = o.id;
    DELETE FROM duel_hidden_items h USING old_rows o WHERE h.item_type = TG_ARGV[0] AND h.item_id = o.id;
    DELETE FROM tier_list_items i USING old_rows o, tier_lists l
        WHERE i.item_id = o.id AND l.id = i.tier_list_id AND l.item_type = TG_ARGV[0];
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_scenes_forget_ranked AFTER DELETE ON scenes
    REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION forget_ranked_items('scene');
CREATE TRIGGER trg_actors_forget_ranked AFTER DELETE ON actors
    REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION forget_ranked_items('actor');
CREATE TRIGGER trg_studios_forget_ranked AFTER DELETE ON studios
    REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION forget_ranked_items('studio');
CREATE TRIGGER trg_user_scene_markers_forget_ranked AFTER DELETE ON user_scene_markers
    REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION forget_ranked_items('marker');

-- Instance settings, one row (Settings > Instance > Duels & tier lists)
CREATE TABLE duel_settings (
    id INTEGER PRIMARY KEY DEFAULT 1,
    duels_enabled BOOLEAN NOT NULL DEFAULT true,
    tier_lists_enabled BOOLEAN NOT NULL DEFAULT true,
    max_pool_items INTEGER NOT NULL DEFAULT 1000,
    -- A rank is shown once an item has this many duels and a deviation this low
    reliable_min_duels INTEGER NOT NULL DEFAULT 5,
    reliable_max_deviation INTEGER NOT NULL DEFAULT 150,
    max_lists_per_user INTEGER NOT NULL DEFAULT 50,
    max_items_per_list INTEGER NOT NULL DEFAULT 500,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_duel_settings_single_row CHECK (id = 1)
);
INSERT INTO duel_settings (id) VALUES (1);

-- Tier lists are shared in messages (docs/MESSAGES.md)
ALTER TABLE messages
    ADD COLUMN attachment_tier_list_id BIGINT REFERENCES tier_lists(id) ON DELETE SET NULL,
    DROP CONSTRAINT chk_messages_attachment_kind,
    ADD CONSTRAINT chk_messages_attachment_kind
        CHECK (attachment_kind IS NULL OR attachment_kind IN ('scene', 'marker', 'playlist', 'lobby', 'swipe', 'tier_list'));
CREATE INDEX idx_messages_attachment_tier_list ON messages (attachment_tier_list_id) WHERE attachment_tier_list_id IS NOT NULL;
