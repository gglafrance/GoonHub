// Pure logic of the torrent list (pages/torrents/index.vue, stores/torrents.ts): states,
// filters, sorting, selection and the merge of the live events. Tests in
// web/tests/torrentList.test.ts.
import type { TorrentListItem, TorrentUpdatedEvent } from '~/types/torrents';

/** Live events of the integration (docs/TORRENTS.md), all sent to torrents:view holders. */
export const TORRENT_STATUS_EVENT = 'torrent:status';
export const TORRENT_UPDATED_EVENT = 'torrent:updated';
export const TORRENT_ADDED_EVENT = 'torrent:added';
export const TORRENT_REMOVED_EVENT = 'torrent:removed';
export const TORRENT_COMPLETED_EVENT = 'torrent:completed';
export const TORRENT_RESYNC_EVENT = 'torrent:resync';
export const TORRENT_TRANSFER_EVENT = 'torrent:transfer';

/**
 * Every torrent event dispatched to onSSEEvent listeners (composables/useSSE.ts). A feature
 * sending its own torrent:* event adds it here AND in public/workers/sse-worker.js.
 */
export const TORRENT_SSE_EVENTS: readonly string[] = [
    TORRENT_STATUS_EVENT,
    TORRENT_UPDATED_EVENT,
    TORRENT_ADDED_EVENT,
    TORRENT_REMOVED_EVENT,
    TORRENT_COMPLETED_EVENT,
    TORRENT_RESYNC_EVENT,
    TORRENT_TRANSFER_EVENT,
    // ops feature (utils/torrentHealth.ts)
    'torrent:error',
    'torrent:imported',
    'torrent:disk_guard',
    'torrent:health',
    'torrent:throttle',
];

export type TorrentStateGroup =
    | 'downloading'
    | 'seeding'
    | 'stopped'
    | 'checking'
    | 'queued'
    | 'errored'
    | 'metadata'
    | 'moving'
    | 'unknown';

/** Group of a qBittorrent state (qBittorrent 5 stopped* and older paused* states). */
export function torrentStateGroup(state: string): TorrentStateGroup {
    switch (state) {
        case 'downloading':
        case 'forcedDL':
        case 'stalledDL':
        case 'allocating':
            return 'downloading';
        case 'uploading':
        case 'forcedUP':
        case 'stalledUP':
            return 'seeding';
        case 'pausedDL':
        case 'pausedUP':
        case 'stoppedDL':
        case 'stoppedUP':
            return 'stopped';
        case 'checkingDL':
        case 'checkingUP':
        case 'checkingResumeData':
            return 'checking';
        case 'queuedDL':
        case 'queuedUP':
            return 'queued';
        case 'error':
        case 'missingFiles':
            return 'errored';
        case 'metaDL':
        case 'forcedMetaDL':
            return 'metadata';
        case 'moving':
            return 'moving';
        default:
            return 'unknown';
    }
}

const STATE_LABELS: Record<string, string> = {
    downloading: 'Downloading',
    forcedDL: 'Downloading (forced)',
    stalledDL: 'Stalled',
    allocating: 'Allocating',
    uploading: 'Seeding',
    forcedUP: 'Seeding (forced)',
    stalledUP: 'Seeding',
    pausedDL: 'Stopped',
    stoppedDL: 'Stopped',
    pausedUP: 'Completed',
    stoppedUP: 'Completed',
    checkingDL: 'Checking',
    checkingUP: 'Checking',
    checkingResumeData: 'Checking resume data',
    queuedDL: 'Queued',
    queuedUP: 'Queued for seeding',
    error: 'Error',
    missingFiles: 'Missing files',
    metaDL: 'Fetching metadata',
    forcedMetaDL: 'Fetching metadata',
    moving: 'Moving',
};

/** Human label of a state. */
export function torrentStateLabel(state: string, removed = false): string {
    if (removed) return 'Removed';
    return STATE_LABELS[state] ?? (state || 'Unknown');
}

/** Token classes of the state badge. */
export function torrentStateClasses(state: string, removed = false): string {
    if (removed) return 'border-border text-dim bg-white/5';
    switch (torrentStateGroup(state)) {
        case 'downloading':
        case 'metadata':
            return 'border-lava/30 bg-lava/10 text-lava';
        case 'seeding':
            return 'border-emerald/30 bg-emerald/10 text-emerald';
        case 'errored':
            return 'border-red-500/30 bg-red-500/10 text-red-400';
        case 'checking':
        case 'moving':
        case 'queued':
            return 'border-amber-500/30 bg-amber-500/10 text-amber-400';
        default:
            return 'border-border text-muted bg-white/5';
    }
}

