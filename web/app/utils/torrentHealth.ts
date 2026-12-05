// Pure logic of the torrent ops feature: health kinds and their repairs, toasts of the
// torrent live events, bulk results, the typed confirmation of a delete with files. Tests in
// web/tests/torrentHealth.test.ts.
import type {
    TorrentBulkResponse,
    TorrentHealthKind,
    TorrentNotifySettings,
    TorrentRepairAction,
} from '~/types/torrentOps';

export const TORRENT_HEALTH_EVENT = 'torrent:health';
export const TORRENT_ERROR_EVENT = 'torrent:error';
export const TORRENT_IMPORTED_EVENT = 'torrent:imported';
export const TORRENT_DISK_GUARD_EVENT = 'torrent:disk_guard';
export const TORRENT_THROTTLE_EVENT = 'torrent:throttle';

export interface TorrentHealthKindDef {
    id: TorrentHealthKind;
    label: string;
    description: string;
    icon: string;
    /** Problems (danger/warning) or information */
    tone: 'danger' | 'warning' | 'info';
    repairs: TorrentRepairAction[];
    /** Items are files (else torrents) */
    files: boolean;
}

export const TORRENT_HEALTH_KINDS: TorrentHealthKindDef[] = [
    {
        id: 'errored',
        label: 'Errored',
        description: 'Torrents qBittorrent reports in error or with missing files.',
        icon: 'heroicons:exclamation-triangle',
        tone: 'danger',
        repairs: ['recheck', 'stop'],
        files: false,
    },
    {
        id: 'missing_files',
        label: 'Missing files',
        description:
            'Selected files complete in qBittorrent but gone from disk (deleted by duplicate handling or the trash). Deselecting them stops qBittorrent from expecting them; nothing is deleted.',
        icon: 'heroicons:document-minus',
        tone: 'danger',
        repairs: ['deselect_missing', 'recheck', 'stop'],
        files: true,
    },
    {
        id: 'not_imported',
        label: 'Not imported',
        description: 'Downloaded videos on disk that are not scenes of the library.',
        icon: 'heroicons:film',
        tone: 'warning',
        repairs: ['import'],
        files: true,
    },
    {
        id: 'stalled',
        label: 'Stalled',
        description: 'Downloads without progress for longer than the stall delay.',
        icon: 'heroicons:pause-circle',
        tone: 'warning',
        repairs: ['reannounce', 'recheck', 'stop'],
        files: false,
    },
    {
        id: 'unmapped',
        label: 'Unmapped',
        description:
            'Torrents saved outside the mapped qBittorrent paths: GoonHub cannot see their files.',
        icon: 'heroicons:map',
        tone: 'warning',
        repairs: ['stop'],
        files: false,
    },
    {
        id: 'auto_tmm',
        label: 'Automatic mode',
        description:
            'Torrents in automatic management mode (information: GoonHub never changes them, and refuses category changes that would move their files).',
        icon: 'heroicons:arrows-right-left',
        tone: 'info',
        repairs: [],
        files: false,
    },
    {
        id: 'orphans',
        label: 'Orphan files',
        description:
            'Files under the mapped save paths that belong to no torrent. Listed only: GoonHub never deletes them.',
        icon: 'heroicons:document-magnifying-glass',
        tone: 'info',
        repairs: [],
        files: true,
    },
];

export const TORRENT_REPAIR_LABELS: Record<TorrentRepairAction, string> = {
    deselect_missing: 'Deselect',
    stop: 'Stop',
    recheck: 'Recheck',
    reannounce: 'Reannounce',
    import: 'Import',
};

export function healthKindDef(kind: TorrentHealthKind): TorrentHealthKindDef {
    return TORRENT_HEALTH_KINDS.find((k) => k.id === kind) ?? TORRENT_HEALTH_KINDS[0]!;
}

/** Token classes of a kind's count. */
export function healthToneClasses(tone: TorrentHealthKindDef['tone'], count: number): string {
    if (count === 0) return 'text-emerald';
    switch (tone) {
        case 'danger':
            return 'text-red-400';
        case 'warning':
            return 'text-amber-400';
        default:
            return 'text-muted';
    }
}

/** The phrase to type to delete the files of `count` torrents. */
export function deleteConfirmPhrase(count: number): string {
    return `DELETE ${count}`;
}

/** Short text of a bulk result ("12 done, 2 failed"). */
export function bulkResultText(res: Pick<TorrentBulkResponse, 'succeeded' | 'failed'>): string {
    if (res.failed === 0) return `${res.succeeded} done`;
    if (res.succeeded === 0) return `${res.failed} failed`;
    return `${res.succeeded} done, ${res.failed} failed`;
}

/** Share of a disk in use, 0 to 100. */
export function diskUsedPercent(free: number, total: number): number {
    if (total <= 0) return 0;
    return Math.min(100, Math.max(0, Math.round(((total - free) / total) * 100)));
}

export interface TorrentToast {
    id: number;
    kind: 'completed' | 'imported' | 'error' | 'disk_guard';
    title: string;
    text: string;
    to?: string;
}

/** The toast of a torrent live event (null: no toast for it, or turned off). */
export function torrentToastOf(
    type: string,
    data: Record<string, unknown> | undefined,
    settings: TorrentNotifySettings,
): Omit<TorrentToast, 'id'> | null {
    const d = data ?? {};
    const name = typeof d.name === 'string' && d.name ? d.name : 'A torrent';
    const id = typeof d.id === 'number' && d.id > 0 ? d.id : null;
    const page = id ? `/torrents/${id}` : '/torrents';
    switch (type) {
        case 'torrent:completed':
            if (!settings.completed) return null;
            return { kind: 'completed', title: 'Download complete', text: name, to: page };
        case TORRENT_IMPORTED_EVENT: {
            if (!settings.imported) return null;
            const count = typeof d.count === 'number' ? d.count : 1;
            const sceneId = typeof d.scene_id === 'number' && d.scene_id > 0 ? d.scene_id : null;
            return {
                kind: 'imported',
                title: count > 1 ? `${count} scenes imported` : 'Scene imported',
                text: name,
                to: count === 1 && sceneId ? `/watch/${sceneId}` : page,
            };
        }
        case TORRENT_ERROR_EVENT:
            if (!settings.error) return null;
            return {
                kind: 'error',
                title: d.state === 'missingFiles' ? 'Torrent files missing' : 'Torrent error',
                text: name,
                to: page,
            };
        case TORRENT_DISK_GUARD_EVENT: {
            if (!settings.disk_guard) return null;
            const count = typeof d.count === 'number' ? d.count : 0;
            const storage = typeof d.storage_name === 'string' ? d.storage_name : 'a storage path';
            const plural = count === 1 ? '' : 's';
            return d.action === 'resumed'
                ? {
                      kind: 'disk_guard',
                      title: 'Downloads resumed',
                      text: `${count} download${plural} started again on ${storage}`,
                      to: '/torrents/health',
                  }
                : {
                      kind: 'disk_guard',
                      title: 'Low disk space',
                      text: `${count} download${plural} stopped on ${storage}`,
                      to: '/torrents/health',
                  };
        }
    }
    return null;
}

/** The torrent events that can give a toast. */
export const TORRENT_TOAST_EVENTS = [
    'torrent:completed',
    TORRENT_IMPORTED_EVENT,
    TORRENT_ERROR_EVENT,
    TORRENT_DISK_GUARD_EVENT,
] as const;
