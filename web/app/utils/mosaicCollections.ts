// Saved mosaics (docs/MOSAIC.md): several mosaics per account, kept on the server and edited
// from any tab. Pure functions (API conversions, the merge of concurrent changes, the "Add to
// mosaic" menu), tested in tests/mosaicCollections.test.ts.
import type { LocationQuery } from 'vue-router';
import type { MosaicTileInput, SavedMosaic, SavedMosaicTile } from '~/types/mosaic';
import {
    MOSAIC_MAX_TILES,
    mosaicSourceKey,
    newTileAudio,
    type MosaicAudio,
    type MosaicSource,
} from './mosaic';
import { normalizeMosaicLayout, type MosaicLayoutMode } from './mosaicLayout';

/** SSE event: a mosaic of the user was created, changed or deleted (targeted). */
export const MOSAIC_SSE_EVENT = 'mosaic:changed';

/** Hub of the saved mosaics. */
export const MOSAIC_HUB_PATH = '/mosaic';
/** Unsaved mosaic, its state in the URL (shared links, the "Mosaic" buttons). */
export const MOSAIC_DRAFT_PATH = '/mosaic/new';

export const mosaicPath = (uuid: string) => `/mosaic/${uuid}`;

/** Whether a path is a mosaic player (a draft or a saved mosaic), not the hub. */
export function isMosaicPlayerPath(path: string): boolean {
    return /^\/mosaic\/[^/]+\/?$/.test(path);
}

/**
 * Where an old mosaic link goes: `/mosaic?t=...` (before saved mosaics) opens the draft with
 * the same query; null when the hub is meant (no tiles in the URL).
 */
export function legacyMosaicRedirect(query: LocationQuery): {
    path: string;
    query: LocationQuery;
} | null {
    const t = query.t;
    if (typeof t !== 'string' || !t.trim()) return null;
    return { path: MOSAIC_DRAFT_PATH, query };
}

/** Data of mosaic:changed. */
export interface MosaicChangedEvent {
    uuid: string;
    version: number;
    what: 'created' | 'updated' | 'deleted';
}

export function parseMosaicChanged(data: unknown): MosaicChangedEvent | null {
    if (!data || typeof data !== 'object') return null;
    const d = data as Record<string, unknown>;
    if (typeof d.uuid !== 'string' || !d.uuid) return null;
    if (d.what !== 'created' && d.what !== 'updated' && d.what !== 'deleted') return null;
    return { uuid: d.uuid, version: typeof d.version === 'number' ? d.version : 0, what: d.what };
}

const errorCode = (e: unknown): { status?: number; code?: string } => {
    if (!e || typeof e !== 'object') return {};
    const err = e as { status?: number; body?: { code?: string } | null };
    return { status: err.status, code: err.body?.code };
};

/** The 409 of a change made on an old version of the mosaic. */
export function isMosaicVersionConflict(e: unknown): boolean {
    const { status, code } = errorCode(e);
    return status === 409 && (!code || code === 'MOSAIC_VERSION_CONFLICT');
}

/** The mosaic is full (the tiles did not fit). */
export function isMosaicFullError(e: unknown): boolean {
    return errorCode(e).code === 'MOSAIC_FULL';
}

/** The account already has as many mosaics as allowed. */
export function isMosaicLimitError(e: unknown): boolean {
    return errorCode(e).code === 'MOSAIC_LIMIT';
}

// Tiles

const roundTenth = (n: number) => Math.round(n * 10) / 10;
const pct = (v: number) => Math.round(Math.min(1, Math.max(0, v)) * 100);

/** The source of a saved tile (null when malformed). */
export function savedTileSource(
    t: Pick<SavedMosaicTile, 'kind' | 'scene_id' | 'marker_id' | 'start' | 'end'>,
): MosaicSource | null {
    switch (t.kind) {
        case 'scene':
            return t.scene_id ? { kind: 'scene', sceneId: t.scene_id } : null;
        case 'marker':
            return t.marker_id ? { kind: 'marker', markerId: t.marker_id } : null;
        case 'range': {
            // A range from the very beginning may come without its start (0 omitted)
            const start = t.start ?? 0;
            if (!t.scene_id || t.end == null || !(t.end > start)) return null;
            return { kind: 'range', sceneId: t.scene_id, start, end: t.end };
        }
        default:
            return null;
    }
}

/** The tile sent to the API for a source (with its sound when given). */
export function sourceTileInput(source: MosaicSource, audio?: MosaicAudio): MosaicTileInput {
    const sound = audio ? { volume: pct(audio.volume), muted: audio.muted } : {};
    switch (source.kind) {
        case 'scene':
            return { kind: 'scene', scene_id: source.sceneId, ...sound };
        case 'marker':
            return { kind: 'marker', marker_id: source.markerId, ...sound };
        default:
            return {
                kind: 'range',
                scene_id: source.sceneId,
                start: roundTenth(source.start),
                end: roundTenth(source.end),
                ...sound,
            };
    }
}

