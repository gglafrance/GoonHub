// Integrity check of the media files (docs/INTEGRITY_CHECK.md): labels, colors and the small
// pieces of logic of Settings > Health > Corrupt files and the watch page integrity panel.

import type {
    IntegrityFilter,
    IntegrityItem,
    IntegrityMode,
    IntegrityRunResult,
    IntegrityScope,
    IntegrityStatus,
    IntegritySummary,
} from '~/types/integrity';

/** Live event of a finished check: `{scene_id, status, mode, error_count}` (integrity:view) */
export const INTEGRITY_SSE_EVENT = 'scene:integrity_complete';

export const INTEGRITY_STATUSES: IntegrityStatus[] = ['ok', 'warning', 'corrupt', 'unreadable'];

const STATUS_LABELS: Record<IntegrityStatus, string> = {
    ok: 'OK',
    warning: 'Warning',
    corrupt: 'Corrupt',
    unreadable: 'Unreadable',
};

const STATUS_ICONS: Record<IntegrityStatus, string> = {
    ok: 'heroicons:check-circle',
    warning: 'heroicons:exclamation-triangle',
    corrupt: 'heroicons:x-circle',
    unreadable: 'heroicons:no-symbol',
};

// Theme tokens only (per-account themes): emerald, amber, lava, dim
const STATUS_CLASSES: Record<IntegrityStatus, string> = {
    ok: 'border-emerald/30 bg-emerald/10 text-emerald',
    warning: 'border-amber-500/30 bg-amber-500/10 text-amber-400',
    corrupt: 'border-lava/30 bg-lava/10 text-lava',
    unreadable: 'border-lava/30 bg-lava/5 text-lava/80',
};

const UNCHECKED_CLASS = 'border-white/10 bg-white/5 text-dim';

export function integrityStatusLabel(status: IntegrityStatus | null | undefined): string {
    return status ? STATUS_LABELS[status] : 'Not checked';
}

export function integrityStatusIcon(status: IntegrityStatus | null | undefined): string {
    return status ? STATUS_ICONS[status] : 'heroicons:question-mark-circle';
}

export function integrityStatusClass(status: IntegrityStatus | null | undefined): string {
    return status ? STATUS_CLASSES[status] : UNCHECKED_CLASS;
}

/** What an item shows as its state: its status, unless the file changed since (stale) */
export function integrityItemState(item: Pick<IntegrityItem, 'status' | 'file_changed'>): {
    label: string;
    icon: string;
    cls: string;
    stale: boolean;
} {
    const stale = item.status !== null && item.file_changed;
    return {
        label: stale
            ? `${integrityStatusLabel(item.status)} (file changed)`
            : integrityStatusLabel(item.status),
        icon: integrityStatusIcon(item.status),
        cls: stale ? UNCHECKED_CLASS : integrityStatusClass(item.status),
        stale,
    };
}

export const INTEGRITY_MODES: { value: IntegrityMode; label: string; hint: string }[] = [
    { value: 'quick', label: 'Quick', hint: 'Probe and a few decoded windows, with the last 30 s' },
    { value: 'full', label: 'Full', hint: 'Decode the whole file (slow: about duration / 8)' },
];

export const INTEGRITY_SCOPES: { value: IntegrityScope; label: string; hint: string }[] = [
    { value: 'missing', label: 'Not checked', hint: 'Never checked, or the file changed since' },
    { value: 'non_ok', label: 'Not OK', hint: 'Last check gave a warning, corrupt or unreadable' },
    {
        value: 'suspect',
        label: 'Suspects',
        hint: 'Not checked, processing failed with a corruption error',
    },
    { value: 'all', label: 'Everything', hint: 'Every scene of the library again' },
];

/** One clickable count of the summary */
export interface IntegrityChip {
    filter: IntegrityFilter;
    label: string;
    count: number;
    cls: string;
}

/** The counts of the summary, in display order (ok last: the problems first) */
export function integrityChips(summary: IntegritySummary): IntegrityChip[] {
    return [
        {
            filter: 'corrupt',
            label: 'Corrupt',
            count: summary.counts.corrupt ?? 0,
            cls: STATUS_CLASSES.corrupt,
        },
        {
            filter: 'unreadable',
            label: 'Unreadable',
            count: summary.counts.unreadable ?? 0,
            cls: STATUS_CLASSES.unreadable,
        },
        {
            filter: 'warning',
            label: 'Warning',
            count: summary.counts.warning ?? 0,
            cls: STATUS_CLASSES.warning,
        },
        {
            filter: 'suspect',
            label: 'Suspects',
            count: summary.suspect,
            cls: 'border-amber-500/20 bg-amber-500/5 text-amber-300',
        },
        {
            filter: 'unchecked',
            label: 'Not checked',
            count: summary.unchecked,
            cls: UNCHECKED_CLASS,
        },
        { filter: 'changed', label: 'File changed', count: summary.changed, cls: UNCHECKED_CLASS },
        { filter: 'ok', label: 'OK', count: summary.counts.ok ?? 0, cls: STATUS_CLASSES.ok },
    ];
}

/** Share of the live scenes checked and current, 0-100 */
export function integrityCoverage(summary: IntegritySummary): number {
    if (!summary.total_scenes) return 0;
    const checked = summary.total_scenes - summary.unchecked;
    return Math.round((checked / summary.total_scenes) * 100);
}

/** Query string of the list */
export function integrityQueryString(
    filter: IntegrityFilter,
    q: string,
    page: number,
    limit: number,
): string {
    const params = new URLSearchParams();
    if (filter) params.set('status', filter);
    const query = q.trim();
    if (query) params.set('q', query);
    params.set('page', String(page));
    params.set('limit', String(limit));
    return params.toString();
}

/** Message after a run was queued */
export function integrityRunMessage(res: IntegrityRunResult): string {
    if (res.targets === 0) return 'Nothing to check in this scope';
    let text = `${res.submitted} ${res.mode} check${res.submitted === 1 ? '' : 's'} queued`;
    if (res.errors) text += `, ${res.errors} failed`;
    return text;
}

/** "1.2 s", "3 min 4 s" */
export function formatCheckDuration(ms: number | null | undefined): string {
    if (ms === null || ms === undefined) return '';
    if (ms < 1000) return `${ms} ms`;
    const s = ms / 1000;
    if (s < 60) return `${s.toFixed(1)} s`;
    const m = Math.floor(s / 60);
    return `${m} min ${Math.round(s % 60)} s`;
}

/** Toggles an ID in a selection (returns a new set) */
export function toggleIntegritySelection(selected: Set<number>, id: number): Set<number> {
    const next = new Set(selected);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    return next;
}
