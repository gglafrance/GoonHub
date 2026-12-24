-- PMV generator (docs/PMV.md): a PMV is a music video made of short excerpts of scenes cut on
-- the beat of a track the user uploaded.

-- Instance settings (one row). Limits of 0 mean no limit.
CREATE TABLE pmv_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1,
    enabled BOOLEAN NOT NULL DEFAULT true,
    -- Largest file and longest music accepted at the upload
    max_track_mb INTEGER NOT NULL DEFAULT 150,
    max_track_minutes INTEGER NOT NULL DEFAULT 15,
    -- Per account
    max_projects_per_user INTEGER NOT NULL DEFAULT 50,
    max_storage_mb_per_user INTEGER NOT NULL DEFAULT 1000,
    max_cuts_per_project INTEGER NOT NULL DEFAULT 1500,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_pmv_settings_single CHECK (id = 1),
    CONSTRAINT chk_pmv_settings_track CHECK (max_track_mb BETWEEN 1 AND 2000 AND max_track_minutes BETWEEN 1 AND 60),
    CONSTRAINT chk_pmv_settings_limits CHECK (max_projects_per_user >= 0 AND max_storage_mb_per_user >= 0
        AND max_cuts_per_project BETWEEN 10 AND 10000)
);
INSERT INTO pmv_settings (id) VALUES (1);

-- The music of each account. The file is GoonHub's own copy (pmv.music_dir), never a media.
CREATE TABLE pmv_tracks (
    id BIGSERIAL PRIMARY KEY,
    uuid UUID NOT NULL,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(200) NOT NULL,
    filename VARCHAR(80) NOT NULL,
    size_bytes BIGINT NOT NULL DEFAULT 0,
    -- Seconds
    duration DOUBLE PRECISION NOT NULL,
    -- Result of the beat detection (pkg/beat Analysis), done once
    analysis JSONB NOT NULL,
    -- The beat grid and sections in use: the detected ones or the user's corrections
    rhythm JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_pmv_tracks_name CHECK (length(btrim(name)) > 0),
    CONSTRAINT chk_pmv_tracks_duration CHECK (duration > 0)
);
CREATE UNIQUE INDEX idx_pmv_tracks_uuid ON pmv_tracks (uuid);
CREATE INDEX idx_pmv_tracks_user ON pmv_tracks (user_id, created_at DESC);

CREATE TABLE pmv_projects (
    id BIGSERIAL PRIMARY KEY,
    uuid UUID NOT NULL,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    -- A track used by a project is not deleted (checked at the end of the statement, so that
    -- deleting an account removes both)
    track_id BIGINT NOT NULL REFERENCES pmv_tracks(id),
    name VARCHAR(100) NOT NULL,
    -- Audience, as for the playlists (docs/SOCIAL.md)
    visibility VARCHAR(10) NOT NULL DEFAULT 'private',
    -- Where the excerpts come from: [{kind: markers|playlist|actor|tag|picked, ...}]
    sources JSONB NOT NULL DEFAULT '[]',
    -- internal/pmv Settings: seed, pace, order, mix, effects...
    settings JSONB NOT NULL DEFAULT '{}',
    -- The edit, enough to render a file: [{id, scene_id, src_in, src_out, start, end, ...}]
    cuts JSONB NOT NULL DEFAULT '[]',
    cut_count INTEGER NOT NULL DEFAULT 0,
    -- Distinct scenes of the cuts, in order of appearance (covers, broken cuts)
    scene_ids BIGINT[] NOT NULL DEFAULT '{}',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_pmv_projects_name CHECK (length(btrim(name)) > 0),
    CONSTRAINT chk_pmv_projects_visibility CHECK (visibility IN ('private', 'friends', 'mutuals', 'followers', 'public')),
    CONSTRAINT chk_pmv_projects_json CHECK (jsonb_typeof(sources) = 'array' AND jsonb_typeof(settings) = 'object'
        AND jsonb_typeof(cuts) = 'array')
);
CREATE UNIQUE INDEX idx_pmv_projects_uuid ON pmv_projects (uuid);
CREATE INDEX idx_pmv_projects_user ON pmv_projects (user_id, updated_at DESC);
CREATE INDEX idx_pmv_projects_track ON pmv_projects (track_id);
CREATE INDEX idx_pmv_projects_shared ON pmv_projects (updated_at DESC) WHERE visibility <> 'private';