/**
 * The range tile of an A-B loop of the watch page (seconds, cut to the scene), or null when the
 * loop is not set or empty.
 */
export function abLoopSource(
    sceneId: number,
    a: number | null | undefined,
    b: number | null | undefined,
    duration = 0,
): MosaicSource | null {
    if (a == null || b == null || !Number.isFinite(a) || !Number.isFinite(b)) return null;
    const start = roundTenth(Math.max(0, a));
    let end = roundTenth(b);
    if (duration > 0) end = Math.min(end, roundTenth(duration));
    if (!(end > start)) return null;
    return { kind: 'range', sceneId, start, end };
}

const clock = (s: number) => {
    const t = Math.max(0, Math.floor(s));
    const h = Math.floor(t / 3600);
    const m = Math.floor((t % 3600) / 60);
    const sec = String(t % 60).padStart(2, '0');
    return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${sec}` : `${m}:${sec}`;
};

/** "1:23-1:45" */
export function formatMosaicRange(start: number, end: number): string {
    return `${clock(start)}-${clock(end)}`;
}

// State of a mosaic (what the page edits and autosaves)

export interface MosaicState {
    name: string;
    sources: MosaicSource[];
    audios: MosaicAudio[];
    /** 0..1 */
    master: number;
    /** Index of the big tile, -1 for the grid */
    focus: number;
    /** smart or grid (utils/mosaicLayout.ts) */
    layout: MosaicLayoutMode;
}

/** The state of a saved mosaic (malformed tiles left out). */
export function savedMosaicState(m: SavedMosaic): MosaicState {
    const sources: MosaicSource[] = [];
    const audios: MosaicAudio[] = [];
    let focus = -1;
    m.tiles.forEach((t, i) => {
        const source = savedTileSource(t);
        if (!source) return;
        if (i === m.focus_index) focus = sources.length;
        sources.push(source);
        audios.push({ volume: Math.min(1, Math.max(0, t.volume / 100)), muted: t.muted });
    });
    return {
        name: m.name,
        sources,
        audios,
        master: Math.min(1, Math.max(0, m.master_volume / 100)),
        focus,
        layout: normalizeMosaicLayout(m.layout),
    };
}

/** The body of PUT /mosaics/:uuid for a state. */
export function mosaicStateBody(state: MosaicState, expectedVersion: number) {
    return {
        expected_version: expectedVersion,
        name: state.name,
        tiles: state.sources.map((s, i) => sourceTileInput(s, state.audios[i] ?? newTileAudio(i))),
        master_volume: pct(state.master),
        focus_index: state.focus >= 0 && state.focus < state.sources.length ? state.focus : -1,
        layout: state.layout,
    };
}

const audioKey = (a: MosaicAudio | undefined) => (a ? `${a.muted ? 'x' : ''}${pct(a.volume)}` : '');

/** Whether two states save the same (volumes compared in percent). */
export function sameMosaicState(a: MosaicState, b: MosaicState): boolean {
    if (a.name !== b.name || pct(a.master) !== pct(b.master) || a.focus !== b.focus) return false;
    if (a.layout !== b.layout) return false;
    if (a.sources.length !== b.sources.length) return false;
    return a.sources.every(
        (s, i) =>
            mosaicSourceKey(s) === mosaicSourceKey(b.sources[i]!) &&
            audioKey(a.audios[i]) === audioKey(b.audios[i]),
    );
}

/**
 * Merges the local changes of a page into the state another tab or device saved meanwhile.
 * base is the last state both agreed on, local the page's state, server the new saved state:
 *   - tiles removed on either side are gone; tiles added on either side are kept; the order
 *     is the page's when it reordered its tiles, else the saved one (local additions at the
 *     end); over the cap, the tiles added elsewhere give way first;
 *   - the sound of a tile, the master volume, the big tile, the layout and the name: the local value when
 *     the page changed it, else the saved one;
 *   - at most MOSAIC_MAX_TILES tiles.
 */
export function rebaseMosaicState(
    base: MosaicState,
    local: MosaicState,
    server: MosaicState,
    max = MOSAIC_MAX_TILES,
): MosaicState {
    const keysOf = (s: MosaicState) => s.sources.map(mosaicSourceKey);
    const baseKeys = keysOf(base);
    const localKeys = keysOf(local);
    const serverKeys = keysOf(server);
    const inBase = new Set(baseKeys);
    const inLocal = new Set(localKeys);
    const inServer = new Set(serverKeys);

    // The page reordered its tiles: its order wins, else the saved order is kept
    const common = (ks: string[], other: Set<string>) => ks.filter((k) => other.has(k));
    const reordered = common(localKeys, inBase).join(',') !== common(baseKeys, inLocal).join(',');
    const removedLocally = (k: string) => inBase.has(k) && !inLocal.has(k);
    const addedLocally = (k: string) => !inBase.has(k);
    const order: string[] = [];
    const push = (k: string) => {
        if (!order.includes(k)) order.push(k);
    };
    if (reordered) {
        for (const k of localKeys) if (inServer.has(k) || addedLocally(k)) push(k);
        for (const k of serverKeys) if (!removedLocally(k)) push(k);
    } else {
        for (const k of serverKeys) if (!removedLocally(k)) push(k);
        for (const k of localKeys) if (addedLocally(k)) push(k);
    }
    // Over the cap: the tiles added elsewhere give way first (the page shows the local ones)
    const kept = [...order];
    for (let i = kept.length - 1; i >= 0 && kept.length > max; i--) {
        if (!inBase.has(kept[i]!) && !inLocal.has(kept[i]!)) kept.splice(i, 1);
    }
    kept.splice(max);

    const sourceOf = new Map<string, MosaicSource>();
    const audioIn = (s: MosaicState) => {
        const m = new Map<string, MosaicAudio>();
        s.sources.forEach((src, i) => {
            const key = mosaicSourceKey(src);
            if (!sourceOf.has(key)) sourceOf.set(key, src);
            if (s.audios[i]) m.set(key, s.audios[i]!);
        });
        return m;
    };
    const baseAudio = audioIn(base);
    const localAudio = audioIn(local);
    const serverAudio = audioIn(server);

    const audios = kept.map((k, i): MosaicAudio => {
        const l = localAudio.get(k);
        const b = baseAudio.get(k);
        const s = serverAudio.get(k);
        if (l && (!b || audioKey(l) !== audioKey(b))) return { ...l };
        if (s) return { ...s };
        return l ? { ...l } : newTileAudio(i);
    });

    const focusKey = (s: MosaicState) => (s.focus >= 0 ? (keysOf(s)[s.focus] ?? null) : null);
    const lf = focusKey(local);
    const wantFocus = lf !== focusKey(base) ? lf : focusKey(server);

    return {
        name: local.name !== base.name ? local.name : server.name,
        sources: kept.map((k) => sourceOf.get(k)!),
        audios,
        master: pct(local.master) !== pct(base.master) ? local.master : server.master,
        focus: wantFocus ? kept.indexOf(wantFocus) : -1,
        layout: local.layout !== base.layout ? local.layout : server.layout,
    };
}

// "Add to mosaic" menu

/** What a menu can add (the watch page: the whole video, or its A-B loop). */
export interface MosaicAddChoice {
    label: string;
    sources: MosaicSource[];
}

export type MosaicMenuStatus = 'ok' | 'present' | 'full';

export interface MosaicMenuEntry {
    uuid: string;
    name: string;
    count: number;
    status: MosaicMenuStatus;
    /** Tiles of the selection the mosaic does not have yet */
    missing: number;
}

const usedAt = (m: Pick<SavedMosaic, 'last_used_at' | 'updated_at'>) =>
    Date.parse(m.last_used_at || m.updated_at) || 0;

/** The mosaics most recently used first. */
export function sortMosaicsByUse<T extends Pick<SavedMosaic, 'last_used_at' | 'updated_at'>>(
    mosaics: readonly T[],
): T[] {
    return [...mosaics].sort((a, b) => usedAt(b) - usedAt(a));
}

/**
 * The entries of the "Add to mosaic" menu for the given tile keys: most recently used first,
 * "present" when the mosaic already has them all, "full" when they don't fit.
 */
export function mosaicMenuEntries(
    mosaics: readonly SavedMosaic[],
    keys: readonly string[],
    max = MOSAIC_MAX_TILES,
): MosaicMenuEntry[] {
    return sortMosaicsByUse(mosaics).map((m) => {
        const have = new Set(m.tiles.map((t) => t.key));
        const missing = keys.filter((k) => !have.has(k)).length;
        let status: MosaicMenuStatus = 'ok';
        if (keys.length > 0 && missing === 0) status = 'present';
        else if (m.tiles.length + missing > max) status = 'full';
        return { uuid: m.uuid, name: m.name, count: m.tiles.length, status, missing };
    });
}

/** Up to 9 preview scenes of a mosaic card (0: the tile is not available). */
export function mosaicPreviewIds(m: Pick<SavedMosaic, 'tiles'>, max = MOSAIC_MAX_TILES): number[] {
    return m.tiles.slice(0, max).map((t) => t.preview_scene_id || 0);
}

/** Columns of the small preview grid of a card. */
export function mosaicPreviewColumns(count: number): number {
    if (count <= 1) return 1;
    if (count <= 4) return 2;
    return 3;
}
