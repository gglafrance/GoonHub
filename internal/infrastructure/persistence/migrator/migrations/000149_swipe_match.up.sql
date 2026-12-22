-- Swipe Match (docs/SWIPE_MATCH.md): a few users swipe through the same deck of scenes, each on
-- their own device and in their own order; the scenes they agree on become matches.

-- Instance settings (Settings > Swipe Match), one row
CREATE TABLE swipe_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    -- Members of a session, its creator included
    max_participants INTEGER NOT NULL DEFAULT 8,
    -- Cards of a session, "more cards" included
    max_deck_size INTEGER NOT NULL DEFAULT 200,
    default_deck_size INTEGER NOT NULL DEFAULT 30,
    -- Shortest scene the library decks propose unless the creator asks for shorter ones (seconds)
    default_min_duration INTEGER NOT NULL DEFAULT 60,
    session_lifetime_hours INTEGER NOT NULL DEFAULT 168,
    -- Running sessions one user may have created at the same time
    max_active_sessions INTEGER NOT NULL DEFAULT 5,
    -- Days an ended session is kept (0: forever)
    retention_days INTEGER NOT NULL DEFAULT 30,
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_swipe_settings_singleton CHECK (id = 1),
    CONSTRAINT chk_swipe_settings_participants CHECK (max_participants BETWEEN 2 AND 50),
    CONSTRAINT chk_swipe_settings_deck CHECK (max_deck_size BETWEEN 5 AND 1000 AND default_deck_size BETWEEN 5 AND max_deck_size),
    CONSTRAINT chk_swipe_settings_min_duration CHECK (default_min_duration BETWEEN 0 AND 86400),
    CONSTRAINT chk_swipe_settings_lifetime CHECK (session_lifetime_hours BETWEEN 1 AND 8760),
    CONSTRAINT chk_swipe_settings_active CHECK (max_active_sessions BETWEEN 1 AND 100),
    CONSTRAINT chk_swipe_settings_retention CHECK (retention_days BETWEEN 0 AND 3650)
);

CREATE TABLE swipe_sessions (
    id BIGSERIAL PRIMARY KEY,
    uuid UUID NOT NULL,
    creator_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    -- all: every member likes the scene; majority: more than half of them
    rule VARCHAR(10) NOT NULL DEFAULT 'all',
    -- Where the cards come from (kind, filters, playlist...), kept for "more cards"
    source JSONB NOT NULL DEFAULT '{}',
    status VARCHAR(10) NOT NULL DEFAULT 'active',
    -- ended (by its creator), expired, alone (fewer than two members left)
    end_reason VARCHAR(10),
    expires_at TIMESTAMPTZ NOT NULL,
    ended_at TIMESTAMPTZ,
    -- Goon2gether room opened with the matches and who opened it. No foreign key: a room is
    -- deleted when it closes
    room_lobby_uuid UUID,
    room_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_swipe_sessions_name CHECK (length(btrim(name)) > 0),
    CONSTRAINT chk_swipe_sessions_rule CHECK (rule IN ('all', 'majority')),
    CONSTRAINT chk_swipe_sessions_status CHECK (status IN ('active', 'ended')),
    CONSTRAINT chk_swipe_sessions_end_reason CHECK (end_reason IS NULL OR end_reason IN ('ended', 'expired', 'alone')),
    CONSTRAINT chk_swipe_sessions_ended CHECK ((status = 'ended') = (ended_at IS NOT NULL))
);

CREATE UNIQUE INDEX idx_swipe_sessions_uuid ON swipe_sessions (uuid);
CREATE INDEX idx_swipe_sessions_creator ON swipe_sessions (creator_id, status);
-- Expiry sweep and retention
CREATE INDEX idx_swipe_sessions_active_expiry ON swipe_sessions (expires_at) WHERE status = 'active';
CREATE INDEX idx_swipe_sessions_ended ON swipe_sessions (ended_at) WHERE status = 'ended';
CREATE INDEX idx_swipe_sessions_room_user ON swipe_sessions (room_user_id) WHERE room_user_id IS NOT NULL;

-- Members. invited and joined ones count for the match rule; left ones (declined, left, removed)
-- keep their row so an invitation can be sent again.
CREATE TABLE swipe_participants (
    session_id BIGINT NOT NULL REFERENCES swipe_sessions(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status VARCHAR(10) NOT NULL DEFAULT 'invited',
    -- Seed of the member's own order of the cards
    seed BIGINT NOT NULL,
    invited_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    joined_at TIMESTAMPTZ,
    left_at TIMESTAMPTZ,
    PRIMARY KEY (session_id, user_id),
    CONSTRAINT chk_swipe_participants_status CHECK (status IN ('invited', 'joined', 'left'))
);

CREATE INDEX idx_swipe_participants_user ON swipe_participants (user_id, status);

-- The deck, fixed at creation. batch: 0, then one more for each "more cards"
CREATE TABLE swipe_cards (
    session_id BIGINT NOT NULL REFERENCES swipe_sessions(id) ON DELETE CASCADE,
    scene_id BIGINT NOT NULL REFERENCES scenes(id) ON DELETE CASCADE,
    batch INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (session_id, scene_id)
);

CREATE INDEX idx_swipe_cards_scene ON swipe_cards (scene_id);

-- Votes: private to their author, never sent to anyone else. user_id NULL: a deleted account,
-- whose votes still count (a scene they refused must not become a match, which would tell it)
CREATE TABLE swipe_votes (
    id BIGSERIAL PRIMARY KEY,
    session_id BIGINT NOT NULL,
    scene_id BIGINT NOT NULL,
    user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    -- 0 no, 1 yes, 2 super like
    vote SMALLINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT fk_swipe_votes_card FOREIGN KEY (session_id, scene_id) REFERENCES swipe_cards(session_id, scene_id) ON DELETE CASCADE,
    CONSTRAINT chk_swipe_votes_vote CHECK (vote BETWEEN 0 AND 2)
);

CREATE UNIQUE INDEX idx_swipe_votes_card_user ON swipe_votes (session_id, scene_id, user_id);
-- Last vote of a member (undo), votes of a deleted account
CREATE INDEX idx_swipe_votes_session_user ON swipe_votes (session_id, user_id, id);
CREATE INDEX idx_swipe_votes_user ON swipe_votes (user_id);

-- Matches, once and for all: one row per scene, whoever completes it
CREATE TABLE swipe_matches (
    session_id BIGINT NOT NULL,
    scene_id BIGINT NOT NULL,
    matched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (session_id, scene_id),
    CONSTRAINT fk_swipe_matches_card FOREIGN KEY (session_id, scene_id) REFERENCES swipe_cards(session_id, scene_id) ON DELETE CASCADE
);

-- Invitations sent as a message: the session card (docs/MESSAGES.md). No foreign key, like the
-- lobby invites: the card of a deleted session is "not available"
ALTER TABLE messages ADD COLUMN attachment_swipe_uuid UUID;
ALTER TABLE messages DROP CONSTRAINT chk_messages_attachment_kind;
ALTER TABLE messages ADD CONSTRAINT chk_messages_attachment_kind
    CHECK (attachment_kind IS NULL OR attachment_kind IN ('scene', 'marker', 'playlist', 'lobby', 'swipe'));
