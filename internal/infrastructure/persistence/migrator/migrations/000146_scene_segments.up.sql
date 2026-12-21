-- Compilation tracklists (docs/TRACKLISTS.md): the passages shared by two scenes, computed from
-- the fingerprints already stored. Independent of the duplicate groups, which keep one match
-- per scene.

-- Runtime settings (singleton).
CREATE TABLE segment_settings (
    id INTEGER PRIMARY KEY DEFAULT 1,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    -- Analyze a scene when its fingerprint completes. The rest of the library is only analyzed
    -- by a run started by an administrator.
    analyze_new BOOLEAN NOT NULL DEFAULT TRUE,
    audio_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    visual_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    min_audio_seconds DOUBLE PRECISION NOT NULL DEFAULT 6,
    min_visual_seconds DOUBLE PRECISION NOT NULL DEFAULT 10,
    -- Mean number of different bits tolerated (audio of 32, visual of 64)
    audio_max_bit_error DOUBLE PRECISION NOT NULL DEFAULT 8,
    visual_max_distance INTEGER NOT NULL DEFAULT 8,
    -- Hashes present in more scenes are ignored (music beds, common intros)
    max_hash_scenes INTEGER NOT NULL DEFAULT 30,
    -- A match covering this share of both scenes makes them copies, not an excerpt
    copy_coverage DOUBLE PRECISION NOT NULL DEFAULT 0.85,
    -- Label of the markers created from a tracklist (used when it exists or may be created)
    marker_label VARCHAR(100) NOT NULL DEFAULT 'Excerpt',
    -- Load of a library run: hashes per ClickHouse query, its threads, pause between batches
    batch_hashes INTEGER NOT NULL DEFAULT 600000,
    clickhouse_threads INTEGER NOT NULL DEFAULT 2,
    pause_ms INTEGER NOT NULL DEFAULT 1000,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_segment_settings_singleton CHECK (id = 1)
);
INSERT INTO segment_settings (id) VALUES (1);

-- One passage shared by two scenes, stored once with scene_a_id < scene_b_id (seconds).
CREATE TABLE scene_segments (
    id BIGSERIAL PRIMARY KEY,
    scene_a_id BIGINT NOT NULL REFERENCES scenes(id) ON DELETE CASCADE,
    scene_b_id BIGINT NOT NULL REFERENCES scenes(id) ON DELETE CASCADE,
    a_start DOUBLE PRECISION NOT NULL,
    a_end DOUBLE PRECISION NOT NULL,
    b_start DOUBLE PRECISION NOT NULL,
    b_end DOUBLE PRECISION NOT NULL,
    match_type VARCHAR(10) NOT NULL,
    confidence DOUBLE PRECISION NOT NULL,
    -- Hidden for good by an administrator: kept, and a new analysis does not add it again
    hidden_at TIMESTAMPTZ,
    hidden_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_scene_segments_ordered CHECK (scene_a_id < scene_b_id),
    CONSTRAINT chk_scene_segments_range CHECK (a_end > a_start AND b_end > b_start),
    CONSTRAINT chk_scene_segments_type CHECK (match_type IN ('audio', 'visual', 'both'))
);
CREATE INDEX idx_scene_segments_scene_a_id ON scene_segments (scene_a_id, scene_b_id);
CREATE INDEX idx_scene_segments_scene_b_id ON scene_segments (scene_b_id);
CREATE INDEX idx_scene_segments_hidden_at ON scene_segments (hidden_at DESC) WHERE hidden_at IS NOT NULL;

-- What an editor said a scene is, when the passages alone don't tell (or tell wrong): a
-- compilation, or not one. No row: decided from the passages and the scene type.
CREATE TABLE scene_compilation_flags (
    scene_id BIGINT PRIMARY KEY REFERENCES scenes(id) ON DELETE CASCADE,
    is_compilation BOOLEAN NOT NULL,
    set_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- State of a fingerprint analysis (kind) for a scene. fingerprint_at is the fingerprint that
-- was analyzed: a different one on the scene means the analysis is outdated.
CREATE TABLE fingerprint_analysis_states (
    kind VARCHAR(20) NOT NULL,
    scene_id BIGINT NOT NULL REFERENCES scenes(id) ON DELETE CASCADE,
    status VARCHAR(10) NOT NULL,
    fingerprint_at TIMESTAMPTZ,
    attempts INTEGER NOT NULL DEFAULT 0,
    error TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (kind, scene_id),
    CONSTRAINT chk_fingerprint_analysis_states_status CHECK (status IN ('pending', 'done', 'failed'))
);
CREATE INDEX idx_fingerprint_analysis_states_scene_id ON fingerprint_analysis_states (scene_id);
CREATE INDEX idx_fingerprint_analysis_states_pending ON fingerprint_analysis_states (kind, updated_at) WHERE status = 'pending';

-- The library run of each kind (one row, the last one), started, paused, resumed and cancelled
-- by an administrator. It is never started by the server.
CREATE TABLE fingerprint_analysis_runs (
    kind VARCHAR(20) PRIMARY KEY,
    status VARCHAR(12) NOT NULL,
    scope VARCHAR(10) NOT NULL,
    last_scene_id BIGINT NOT NULL DEFAULT 0,
    total INTEGER NOT NULL DEFAULT 0,
    processed INTEGER NOT NULL DEFAULT 0,
    failed INTEGER NOT NULL DEFAULT 0,
    found INTEGER NOT NULL DEFAULT 0,
    -- Working time, without the pauses asked by the administrator
    active_ms BIGINT NOT NULL DEFAULT 0,
    message TEXT NOT NULL DEFAULT '',
    started_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ,
    CONSTRAINT chk_fingerprint_analysis_runs_status CHECK (status IN ('running', 'paused', 'cancelled', 'completed')),
    CONSTRAINT chk_fingerprint_analysis_runs_scope CHECK (scope IN ('missing', 'all'))
);
