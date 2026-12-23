ALTER TABLE job_history RESET (fillfactor);
DROP INDEX IF EXISTS idx_job_history_remote_running;
CREATE INDEX IF NOT EXISTS idx_job_history_remote_lease_expiry ON job_history (lease_expires_at)
    WHERE status = 'running' AND worker_id IS NOT NULL;