export type TorrentFilterState =
    | 'all'
    | 'downloading'
    | 'seeding'
    | 'completed'
    | 'stopped'
    | 'active'
    | 'errored'
    | 'checking';

export const TORRENT_FILTER_STATES: { id: TorrentFilterState; label: string }[] = [
    { id: 'all', label: 'All' },
    { id: 'downloading', label: 'Downloading' },
    { id: 'seeding', label: 'Seeding' },
    { id: 'completed', label: 'Completed' },
    { id: 'stopped', label: 'Stopped' },
    { id: 'active', label: 'Active' },
    { id: 'errored', label: 'Errored' },
    { id: 'checking', label: 'Checking' },
];

export type TorrentLinkFilter = 'all' | 'linked' | 'partial' | 'unlinked';

export interface TorrentFilters {
    state: TorrentFilterState;
    category: string | null; // null = any, '' = without category
    tag: string | null;
    tracker: string | null;
    text: string;
    link: TorrentLinkFilter;
}

export function defaultTorrentFilters(): TorrentFilters {
    return { state: 'all', category: null, tag: null, tracker: null, text: '', link: 'all' };
}

/** Whether a torrent matches the state filter. */
export function matchesStateFilter(t: TorrentListItem, state: TorrentFilterState): boolean {
    const group = torrentStateGroup(t.state);
    switch (state) {
        case 'all':
            return true;
        case 'downloading':
            return group === 'downloading' || group === 'metadata' || t.state === 'queuedDL';
        case 'seeding':
            return group === 'seeding' || t.state === 'queuedUP';
        case 'completed':
            return t.progress >= 1;
        case 'stopped':
            return group === 'stopped';
        case 'active':
            return t.dlspeed > 0 || t.upspeed > 0;
        case 'errored':
            return group === 'errored';
        case 'checking':
            return group === 'checking';
    }
}

/** Whether a torrent matches every filter. */
export function matchesTorrentFilters(t: TorrentListItem, f: TorrentFilters): boolean {
    if (!matchesStateFilter(t, f.state)) return false;
    if (f.category !== null && t.category !== f.category) return false;
    if (f.tag !== null && !(f.tag === '' ? t.tags.length === 0 : t.tags.includes(f.tag))) {
        return false;
    }
    if (f.tracker !== null && t.tracker_host !== f.tracker) return false;
    if (f.link !== 'all') {
        const linked = t.linked_count;
        if (f.link === 'linked' && (linked === 0 || linked < t.file_count)) return false;
        if (f.link === 'partial' && (linked === 0 || linked >= t.file_count)) return false;
        if (f.link === 'unlinked' && linked > 0) return false;
    }
    const text = f.text.trim().toLowerCase();
    if (text) {
        const hay = `${t.name} ${t.torrent_id} ${t.info_hash_v1} ${t.category} ${t.tags.join(' ')}`;
        if (!text.split(/\s+/).every((w) => hay.toLowerCase().includes(w))) return false;
    }
    return true;
}

export type TorrentSortKey =
    | 'added'
    | 'name'
    | 'size'
    | 'progress'
    | 'ratio'
    | 'dlspeed'
    | 'upspeed'
    | 'state'
    | 'seeding_time';

export const TORRENT_SORT_KEYS: { id: TorrentSortKey; label: string; needsSize?: boolean }[] = [
    { id: 'added', label: 'Added' },
    { id: 'name', label: 'Name' },
    { id: 'size', label: 'Size', needsSize: true },
    { id: 'progress', label: 'Progress' },
    { id: 'ratio', label: 'Ratio' },
    { id: 'dlspeed', label: 'Download speed' },
    { id: 'upspeed', label: 'Upload speed' },
    { id: 'state', label: 'State' },
    { id: 'seeding_time', label: 'Seeding time' },
];

function sortValue(t: TorrentListItem, key: TorrentSortKey): number | string {
    switch (key) {
        case 'added':
            return t.added_at ? Date.parse(t.added_at) : 0;
        case 'name':
            return t.name.toLowerCase();
        case 'size':
            return t.size ?? 0;
        case 'progress':
            return t.progress;
        case 'ratio':
            return t.ratio;
        case 'dlspeed':
            return t.dlspeed;
        case 'upspeed':
            return t.upspeed;
        case 'state':
            return torrentStateLabel(t.state, t.removed);
        case 'seeding_time':
            return t.seeding_time;
    }
}

