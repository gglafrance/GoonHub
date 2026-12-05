// Pure helpers of the link feature of the torrents (Library tab, Files badges, Add dialog,
// watch Source tab, Settings > Torrents > Library). Tests in web/tests/torrentLink.test.ts.
import type { TorrentAnnotation, TorrentAnnotationTone } from '~/types/torrents';
import type {
    TorrentAdoptionStatus,
    TorrentBackfillStatus,
    TorrentLibraryFile,
    TorrentLinkLevel,
    TorrentLinkSettings,
    TorrentLinkTask,
} from '~/types/torrentLink';

const METHOD_LABELS: Record<string, string> = {
    path: 'Path',
    pieces: 'Pieces',
    pieces_root: 'Merkle root',
    oshash: 'oshash',
    manual: 'Manual',
};

/** Short label of a link method ("Path", "Merkle root"...), the raw value if unknown. */
export function linkMethodLabel(method: string | null | undefined): string {
    if (!method) return '';
    return METHOD_LABELS[method] ?? method;
}

/**
 * Badge text of a link: the method with the piece verification level reached, e.g.
 * "Pieces (sampled)", "Path (full)", "oshash". Empty when not linked.
 */
export function linkBadgeLabel(
    method: string | null | undefined,
    level?: TorrentLinkLevel | null,
): string {
    const label = linkMethodLabel(method);
    if (!label) return '';
    return level ? `${label} (${level})` : label;
}

/** Explanation of a link (title of the badge). */
export function linkBadgeTitle(
    method: string | null | undefined,
    level?: TorrentLinkLevel | null,
): string {
    let base: string;
    switch (method) {
        case 'path':
            base = 'Linked by path: the torrent file is the library file';
            break;
        case 'pieces':
            base = 'Linked by comparing the torrent pieces with the library file';
            break;
        case 'pieces_root':
            base = 'Linked by the v2 Merkle root of the file (exact content match)';
            break;
        case 'oshash':
            base = 'Linked by oshash (size and sampled content)';
            break;
        case 'manual':
            base = 'Linked by hand';
            break;
        default:
            return 'Not linked';
    }
    if (level === 'full') return `${base}; every piece verified`;
    if (level === 'sampled') return `${base}; sampled pieces verified`;
    return base;
}

/** Badge tone of a link: verified content in green, the rest neutral. */
export function linkBadgeTone(
    method: string | null | undefined,
    level?: TorrentLinkLevel | null,
): TorrentAnnotationTone {
    if (!method) return 'info';
    if (level === 'full' || method === 'pieces_root') return 'success';
    if (level === 'sampled' || method === 'pieces') return 'success';
    return 'info';
}

/** Human duration of seeding (seconds): "3d 4h", "2h 5m", "12m", "0m". */
export function formatSeedingTime(seconds: number): string {
    if (!Number.isFinite(seconds) || seconds < 60) return '0m';
    const total = Math.floor(seconds);
    const y = Math.floor(total / (365 * 86400));
    const d = Math.floor((total % (365 * 86400)) / 86400);
    const h = Math.floor((total % 86400) / 3600);
    const m = Math.floor((total % 3600) / 60);
    if (y > 0) return d > 0 ? `${y}y ${d}d` : `${y}y`;
    if (d > 0) return h > 0 ? `${d}d ${h}h` : `${d}d`;
    if (h > 0) return m > 0 ? `${h}h ${m}m` : `${h}h`;
    return `${m}m`;
}

/** The selection with the indexes added (on) or removed (off). */
export function toggleIndexes(
    selected: ReadonlySet<number>,
    indexes: readonly number[],
    on: boolean,
): Set<number> {
    const out = new Set(selected);
    for (const i of indexes) {
        if (on) out.add(i);
        else out.delete(i);
    }
    return out;
}

/** True when none of the indexes is selected (nothing to skip anymore). */
export function noneSelected(selected: ReadonlySet<number>, indexes: readonly number[]): boolean {
    return indexes.every((i) => !selected.has(i));
}

/** File indexes of a torrent annotation's `data.indexes` (library_summary...), else []. */
export function annotationIndexes(a: Pick<TorrentAnnotation, 'data'>): number[] {
    const raw = a.data?.indexes;
    if (!Array.isArray(raw)) return [];
    return raw.filter((v): v is number => typeof v === 'number' && Number.isInteger(v) && v >= 0);
}

/** Torrent annotations of the Add dialog that offer "Skip files I already have". */
export function isSkippableSummary(a: TorrentAnnotation): boolean {
    return a.kind === 'library_summary' && annotationIndexes(a).length > 0;
}

export type LibraryFileFilter = 'all' | 'linked' | 'unlinked';

/** Files of the Library tab matching the chip and the text (path or scene title). */
export function filterLibraryFiles(
    files: readonly TorrentLibraryFile[],
    filter: LibraryFileFilter,
    text: string,
): TorrentLibraryFile[] {
    const q = text.trim().toLowerCase();
    return files.filter((f) => {
        if (filter === 'linked' && f.scene_id === null) return false;
        if (filter === 'unlinked' && f.scene_id !== null) return false;
        if (!q) return true;
        return (
            f.path.toLowerCase().includes(q) ||
            (f.scene_title ?? '').toLowerCase().includes(q) ||
            (f.scene_id !== null && String(f.scene_id) === q)
        );
    });
}

/** A link or verify task is queued or running (poll the library). */
export function linkTaskActive(task: TorrentLinkTask | null | undefined): boolean {
    return task?.state === 'queued' || task?.state === 'running';
}

/** An adoption recheck is in progress (poll the library). */
export function adoptionActive(a: TorrentAdoptionStatus | null | undefined): boolean {
    return a?.state === 'checking';
}

/** Progress of a task or a backfill in percent (0..100, 0 when the total is unknown). */
export function progressPercent(done: number, total: number): number {
    if (!total || total <= 0) return 0;
    return Math.min(100, Math.max(0, Math.round((done / total) * 100)));
}

/** Files linked by a backfill, every method together. */
export function backfillLinkedTotal(s: Pick<TorrentBackfillStatus, 'linked'>): number {
    const l = s.linked;
    return (l?.path ?? 0) + (l?.pieces ?? 0) + (l?.pieces_root ?? 0) + (l?.oshash ?? 0);
}

/** An extension as stored by the settings: lowercase with a leading dot (".mp4"), or "". */
export function normalizeExtension(raw: string): string {
    const v = raw.trim().toLowerCase().replace(/^\.+/, '');
    if (!v || /[\s/\\]/.test(v)) return '';
    return `.${v}`;
}

/** Adds the extensions of a text (comma or space separated) to a list, without duplicates. */
export function addExtensions(list: readonly string[], text: string): string[] {
    const out = [...list];
    for (const part of text.split(/[\s,;]+/)) {
        const ext = normalizeExtension(part);
        if (ext && !out.includes(ext)) out.push(ext);
    }
    return out;
}

/** The PUT body of the link settings (without the response-only fields). */
export function linkSettingsBody(s: TorrentLinkSettings): TorrentLinkSettings {
    return {
        auto_link: s.auto_link,
        auto_import: s.auto_import,
        import_extensions: [...s.import_extensions],
        deletion_sync: s.deletion_sync,
        inheritance: {
            ...s.inheritance,
            tracker_rules: s.inheritance.tracker_rules
                .map((r) => ({
                    host: r.host.trim(),
                    tags: r.tags.map((t) => t.trim()).filter(Boolean),
                    studio: r.studio.trim(),
                }))
                .filter((r) => r.host),
        },
    };
}
