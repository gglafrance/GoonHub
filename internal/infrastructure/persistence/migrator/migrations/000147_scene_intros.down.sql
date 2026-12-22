ALTER TABLE user_settings DROP CONSTRAINT IF EXISTS chk_user_settings_skip_intro_mode;
ALTER TABLE user_settings DROP COLUMN IF EXISTS skip_intro_mode;
DROP TABLE IF EXISTS scene_intro_ranges;
DROP TABLE IF EXISTS intros;
DROP TABLE IF EXISTS intro_settings;
DELETE FROM fingerprint_analysis_states WHERE kind = 'intros';
DELETE FROM fingerprint_analysis_runs WHERE kind = 'intros';
