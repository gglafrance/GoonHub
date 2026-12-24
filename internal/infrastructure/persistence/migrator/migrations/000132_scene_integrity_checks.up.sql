-- Integrity check of the media files (docs/INTEGRITY_CHECK.md): one row per scene, the result
-- of the last check. The check only READS the file (ffprobe, then ffmpeg decoding to the null
-- muxer); nothing here ever modifies, moves or deletes a media file nor trashes a scene.
CREATE TABLE scene_integrity_checks (
    scene_id BIGINT PRIMARY KEY REFERENCES scenes(id) ON DELETE CASCADE,
    -- ok: decoded without error; warning: a few non-fatal decode errors or oddities;
    -- corrupt: truncated, undecodable, broken index; unreadable: the file cannot be opened
    status VARCHAR(16) NOT NULL,
    -- quick: probe + a few decoded windows (start, samples, end); full: the whole file decoded
    mode VARCHAR(8) NOT NULL,
    error_count INTEGER NOT NULL DEFAULT 0,
    -- First lines of the ffmpeg/ffprobe errors (the file path replaced), short summary first
    summary TEXT NOT NULL DEFAULT '',
    error_excerpt TEXT NOT NULL DEFAULT '',
    -- Seconds of media decoded (full mode: how far the decode went) and duration the container
    -- declares (0 when unknown)
    decoded_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    expected_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    -- The file at check time: a different size or modification time means "not checked"
    file_size BIGINT,
    file_mod_time TIMESTAMPTZ,
    checked_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    check_duration_ms BIGINT NOT NULL DEFAULT 0,
    CONSTRAINT chk_scene_integrity_status CHECK (status IN ('ok', 'warning', 'corrupt', 'unreadable')),
    CONSTRAINT chk_scene_integrity_mode CHECK (mode IN ('quick', 'full'))
);

CREATE INDEX idx_scene_integrity_checks_status_checked ON scene_integrity_checks (status, checked_at DESC);

-- The integrity phase: its own worker pool (1 by default), manual trigger by default (never
-- queued automatically unless an admin sets a trigger), retries and scheduling like the others.
ALTER TABLE pool_config ADD COLUMN integrity_workers INTEGER NOT NULL DEFAULT 1;

ALTER TABLE trigger_config DROP CONSTRAINT IF EXISTS valid_phase;
ALTER TABLE trigger_config ADD CONSTRAINT valid_phase
  CHECK (phase IN ('metadata', 'thumbnail', 'sprites', 'animated_thumbnails', 'fingerprint', 'integrity', 'scan'));

ALTER TABLE trigger_config DROP CONSTRAINT IF EXISTS valid_after_phase;
ALTER TABLE trigger_config ADD CONSTRAINT valid_after_phase
  CHECK (after_phase IS NULL OR after_phase IN ('metadata', 'thumbnail', 'sprites', 'animated_thumbnails', 'fingerprint', 'integrity'));

ALTER TABLE retry_config DROP CONSTRAINT IF EXISTS valid_retry_phase;
ALTER TABLE retry_config ADD CONSTRAINT valid_retry_phase
  CHECK (phase IN ('metadata', 'thumbnail', 'sprites', 'animated_thumbnails', 'fingerprint', 'integrity', 'scan'));

ALTER TABLE job_phase_schedules DROP CONSTRAINT IF EXISTS valid_phase_schedule_phase;
ALTER TABLE job_phase_schedules ADD CONSTRAINT valid_phase_schedule_phase
  CHECK (phase IN ('metadata', 'thumbnail', 'sprites', 'animated_thumbnails', 'fingerprint', 'integrity'));

INSERT INTO trigger_config (phase, trigger_type) VALUES ('integrity', 'manual')
  ON CONFLICT DO NOTHING;

-- A corrupt file is a result, not a job failure: a failed integrity job is a system error
-- (timeout, ffmpeg missing), retried once.
INSERT INTO retry_config (phase, max_retries, initial_delay_seconds, max_delay_seconds, backoff_factor)
  VALUES ('integrity', 1, 60, 600, 2.0)
  ON CONFLICT DO NOTHING;

-- Lowest priority: checks only use the slots the other phases leave
INSERT INTO job_phase_schedules (phase, priority) VALUES ('integrity', 5)
  ON CONFLICT DO NOTHING;
