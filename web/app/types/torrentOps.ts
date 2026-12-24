// Types of the torrent ops feature (docs/TORRENTS.md, "Health, bulk actions, disk guard,
// throttling, notifications").
import type { TorrentShareLimits } from '~/types/torrents';

export type TorrentHealthKind =
    | 'errored'
    | 'missing_files'
    | 'not_imported'
    | 'stalled'
    | 'unmapped'
    | 'auto_tmm'
    | 'orphans';

export type TorrentRepairAction = 'deselect_missing' | 'stop' | 'recheck' | 'reannounce' | 'import';

export interface TorrentDiskPath {
    storage_path_id: number;
    name: string;
    read_only: boolean;
    free: number;
    total: number;
    reserve: number;
    error?: string;
    low_space: boolean;
    guard_stopped: number;
}

export interface TorrentDiskStatus {
    paths: TorrentDiskPath[] | null;
    auto_pick: boolean;
    suggested_storage_path_id: number | null;
    refuse_add: boolean;
    reserve: number;
    guard_enabled: boolean;
    guard_stop_below: number;
    guard_resume_above: number;
    guard_stopped: number;
}

export interface TorrentOrphanSummary {
    scanned_at: string;
    duration_ms: number;
    entries: number;
    truncated: boolean;
    size?: number;
}

export interface TorrentHealthSummary {
    running: boolean;
    checked_at: string | null;
    duration_ms: number;
    errors: string[];
    counts: Record<TorrentHealthKind, number>;
    missing_torrents: number;
    orphans: TorrentOrphanSummary | null;
    interval_minutes: number;
    stall_minutes: number;
    orphan_interval_hours: number;
    disk?: TorrentDiskStatus;
}

export interface TorrentHealthItem {
    key: string;
    kind: TorrentHealthKind;
    id?: number;
    torrent_id?: string;
    name?: string;
    state?: string;
    file_index?: number;
    file?: string;
    detail?: string;
    since?: string;
    scene_id?: number;
    size?: number;
    local_path?: string;
}

export interface TorrentHealthItems {
    items: TorrentHealthItem[];
    total: number;
}

export interface TorrentItemResult {
    key: string;
    ok: boolean;
    error?: string;
}

export interface TorrentHealthRepairResponse {
    results: TorrentItemResult[];
    succeeded: number;
    failed: number;
}

export type TorrentBulkActionId =
    | 'start'
    | 'stop'
    | 'recheck'
    | 'reannounce'
    | 'set_category'
    | 'add_tags'
    | 'remove_tags'
    | 'share_limits'
    | 'remove';

export interface TorrentBulkRequest {
    action: TorrentBulkActionId;
    ids: number[];
    category?: string;
    tags?: string[];
    share_limits?: TorrentShareLimits;
    delete_files?: boolean;
    confirm?: boolean;
    expected_count?: number;
}

export interface TorrentBulkResult {
    id: number;
    name?: string;
    ok: boolean;
    error?: string;
}

export interface TorrentBulkResponse {
    action: TorrentBulkActionId;
    results: TorrentBulkResult[];
    succeeded: number;
    failed: number;
}

export interface TorrentNotifySettings {
    completed: boolean;
    imported: boolean;
    error: boolean;
    disk_guard: boolean;
}

export interface TorrentOpsConfig {
    health_interval_minutes: number;
    health_concurrency: number;
    stall_minutes: number;
    orphan_interval_hours: number;
    orphan_max_entries: number;
    disk_reserve_gib: number;
    disk_refuse_add: boolean;
    disk_auto_pick: boolean;
    disk_guard_enabled: boolean;
    disk_guard_stop_below_gib: number;
    disk_guard_resume_above_gib: number;
    disk_guard_interval_seconds: number;
    throttle_enabled: boolean;
    throttle_alt_dl_kib: number;
    throttle_alt_up_kib: number;
    throttle_idle_seconds: number;
    notify_completed: boolean;
    notify_imported: boolean;
    notify_error: boolean;
    notify_disk_guard: boolean;
}

export interface TorrentThrottleStatus {
    enabled: boolean;
    engaged: boolean;
    engaged_at?: string;
    suppressed: boolean;
    alt_on: boolean;
    scheduler_enabled: boolean;
    active_streams: number;
    last_stream_at?: string;
    error?: string;
}

export interface TorrentOpsSettingsResponse {
    settings: TorrentOpsConfig;
    defaults: TorrentOpsConfig;
    throttle: TorrentThrottleStatus;
    warning?: string;
}
