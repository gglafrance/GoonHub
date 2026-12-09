-- Phases that were set to run after the integrity phase go back to manual
UPDATE trigger_config SET trigger_type = 'manual', after_phase = NULL WHERE after_phase = 'integrity';

DELETE FROM trigger_config WHERE phase = 'integrity';
DELETE FROM retry_config WHERE phase = 'integrity';
DELETE FROM job_phase_schedules WHERE phase = 'integrity';

ALTER TABLE job_phase_schedules DROP CONSTRAINT IF EXISTS valid_phase_schedule_phase;
ALTER TABLE job_phase_schedules ADD CONSTRAINT valid_phase_schedule_phase
  CHECK (phase IN ('metadata', 'thumbnail', 'sprites', 'animated_thumbnails', 'fingerprint'));

ALTER TABLE retry_config DROP CONSTRAINT IF EXISTS valid_retry_phase;
ALTER TABLE retry_config ADD CONSTRAINT valid_retry_phase
  CHECK (phase IN ('metadata', 'thumbnail', 'sprites', 'animated_thumbnails', 'fingerprint', 'scan'));

ALTER TABLE trigger_config DROP CONSTRAINT IF EXISTS valid_after_phase;
ALTER TABLE trigger_config ADD CONSTRAINT valid_after_phase
  CHECK (after_phase IS NULL OR after_phase IN ('metadata', 'thumbnail', 'sprites', 'animated_thumbnails', 'fingerprint'));

ALTER TABLE trigger_config DROP CONSTRAINT IF EXISTS valid_phase;
ALTER TABLE trigger_config ADD CONSTRAINT valid_phase
  CHECK (phase IN ('metadata', 'thumbnail', 'sprites', 'animated_thumbnails', 'fingerprint', 'scan'));

ALTER TABLE pool_config DROP COLUMN IF EXISTS integrity_workers;

DROP TABLE IF EXISTS scene_integrity_checks;
