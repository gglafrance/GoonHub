// Views of the playlist page (docs/PLAYLISTS.md, "Views"): which view a playlist opens in, the
// items the views show, and the small layout helpers they share (queue window, reordering).
// Tests in web/tests/playlistView.test.ts.
import type {
    PlaylistDetail,
    PlaylistMarkerEntry,
    PlaylistUserInfo,
    PlaylistViewMode,
} from '~/types/playlist';
import type { SceneListItem } from '~/types/scene';
import { playlistQueueItems, type PlaylistQueueItem } from './playlistQueue';

export const PLAYLIST_VIEW_MODES: readonly PlaylistViewMode[] = [
    'player',
    'gallery',
    'list',
    'compact',
];

/** View of an account that never chose one (the server default too). */
export const DEFAULT_PLAYLIST_VIEW: PlaylistViewMode = 'player';

export interface PlaylistViewOption {
    value: PlaylistViewMode;
    label: string;
    icon: string;
    hint: string;
}

export const PLAYLIST_VIEW_OPTIONS: readonly PlaylistViewOption[] = [
    {
        value: 'player',
        label: 'Player',
        icon: 'heroicons:play-circle',
        hint: 'A player with the queue alongside',
    },
    {
        value: 'gallery',
        label: 'Gallery',
        icon: 'heroicons:squares-2x2',
        hint: 'Big cards with a preview on hover',
    },
    {
        value: 'list',
        label: 'List',
        icon: 'heroicons:queue-list',
        hint: 'Rows with the details, to reorder by dragging',
    },
    {
        value: 'compact',
        label: 'Compact',
        icon: 'heroicons:table-cells',
        hint: 'Dense rows for big playlists',
    },
];

/** A view name read from the URL or storage, or null when it is not one. */
export function parsePlaylistView(raw: unknown): PlaylistViewMode | null {
    const value = Array.isArray(raw) ? raw[0] : raw;
    return typeof value === 'string' && (PLAYLIST_VIEW_MODES as readonly string[]).includes(value)
        ? (value as PlaylistViewMode)
        : null;
}

/**
 * The view a playlist opens in: the link's `?view=`, else the last view used on this playlist
 * (this browser), else the account's default view, else the player.
 */
export function resolvePlaylistView(sources: {
    query?: unknown;
    remembered?: unknown;
    userDefault?: unknown;
}): PlaylistViewMode {
    return (
        parsePlaylistView(sources.query) ??
        parsePlaylistView(sources.remembered) ??
        parsePlaylistView(sources.userDefault) ??
        DEFAULT_PLAYLIST_VIEW
    );
}

/** localStorage key of the last view used per playlist. */
export const PLAYLIST_VIEW_STORAGE_KEY = 'goonhub:playlist-views';
/** Playlists remembered at most (the least recently used are forgotten). */
export const PLAYLIST_VIEW_MEMORY = 200;

type ViewStorage = Pick<Storage, 'getItem' | 'setItem'>;

/** Remembered views, least recently used first: [uuid, view] pairs. */
function readViews(storage: ViewStorage | null): [string, PlaylistViewMode][] {
    if (!storage) return [];
    try {
        const parsed: unknown = JSON.parse(storage.getItem(PLAYLIST_VIEW_STORAGE_KEY) ?? '[]');
        if (!Array.isArray(parsed)) return [];
        const out: [string, PlaylistViewMode][] = [];
        for (const entry of parsed) {
            if (!Array.isArray(entry) || typeof entry[0] !== 'string') continue;
            const view = parsePlaylistView(entry[1]);
            if (view) out.push([entry[0], view]);
        }
        return out;
    } catch {
        return [];
    }
}

/** The last view used on a playlist in this browser, or null. */
export function rememberedPlaylistView(
    storage: ViewStorage | null,
    uuid: string,
): PlaylistViewMode | null {
    return readViews(storage).find(([id]) => id === uuid)?.[1] ?? null;
}

/** Remembers the view used on a playlist (most recent last, at most PLAYLIST_VIEW_MEMORY). */
export function rememberPlaylistView(
    storage: ViewStorage | null,
    uuid: string,
    view: PlaylistViewMode,
): void {
    if (!storage || !uuid) return;
    const views = readViews(storage).filter(([id]) => id !== uuid);
    views.push([uuid, view]);
    try {
        storage.setItem(
            PLAYLIST_VIEW_STORAGE_KEY,
            JSON.stringify(views.slice(-PLAYLIST_VIEW_MEMORY)),
        );
    } catch {
        // storage full or disabled: the view is simply not remembered
    }
}