/** Sorted copy (ties broken by id, newest first). */
export function sortTorrents(
    items: readonly TorrentListItem[],
    key: TorrentSortKey,
    desc: boolean,
): TorrentListItem[] {
    const dir = desc ? -1 : 1;
    return [...items].sort((a, b) => {
        const va = sortValue(a, key);
        const vb = sortValue(b, key);
        if (va < vb) return -dir;
        if (va > vb) return dir;
        return b.id - a.id;
    });
}

/**
 * Applies a torrent:updated event to the list (keyed by torrent_id): each changed torrent is
 * replaced by an updated copy. Returns the number of known torrents updated; unknown torrents
 * are not added (torrent:added reloads the list).
 */
export function applyTorrentUpdate(
    byId: Map<string, TorrentListItem>,
    event: TorrentUpdatedEvent,
): number {
    let updated = 0;
    for (const live of event.torrents ?? []) {
        const old = byId.get(live.torrent_id);
        if (!old) continue;
        // a new object: row components re-render for the changed torrents only
        const t: TorrentListItem = { ...old };
        byId.set(live.torrent_id, t);
        t.name = live.name;
        t.state = live.state;
        t.progress = live.progress;
        t.dlspeed = live.dlspeed;
        t.upspeed = live.upspeed;
        t.eta = live.eta;
        t.ratio = live.ratio;
        t.num_seeds = live.num_seeds;
        t.num_leechs = live.num_leechs;
        t.category = live.category;
        t.tags = live.tags ?? [];
        t.seeding_time = live.seeding_time;
        t.availability = live.availability;
        if (live.completion_on > 0)
            t.completed_at = new Date(live.completion_on * 1000).toISOString();
        if (live.id) t.id = live.id;
        t.live = true;
        t.removed = false;
        const sizes = event.sizes?.[live.torrent_id];
        if (sizes) {
            t.size = sizes.size;
            t.total_size = sizes.total_size;
            t.downloaded = sizes.downloaded;
            t.uploaded = sizes.uploaded;
            t.amount_left = sizes.amount_left;
        }
        updated++;
    }
    return updated;
}

/**
 * Selection after a click on a row: a plain click toggles the row, a shift-click selects the
 * range from the anchor (ids in display order).
 */
export function selectRange(
    selected: ReadonlySet<number>,
    order: readonly number[],
    anchor: number | null,
    target: number,
    shift: boolean,
): Set<number> {
    const out = new Set(selected);
    const a = anchor === null ? -1 : order.indexOf(anchor);
    const b = order.indexOf(target);
    if (shift && a >= 0 && b >= 0) {
        const [from, to] = a < b ? [a, b] : [b, a];
        for (let i = from; i <= to; i++) out.add(order[i]!);
        return out;
    }
    if (out.has(target)) out.delete(target);
    else out.add(target);
    return out;
}

/** Human ETA (qBittorrent sends 8640000 for "infinity"). */
export function formatEta(seconds: number): string {
    if (!Number.isFinite(seconds) || seconds <= 0 || seconds >= 8640000) return '';
    const d = Math.floor(seconds / 86400);
    const h = Math.floor((seconds % 86400) / 3600);
    const m = Math.floor((seconds % 3600) / 60);
    if (d > 0) return `${d}d ${h}h`;
    if (h > 0) return `${h}h ${m}m`;
    if (m > 0) return `${m}m`;
    return `${Math.floor(seconds)}s`;
}

/** Human speed in bytes/s. */
export function formatSpeed(bytesPerSecond: number): string {
    if (!bytesPerSecond || bytesPerSecond <= 0) return '';
    const units = ['B/s', 'KiB/s', 'MiB/s', 'GiB/s'];
    let v = bytesPerSecond;
    let i = 0;
    while (v >= 1024 && i < units.length - 1) {
        v /= 1024;
        i++;
    }
    return `${v >= 100 || i === 0 ? Math.round(v) : v.toFixed(1)} ${units[i]}`;
}

/** Ratio with two decimals (qBittorrent caps at 9999.99... shown as infinity). */
export function formatRatio(ratio: number): string {
    if (!Number.isFinite(ratio) || ratio < 0) return '-';
    if (ratio >= 9999) return 'inf';
    return ratio.toFixed(2);
}
