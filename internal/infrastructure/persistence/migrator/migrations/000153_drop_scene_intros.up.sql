-- Skip intro is removed: its tables (migration 147), its analysis, its setting per account and its
-- permissions (the startup sync leaves permissions unknown to the code alone; the grants follow).
DROP TABLE IF EXISTS scene_intro_ranges;
DROP TABLE IF EXISTS intros;
DROP TABLE IF EXISTS intro_settings;
ALTER TABLE user_settings DROP CONSTRAINT IF EXISTS chk_user_settings_skip_intro_mode;
ALTER TABLE user_settings DROP COLUMN IF EXISTS skip_intro_mode;
DELETE FROM fingerprint_analysis_states WHERE kind = 'intros';
DELETE FROM fingerprint_analysis_runs WHERE kind = 'intros';
DELETE FROM permissions WHERE name IN ('intros:view', 'intros:manage');
