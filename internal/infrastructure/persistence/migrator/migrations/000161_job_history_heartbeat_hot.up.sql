-- A remote worker renews the lease of its jobs every few seconds. With lease_expires_at in an
-- index, each renewal wrote a new version of the row in every index of the table. The running
-- remote jobs are few: an index of them is enough to find the expired ones.
DROP INDEX IF EXISTS idx_job_history_remote_lease_expiry;
CREATE INDEX IF NOT EXISTS idx_job_history_remote_running ON job_history (worker_id)
    WHERE status = 'running' AND worker_id IS NOT NULL;

-- Room in the new pages for the next version of a row (heartbeats, progress): without it the
-- version goes to another page and the indexes are written all the same.
ALTER TABLE job_history SET (fillfactor = 85);
