// Seeding rotation, per-torrent seeding state and tracker dashboard (docs/TORRENTS.md,
// "Seeding policies, trackers and RSS").
import type { TorrentShareLimits } from '~/types/torrents';

export interface TorrentSeedingSettings {
    enabled: boolean;
    interval_seconds: number;
    max_active: number;
    min_active_minutes: number;
    max_changes_per_run: number;
    managed_tag: string;
    tracker_check_minutes: number;
    snapshot_retention_days: number;
    log_retention_days: number;
    updated_at?: string;
}

export interface TorrentSeedingPolicy {
    id: number;
    /** '' = the default policy */
    tracker_host: string;
    enabled: boolean;
    min_seeding_minutes: number;
    target_ratio: number;
    max_seeding_minutes: number | null;
    max_active: number;
    seed_satisfied: boolean;
    idle_minutes: number;
    cooldown_minutes: number;
    priority_order: string[];
    exclude_categories: string[];
    exclude_tags: string[];
}

export type TorrentSeedingPolicyInput = Omit<TorrentSeedingPolicy, 'id'>;

export interface SeedCriterion {
    id: string;
    label: string;
}

export interface SeedRunSummary {
    at: string;
    dry_run: boolean;
    started: number;
    stopped: number;
    overrides: number;
    active_now: number;
    active_after: number;
    error?: string;
}

/** GET /admin/torrents/seeding */
export interface TorrentSeedingSettingsView {
    settings: TorrentSeedingSettings;
    policies: TorrentSeedingPolicy[];
    criteria: SeedCriterion[];
    last_run: SeedRunSummary | null;
    trackers: string[];
}

export interface SeedPlanItem {
    id: number;
    torrent_id: string;
    name: string;
    tracker_host: string;
    reason: string;
    group?: string;
}

export interface SeedOverrideChange extends SeedPlanItem {
    override: string;
}

export interface SeedTrackerPlan {
    tracker_host: string;
    policy_id: number;
    cap: number;
    active_now: number;
    active_after: number;
    candidates: number;
    hnr_needed: number;
    starts: number;
    stops: number;
}

export interface SeedPlan {
    start: SeedPlanItem[];
    stop: SeedPlanItem[];
    overrides: SeedOverrideChange[];
    trackers: SeedTrackerPlan[];
    cap: number;
    active_now: number;
    active_after: number;
}

/** GET /torrents/seeding/preview, POST /torrents/seeding/run */
export interface SeedRunResult {
    summary: SeedRunSummary;
    plan: SeedPlan;
}

export interface SeedDecision {
    active: boolean;
    desired: boolean;
    managed: boolean;
    action?: string;
    reason: string;
    group?: string;
    rank?: number;
    policy_id: number;
}

export interface TorrentSeedingState {
    torrent_id: number;
    pinned: boolean;
    excluded: boolean;
    override: '' | 'stopped' | 'started';
    override_at: string | null;
    last_action: '' | 'start' | 'stop';
    last_action_at: string | null;
    rotated_out_at: string | null;
}

export interface TorrentSeedingLogEntry {
    id: number;
    torrent_id: number | null;
    torrent_name: string;
    tracker_host: string;
    action: 'start' | 'stop' | 'override' | 'error';
    reason: string;
    user_id: number | null;
    created_at: string;
}

/** GET /torrents/:id/seeding */
export interface TorrentSeedingView {
    rotation_enabled: boolean;
    live: boolean;
    tracker_host: string;
    policy: TorrentSeedingPolicy;
    seeding_time: number;
    min_seeding_time: number;
    max_seeding_time: number | null;
    hnr_remaining: number;
    ratio: number;
    target_ratio: number;
    managed: boolean;
    managed_tag: string;
    state: TorrentSeedingState;
    decision: SeedDecision | null;
    tracker_message?: string;
    unregistered: boolean;
    share_limits: TorrentShareLimits;
    log: TorrentSeedingLogEntry[];
}

export interface TorrentSeedingUpdate {
    pinned?: boolean;
    excluded?: boolean;
    re_enable?: boolean;
}

export interface TorrentSeedingLogPage {
    entries: TorrentSeedingLogEntry[];
    total: number;
}

export interface TrackerTorrentRef {
    id: number;
    name: string;
    state: string;
    seeding_time: number;
    remaining?: number;
    kind?: 'unregistered' | 'tracker_error' | 'error' | 'missing_files';
    message?: string;
}

export interface TrackerStats {
    tracker_host: string;
    policy: {
        id: number;
        default: boolean;
        enabled: boolean;
        min_seeding_minutes: number;
        target_ratio: number;
        max_active: number;
    };
    torrents: number;
    complete: number;
    downloading: number;
    seeding: number;
    stopped: number;
    managed: number;
    total_size?: number;
    uploaded?: number;
    downloaded?: number;
    ratio: number | null;
    average_ratio: number;
    seeding_time_total: number;
    seeding_time_avg: number;
    seeding_time_median: number;
    met_minimum: number;
    hnr_risk: TrackerTorrentRef[];
    hnr_risk_count: number;
    issues: TrackerTorrentRef[];
    issue_count: number;
    urls?: string[];
}

export interface TrackerHistoryPoint {
    day: string;
    tracker_host: string;
    torrents: number;
    seeding: number;
    hnr_risk: number;
    seeding_time: number;
    ratio: number | null;
    uploaded?: number;
    downloaded?: number;
    total_size?: number;
}

/** GET /torrents/trackers */
export interface TrackerDashboard {
    trackers: TrackerStats[];
    history: TrackerHistoryPoint[];
    tracker_checked_at: string | null;
    synced_at: string | null;
    snapshot_retention_days: number;
    rotation_enabled: boolean;
    can_see_tracker_urls: boolean;
}
