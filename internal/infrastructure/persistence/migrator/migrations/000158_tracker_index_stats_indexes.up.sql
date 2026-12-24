-- The counts of an indexed tracker (torrents, read details, queued details, excluded) are asked by
-- every search and polled by the settings page: the small groups get their own partial index, the
-- total comes from idx_tracker_torrents_account_added (index only)
CREATE INDEX IF NOT EXISTS idx_tracker_torrents_with_details ON tracker_torrents (account_id)
    WHERE details_fetched_at IS NOT NULL AND NOT excluded;
CREATE INDEX IF NOT EXISTS idx_tracker_torrents_excluded ON tracker_torrents (account_id) WHERE excluded;
