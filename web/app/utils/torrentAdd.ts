// Pure logic of the Add dialog (components/torrents/AddModal.vue). Tests in
// web/tests/torrentAdd.test.ts.
import type { TorrentAddItem, TorrentAddOptions, TorrentInspectItem } from '~/types/torrents';
import { deselectedByAnnotations } from './torrentAnnotations';

/** One inspected torrent in the dialog. */
export interface TorrentAddEntry {
    item: TorrentInspectItem;
    /** Added with the others */
    include: boolean;
    /** Selected file indexes (.torrent only) */
    selected: Set<number>;
}

/** What applies to every torrent of the dialog. */
export interface TorrentAddChoice {
    storagePathId: number | null;
    category: string;
    /** Comma separated */
    tags: string;
    mode: string;
}

/** The built-in start modes that also work for magnets (no file list before the metadata). */
export const MAGNET_MODES = new Set(['start', 'stopped']);

export function newAddEntry(item: TorrentInspectItem): TorrentAddEntry {
    const deselected = deselectedByAnnotations(item.annotations?.files);
    const selected = new Set(item.files.map((f) => f.index).filter((i) => !deselected.has(i)));
    return { item, include: !item.error && !item.already_in_client, selected };
}

/** Whether the entry will be sent. */
export function entryAddable(e: TorrentAddEntry): boolean {
    if (!e.include || e.item.error || e.item.already_in_client) return false;
    if (e.item.source === 'file') return !!e.item.token && e.selected.size > 0;
    return !!e.item.magnet;
}

export function defaultAddChoice(opts: TorrentAddOptions): TorrentAddChoice {
    const usable = opts.storage_paths.filter((p) => !p.read_only);
    const def = usable.find((p) => p.id === opts.default_storage_path_id) ?? usable[0];
    return {
        storagePathId: def?.id ?? null,
        category: opts.default_category,
        tags: '',
        mode: 'start',
    };
}

/** Tags of a comma separated text (trimmed, without duplicates). */
export function parseTags(text: string): string[] {
    return [
        ...new Set(
            text
                .split(',')
                .map((t) => t.trim())
                .filter(Boolean),
        ),
    ];
}

/** Magnet links of a text, one per line. */
export function parseMagnets(text: string): string[] {
    return text
        .split(/\r?\n/)
        .map((l) => l.trim())
        .filter((l) => l.toLowerCase().startsWith('magnet:?'));
}

/** The request item of an entry. Every file selected: no `selected` (the whole torrent). */
export function buildAddItem(e: TorrentAddEntry, choice: TorrentAddChoice): TorrentAddItem {
    const out: TorrentAddItem = {
        storage_path_id: choice.storagePathId,
        category: choice.category,
        tags: parseTags(choice.tags),
        mode: choice.mode,
    };
    if (e.item.source === 'file') {
        out.token = e.item.token;
        if (e.selected.size !== e.item.files.length) {
            out.selected = [...e.selected].sort((a, b) => a - b);
        }
    } else {
        out.magnet = e.item.magnet;
        if (!MAGNET_MODES.has(choice.mode)) out.mode = 'start';
    }
    return out;
}