/** One item of a playlist as the views show it. */
export interface PlaylistViewItem {
    /** Position in the playlist (0-based) */
    index: number;
    /** What the player plays */
    item: PlaylistQueueItem;
    /** Scene id (scene and smart playlists) or marker id: what reorder and remove take */
    id: number;
    /** Scene and smart playlists */
    scene: SceneListItem | null;
    /** Marker playlists */
    marker: PlaylistMarkerEntry | null;
    addedAt: string;
    /** Who added it (collaborative playlists, docs/COLLABORATIVE_PLAYLISTS.md) */
    addedBy: PlaylistUserInfo | null;
    /** The viewer watched its scene to the end */
    watched: boolean;
}

/** The items of a playlist in order, with what the views show of each. */
export function playlistViewItems(
    detail: Pick<PlaylistDetail, 'kind' | 'scenes' | 'markers' | 'watched_scene_ids'>,
): PlaylistViewItem[] {
    const watched = new Set(detail.watched_scene_ids ?? []);
    const queue = playlistQueueItems(detail);
    if (detail.kind === 'markers') {
        return (detail.markers ?? []).map((entry, index) => ({
            index,
            item: queue[index]!,
            id: entry.marker.id,
            scene: null,
            marker: entry,
            addedAt: entry.added_at,
            addedBy: entry.added_by ?? null,
            watched: watched.has(entry.scene.id),
        }));
    }
    return detail.scenes.map((entry, index) => ({
        index,
        item: queue[index]!,
        id: entry.scene.id,
        scene: entry.scene,
        marker: null,
        addedAt: entry.added_at,
        addedBy: entry.added_by ?? null,
        watched: watched.has(entry.scene.id),
    }));
}

/** ids with the element at `from` moved to `to` (a copy; the same order when out of range). */
export function moveId(ids: readonly number[], from: number, to: number): number[] {
    const next = [...ids];
    if (from < 0 || from >= next.length || to < 0 || to >= next.length || from === to) {
        return next;
    }
    const [moved] = next.splice(from, 1);
    next.splice(to, 0, moved!);
    return next;
}

/** Rows of a fixed-height list to render for a scroll position (a windowed list). */
export interface RowWindow {
    start: number;
    /** Exclusive */
    end: number;
    /** Space above and below the rendered rows, in pixels */
    padTop: number;
    padBottom: number;
}

/**
 * The rows of a list of `count` rows of `rowHeight` pixels that are in a viewport of `viewport`
 * pixels scrolled to `scrollTop`, plus `overscan` rows on each side.
 */
export function fixedRowWindow(
    scrollTop: number,
    viewport: number,
    count: number,
    rowHeight: number,
    overscan = 6,
): RowWindow {
    if (count <= 0 || rowHeight <= 0) return { start: 0, end: 0, padTop: 0, padBottom: 0 };
    const first = Math.floor(Math.max(0, scrollTop) / rowHeight);
    const visible = Math.ceil(Math.max(0, viewport) / rowHeight) + 1;
    const start = Math.max(0, Math.min(count - 1, first - overscan));
    const end = Math.min(count, first + visible + overscan);
    return {
        start,
        end: Math.max(start, end),
        padTop: start * rowHeight,
        padBottom: Math.max(0, count - Math.max(start, end)) * rowHeight,
    };
}

/** Scroll position that brings row `index` into a viewport (unchanged when already in it). */
export function scrollToRow(
    scrollTop: number,
    viewport: number,
    index: number,
    rowHeight: number,
): number {
    const top = index * rowHeight;
    const bottom = top + rowHeight;
    if (top < scrollTop) return top;
    if (bottom > scrollTop + viewport) return Math.max(0, bottom - viewport);
    return scrollTop;
}

/** Seconds left to play after the current item of a play order. */
export function remainingDuration(
    items: readonly PlaylistQueueItem[],
    order: readonly number[],
    current: number,
): number {
    let total = 0;
    for (let i = current + 1; i < order.length; i++) {
        total += items[order[i]!]?.duration ?? 0;
    }
    return total;
}

/**
 * What the page asks the Player view to play (hero buttons, Resume): every command has a new
 * `id`, so that the same command twice runs twice. `index` is a playlist position.
 */
export interface PlaylistPlayCommand {
    id: number;
    kind: 'all' | 'shuffle' | 'item' | 'resume';
    index?: number;
    /** Resume: the time to start at in the item's scene */
    startAt?: number;
}
