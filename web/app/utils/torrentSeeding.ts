// Helpers of the seeding rotation, the seeding tab and the tracker dashboard
// (docs/TORRENTS.md, "Seeding policies, trackers and RSS"). Tests in
// web/tests/torrentSeeding.test.ts.
import type {
    TorrentSeedingPolicyInput,
    TrackerHistoryPoint,
    TorrentSeedingPolicy,
} from '~/types/torrentSeeding';

/** Why the rotation keeps a torrent seeding or stopped (planner reason codes). */
export const SEED_REASONS: Record<string, string> = {
    downloading: 'Downloading: the rotation never touches it',
    excluded: 'Excluded from the rotation',
    excluded_category: 'Its category is excluded by the policy',
    excluded_tag: 'One of its tags is excluded by the policy',
    error: 'In error in qBittorrent',
    missing_files: 'Files missing on disk',
    unregistered: 'The tracker does not know it any more',
    override_stopped: 'Stopped by hand: left alone until re-enabled',
    override_started: 'Started by hand: left alone until re-enabled',
    unmanaged: 'Started outside the rotation (counts against the caps)',
    pinned: 'Pinned: always seeded',
    policy_disabled: 'The policy of its tracker is turned off',
    max_seeding_time: 'Reached the maximum seeding time',
    satisfied: 'Targets met, and the policy does not keep such torrents',
    cooldown: 'Rotated out recently (cooldown)',
    idle: 'No upload for a while: rotated out',
    sticky: 'Started recently: kept for the minimum active time',
    selected_hnr: 'Below the minimum seeding time (hit-and-run protection)',
    selected_ratio: 'Below the target ratio',
    selected_extra: 'Targets met, seeding on a free slot',
    global_cap: 'Waiting: the global cap is reached',
    tracker_cap: 'Waiting: the cap of its tracker is reached',
    change_limit: 'Waiting: too many changes this run',
    unknown_state: 'Unknown state',
};

export function seedReasonLabel(reason: string): string {
    return SEED_REASONS[reason] ?? reason;
}

export const SEED_GROUPS: Record<string, string> = {
    hnr: 'Hit-and-run',
    ratio: 'Ratio',
    satisfied: 'Targets met',
};

/** Short duration: "3d 4h", "5h 12m", "42m", "0m". */
export function formatSeedDuration(seconds: number | null | undefined): string {
    if (seconds == null || !Number.isFinite(seconds) || seconds <= 0) return '0m';
    const d = Math.floor(seconds / 86400);
    const h = Math.floor((seconds % 86400) / 3600);
    const m = Math.floor((seconds % 3600) / 60);
    if (d > 0) return h > 0 ? `${d}d ${h}h` : `${d}d`;
    if (h > 0) return m > 0 ? `${h}h ${m}m` : `${h}h`;
    return `${m}m`;
}

/** Minutes as a duration ("4320" -> "3d"). */
export function formatMinutes(minutes: number | null | undefined): string {
    return formatSeedDuration((minutes ?? 0) * 60);
}

/** Fraction in [0, 1] of a value toward a target (1 when the target is 0). */
export function progressToward(value: number, target: number): number {
    if (!(target > 0)) return 1;
    return Math.max(0, Math.min(1, value / target));
}

/** A new policy for a tracker host, from the default one. */
export function newPolicyFrom(
    def: TorrentSeedingPolicy | undefined,
    host: string,
): TorrentSeedingPolicyInput {
    return {
        tracker_host: host,
        enabled: def?.enabled ?? true,
        min_seeding_minutes: def?.min_seeding_minutes ?? 4320,
        target_ratio: def?.target_ratio ?? 1,
        max_seeding_minutes: def?.max_seeding_minutes ?? null,
        max_active: 0,
        seed_satisfied: def?.seed_satisfied ?? true,
        idle_minutes: def?.idle_minutes ?? 360,
        cooldown_minutes: def?.cooldown_minutes ?? 1440,
        priority_order: [...(def?.priority_order ?? ['hnr', 'ratio', 'leechers', 'oldest'])],
        exclude_categories: [...(def?.exclude_categories ?? [])],
        exclude_tags: [...(def?.exclude_tags ?? [])],
    };
}

/** Splits a comma separated list ("a, b,,c" -> ["a", "b", "c"]). */
export function splitSeedingList(text: string): string[] {
    return text
        .split(',')
        .map((s) => s.trim())
        .filter((s) => s !== '');
}

export type TrackerMetric = 'ratio' | 'uploaded' | 'seeding' | 'hnr_risk' | 'torrents';

export interface ChartSeries {
    key: string;
    label: string;
    points: { x: string; y: number }[];
}

/** One series per tracker host of a metric, over every day of the history (gaps skipped). */
export function trackerSeries(
    history: TrackerHistoryPoint[],
    metric: TrackerMetric,
): ChartSeries[] {
    const byHost = new Map<string, { x: string; y: number }[]>();
    const sorted = [...history].sort((a, b) => a.day.localeCompare(b.day));
    for (const p of sorted) {
        const raw = p[metric];
        if (raw == null) continue;
        const host = p.tracker_host || '(no tracker)';
        if (!byHost.has(host)) byHost.set(host, []);
        byHost.get(host)!.push({ x: p.day, y: raw });
    }
    return [...byHost.entries()]
        .map(([host, points]) => ({ key: host, label: host, points }))
        .sort((a, b) => a.label.localeCompare(b.label));
}

/** Kind of a tracker issue, for the dashboard. */
export const TRACKER_ISSUES: Record<string, { label: string; tone: 'danger' | 'warning' }> = {
    unregistered: { label: 'Unregistered', tone: 'danger' },
    missing_files: { label: 'Missing files', tone: 'danger' },
    error: { label: 'Error', tone: 'danger' },
    tracker_error: { label: 'Tracker error', tone: 'warning' },
};
