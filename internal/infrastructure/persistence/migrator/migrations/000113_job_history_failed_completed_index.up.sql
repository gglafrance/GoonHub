-- Recent failures by phase (job status header, every 3 s while a stream is open) and the
-- latest failed jobs: an index-only range scan of the failures of the window instead of
-- reading every failed row through idx_job_history_status.
CREATE INDEX idx_job_history_failed_completed ON job_history (completed_at) INCLUDE (phase) WHERE status = 'failed';
