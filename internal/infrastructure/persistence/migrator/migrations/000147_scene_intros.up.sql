-- Skip intro (docs/SKIP_INTRO.md): passages shared by the start (intros) or the end (outros) of
-- several different videos, computed from the fingerprints already stored.

-- Runtime settings (singleton).
CREATE TABLE intro_settings (
    id INTEGER PRIMARY KEY DEFAULT 1,
    -- Off: no button in any player, nothing analyzed
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    analyze_new BOOLEAN NOT NULL DEFAULT TRUE,
    outros_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    audio_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    visual_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    -- Length of a passage; found by the picture alone, it needs more to be sure
    min_seconds DOUBLE PRECISION NOT NULL DEFAULT 5,
    min_visual_seconds DOUBLE PRECISION NOT NULL DEFAULT 8,
    max_seconds DOUBLE PRECISION NOT NULL DEFAULT 90,
    -- Where it is looked for: the first and the last seconds of the videos long enough
    head_seconds INTEGER NOT NULL DEFAULT 120,
    tail_seconds INTEGER NOT NULL DEFAULT 60,
    min_scene_seconds INTEGER NOT NULL DEFAULT 60,
    -- Different videos (copies count once) a passage must be in
    min_videos INTEGER NOT NULL DEFAULT 3,
    -- Two videos sharing this part of the shorter one are the same content
    copy_coverage DOUBLE PRECISION NOT NULL DEFAULT 0.5,
    -- The same sound over different pictures is background music, not an intro
    require_same_picture BOOLEAN NOT NULL DEFAULT TRUE,
    audio_max_bit_error DOUBLE PRECISION NOT NULL DEFAULT 8,
    visual_max_distance INTEGER NOT NULL DEFAULT 8,
    -- Load of a library run: hashes per ClickHouse query, its threads, pause between batches
    batch_hashes INTEGER NOT NULL DEFAULT 600000,
    clickhouse_threads INTEGER NOT NULL DEFAULT 2,
    pause_ms INTEGER NOT NULL DEFAULT 1000,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_intro_settings_singleton CHECK (id = 1)
);
INSERT INTO intro_settings (id) VALUES (1);

-- One intro or outro, with the piece of fingerprint that finds it in a video.
CREATE TABLE intros (
    id BIGSERIAL PRIMARY KEY,
    kind VARCHAR(10) NOT NULL,
    -- A rejected intro is kept: its ranges are not used, and it is not detected again
    status VARCHAR(10) NOT NULL DEFAULT 'active',
    name VARCHAR(100) NOT NULL DEFAULT '',
    -- Seconds added to the start and to the end of its automatic ranges by an administrator
    start_offset DOUBLE PRECISION NOT NULL DEFAULT 0,
    end_offset DOUBLE PRECISION NOT NULL DEFAULT 0,
    length DOUBLE PRECISION NOT NULL,
    match_type VARCHAR(10) NOT NULL,
    -- Raw little-endian items (as scenes.audio_fingerprint), and the time of the first frame
    -- after the start of the intro
    audio_fingerprint BYTEA,
    visual_fingerprint BYTEA,
    visual_lead DOUBLE PRECISION NOT NULL DEFAULT 0,
    -- Scene it was detected in, preferred to preview it
    reference_scene_id BIGINT REFERENCES scenes(id) ON DELETE SET NULL,
    reviewed_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_intros_kind CHECK (kind IN ('intro', 'outro')),
    CONSTRAINT chk_intros_status CHECK (status IN ('active', 'rejected')),
    CONSTRAINT chk_intros_match_type CHECK (match_type IN ('audio', 'visual', 'both')),
    CONSTRAINT chk_intros_length CHECK (length > 0)
);
CREATE INDEX idx_intros_kind_status ON intros (kind, status);

-- Where the intro and the outro of a scene are. The manual row, written by an administrator, wins
-- over the automatic one and is never touched by an analysis; removed: the scene has none.
CREATE TABLE scene_intro_ranges (
    scene_id BIGINT NOT NULL REFERENCES scenes(id) ON DELETE CASCADE,
    kind VARCHAR(10) NOT NULL,
    source VARCHAR(10) NOT NULL,
    intro_id BIGINT REFERENCES intros(id) ON DELETE CASCADE,
    start_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    end_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    removed BOOLEAN NOT NULL DEFAULT FALSE,
    set_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (scene_id, kind, source),
    CONSTRAINT chk_scene_intro_ranges_kind CHECK (kind IN ('intro', 'outro')),
    CONSTRAINT chk_scene_intro_ranges_source CHECK ((source = 'auto' AND intro_id IS NOT NULL AND NOT removed) OR (source = 'manual' AND intro_id IS NULL)),
    CONSTRAINT chk_scene_intro_ranges_range CHECK (removed OR (start_seconds >= 0 AND end_seconds > start_seconds))
);
CREATE INDEX idx_scene_intro_ranges_intro_id ON scene_intro_ranges (intro_id, scene_id) WHERE intro_id IS NOT NULL;

-- What the player does during an intro, per account: show a button, skip by itself, or nothing.
ALTER TABLE user_settings ADD COLUMN skip_intro_mode VARCHAR(10) NOT NULL DEFAULT 'button';
ALTER TABLE user_settings ADD CONSTRAINT chk_user_settings_skip_intro_mode CHECK (skip_intro_mode IN ('button', 'auto', 'off'));
