// Mosaic player (docs/MOSAIC.md): several scenes and markers playing at once in a grid, each
// tile with its own sound. Pure functions (URL state, audio mix, grid, ranges), tested in
// tests/mosaic.test.ts.
import { MARKER_DEFAULT_PLAY_SECONDS } from './picker';

/** Most tiles of a mosaic. The streaming limit per IP (`streaming.max_streams_per_ip`, 10 by
 * default) must stay above it, every tile being a stream. */
export const MOSAIC_MAX_TILES = 9;
/** Seconds of the skip buttons and arrow keys. */
export const MOSAIC_SEEK_STEP_S = 10;
/** Volume step of the arrow keys (0..1). */
export const MOSAIC_VOLUME_STEP = 0.1;

/** What a tile plays: a whole scene (looped), a marker, or a range of a scene. */
export type MosaicSource =
    | { kind: 'scene'; sceneId: number }
    | { kind: 'marker'; markerId: number }
    | { kind: 'range'; sceneId: number; start: number; end: number };

/** Sound of a tile: its volume (0..1) and whether it is muted. */
export interface MosaicAudio {
    volume: number;
    muted: boolean;
}

export interface MosaicTile {
    /** Stable id of the tile on the page (v-for key, element refs) */
    uid: number;
    source: MosaicSource;
    audio: MosaicAudio;
}

export interface MosaicRange {
    start: number;
    end: number;
}

const roundTenth = (n: number) => Math.round(n * 10) / 10;

const formatSeconds = (n: number) => String(roundTenth(n));

/** URL key of a source: `s12` (scene), `m56` (marker), `r34@30-60` (range of a scene). */
export function mosaicSourceKey(source: MosaicSource): string {
    switch (source.kind) {
        case 'scene':
            return `s${source.sceneId}`;
        case 'marker':
            return `m${source.markerId}`;
        default:
            return `r${source.sceneId}@${formatSeconds(source.start)}-${formatSeconds(source.end)}`;
    }
}

const ID = /^[1-9]\d{0,9}$/;
const RANGE = /^r([1-9]\d{0,9})@(\d+(?:\.\d+)?)-(\d+(?:\.\d+)?)$/;

/** The source of a URL key, or null when invalid. */
export function parseMosaicSourceKey(key: string): MosaicSource | null {
    const k = key.trim();
    const range = RANGE.exec(k);
    if (range) {
        const start = roundTenth(Number(range[2]));
        const end = roundTenth(Number(range[3]));
        if (!(end > start)) return null;
        return { kind: 'range', sceneId: Number(range[1]), start, end };
    }
    const rest = k.slice(1);
    if (!ID.test(rest)) return null;
    if (k[0] === 's') return { kind: 'scene', sceneId: Number(rest) };
    if (k[0] === 'm') return { kind: 'marker', markerId: Number(rest) };
    return null;
}

/**
 * The sources of the `t` query param (comma separated keys, in tile order): invalid keys and
 * duplicates dropped, at most `max`.
 */
export function parseMosaicSources(raw: string, max = MOSAIC_MAX_TILES): MosaicSource[] {
    const out: MosaicSource[] = [];
    const seen = new Set<string>();
    for (const part of raw.split(',')) {
        const source = parseMosaicSourceKey(part);
        if (!source) continue;
        const key = mosaicSourceKey(source);
        if (seen.has(key)) continue;
        seen.add(key);
        out.push(source);
        if (out.length >= max) break;
    }
    return out;
}

export function serializeMosaicSources(sources: readonly MosaicSource[]): string {
    return sources.map(mosaicSourceKey).join(',');
}

/** Sound of a new tile: only the first tile of a mosaic starts with its sound (no audio wall). */
export function newTileAudio(existingTiles: number): MosaicAudio {
    return { volume: 1, muted: existingTiles > 0 };
}

const clamp01 = (n: number) => (Number.isFinite(n) ? Math.min(1, Math.max(0, n)) : 0);

/**
 * The `a` query param: one entry per tile, the volume in percent, prefixed with `x` when muted
 * (`100,x80,x100`). Empty when every tile has the sound a new tile would have.
 */
export function serializeMosaicAudio(audios: readonly MosaicAudio[]): string {
    const isDefault = audios.every((a, i) => {
        const d = newTileAudio(i);
        return a.muted === d.muted && Math.round(a.volume * 100) === Math.round(d.volume * 100);
    });
    if (isDefault) return '';
    return audios
        .map((a) => `${a.muted ? 'x' : ''}${Math.round(clamp01(a.volume) * 100)}`)
        .join(',');
}

/** The sounds of `count` tiles from the `a` query param (missing or invalid entries: defaults). */
export function parseMosaicAudio(raw: string, count: number): MosaicAudio[] {
    const parts = raw ? raw.split(',') : [];
    const out: MosaicAudio[] = [];
    for (let i = 0; i < count; i++) {
        const part = (parts[i] ?? '').trim();
        const match = /^(x?)(\d{1,3})$/.exec(part);
        if (!match) {
            out.push(newTileAudio(i));
            continue;
        }
        out.push({ volume: clamp01(Number(match[2]) / 100), muted: match[1] === 'x' });
    }
    return out;
}

/** Master volume of the `mv` query param (percent), 1 when absent or invalid. */
export function parseMasterVolume(raw: string): number {
    if (!/^\d{1,3}$/.test(raw)) return 1;
    return clamp01(Number(raw) / 100);
}

export function serializeMasterVolume(volume: number): string {
    const pct = Math.round(clamp01(volume) * 100);
    return pct === 100 ? '' : String(pct);
}

/** Focused tile of the `f` query param (1-based in the URL), -1 when none. */
export function parseMosaicFocus(raw: string, count: number): number {
    if (!/^\d{1,2}$/.test(raw)) return -1;
    const index = Number(raw) - 1;
    return index >= 0 && index < count ? index : -1;
}

export function serializeMosaicFocus(index: number): string {
    return index >= 0 ? String(index + 1) : '';
}

/**
 * Location of an unsaved mosaic (`/mosaic/new`, utils/mosaicCollections.ts) playing these
 * sources (the first MOSAIC_MAX_TILES).
 */
export function mosaicLocation(sources: readonly MosaicSource[]): {
    path: string;
    query: Record<string, string>;
} {
    const kept = parseMosaicSources(serializeMosaicSources(sources));
    return kept.length > 0
        ? { path: '/mosaic/new', query: { t: serializeMosaicSources(kept) } }
        : { path: '/mosaic/new', query: {} };
}

// Audio mix

/** Volume applied to the element of a tile. */
export function effectiveVolume(audio: MosaicAudio, master: number): number {
    return clamp01(audio.volume) * clamp01(master);
}

/** Whether a tile is heard. */
export function isAudible(audio: MosaicAudio, master: number): boolean {
    return !audio.muted && effectiveVolume(audio, master) > 0;
}

/** Turns the sound of a tile on, at full volume when it was at 0. */
export function unmuted(audio: MosaicAudio): MosaicAudio {
    return { muted: false, volume: audio.volume > 0 ? audio.volume : 1 };
}

export function muteAll(audios: readonly MosaicAudio[]): MosaicAudio[] {
    return audios.map((a) => ({ ...a, muted: true }));
}

export function unmuteAll(audios: readonly MosaicAudio[]): MosaicAudio[] {
    return audios.map(unmuted);
}

/** Only the tile at `index` is heard. */
export function soloMix(audios: readonly MosaicAudio[], index: number): MosaicAudio[] {
    return audios.map((a, i) => (i === index ? unmuted(a) : { ...a, muted: true }));
}

/** Whether the tile at `index` is the only one heard (with several tiles). */
export function isSolo(audios: readonly MosaicAudio[], index: number, master = 1): boolean {
    if (audios.length < 2 || !audios[index] || !isAudible(audios[index], master)) return false;
    return audios.every((a, i) => i === index || a.muted);
}

// Grid

/**
 * Columns and rows of the automatic grid: the layout giving the biggest tiles of the given
 * aspect ratio in a box of `width` x `height` (one column on a phone held upright, a row of
 * two on a wide screen...).
 */
export function bestGrid(
    count: number,
    width: number,
    height: number,
    aspect = 16 / 9,
): { cols: number; rows: number } {
    const n = Math.max(1, Math.floor(count));
    if (!(width > 0) || !(height > 0)) {
        const cols = Math.ceil(Math.sqrt(n));
        return { cols, rows: Math.ceil(n / cols) };
    }
    let best = { cols: 1, rows: n, size: -1 };
    for (let cols = 1; cols <= n; cols++) {
        const rows = Math.ceil(n / cols);
        // Skip layouts leaving a whole empty row or column
        if ((cols - 1) * rows >= n && cols > 1) continue;
        const tileWidth = Math.min(width / cols, (height / rows) * aspect);
        if (tileWidth > best.size + 0.5) best = { cols, rows, size: tileWidth };
    }
    return { cols: best.cols, rows: best.rows };
}

/** CSS grid of the mosaic: the template and the place of the focused tile (if any). */
export interface MosaicGridStyle {
    columns: string;
    rows: string;
    /** Placement of the focused tile; the others flow into the free cells */
    focused: { gridColumn: string; gridRow: string } | null;
}

/**
 * The grid: automatic (bestGrid), or with a focused tile taking most of the room, the others
 * in a strip beside it (landscape box) or below it (portrait box).
 */
export function mosaicGridStyle(
    count: number,
    focusIndex: number,
    width: number,
    height: number,
): MosaicGridStyle {
    const n = Math.max(1, count);
    if (focusIndex < 0 || focusIndex >= n || n < 2) {
        const { cols, rows } = bestGrid(n, width, height);
        return {
            columns: `repeat(${cols}, minmax(0, 1fr))`,
            rows: `repeat(${rows}, minmax(0, 1fr))`,
            focused: null,
        };
    }
    const others = n - 1;
    const landscape = !(height > width);
    if (landscape) {
        const sideCols = others > 4 ? 2 : 1;
        const sideRows = Math.ceil(others / sideCols);
        return {
            columns: `minmax(0, ${sideCols === 1 ? 3 : 4}fr) repeat(${sideCols}, minmax(0, 1fr))`,
            rows: `repeat(${sideRows}, minmax(0, 1fr))`,
            focused: { gridColumn: '1', gridRow: '1 / -1' },
        };
    }
    const sideCols = Math.min(others, 4);
    const sideRows = Math.ceil(others / sideCols);
    return {
        columns: `repeat(${sideCols}, minmax(0, 1fr))`,
        rows: `minmax(0, 3fr) repeat(${sideRows}, minmax(0, 1fr))`,
        focused: { gridColumn: '1 / -1', gridRow: '1' },
    };
}

// Ranges and seeking

/** Range played by a marker: its start to its end, or `defaultDuration` seconds without an end. */
export function markerPlayRange(
    timestamp: number,
    endTimestamp: number | null | undefined,
    sceneDuration = 0,
    defaultDuration = MARKER_DEFAULT_PLAY_SECONDS,
): MosaicRange {
    const start = Math.max(0, timestamp);
    let end = endTimestamp != null && endTimestamp > start ? endTimestamp : start + defaultDuration;
    if (sceneDuration > 0) end = Math.min(end, sceneDuration);
    if (!(end > start)) end = start + Math.max(1, defaultDuration);
    return { start, end };
}

/** Bounds a tile can seek in: its range, else the whole scene. */
export function seekBounds(range: MosaicRange | null, duration: number): MosaicRange {
    if (range) return range;
    return { start: 0, end: Math.max(0, duration) };
}

/** A seek target kept inside the bounds of the tile (a little before the end of a scene). */
export function clampSeek(time: number, range: MosaicRange | null, duration: number): number {
    const b = seekBounds(range, duration);
    const max = range ? b.end : Math.max(b.start, b.end - 0.5);
    if (!Number.isFinite(time)) return b.start;
    return Math.min(max, Math.max(b.start, time));
}

/** A random time to jump to: inside the range, else in the first 95 % of the scene. */
export function randomSeekTime(
    range: MosaicRange | null,
    duration: number,
    rand: () => number = Math.random,
): number {
    const b = seekBounds(range, duration);
    const span = range ? b.end - b.start : (b.end - b.start) * 0.95;
    if (!(span > 0)) return b.start;
    return b.start + rand() * span;
}

/** Share (0..100) of the tile's timeline before `time`. */
export function timelinePercent(time: number, bounds: MosaicRange): number {
    const span = bounds.end - bounds.start;
    if (!(span > 0) || !Number.isFinite(time)) return 0;
    return Math.min(100, Math.max(0, ((time - bounds.start) / span) * 100));
}

/** A shuffled copy (Fisher-Yates). */
export function shuffled<T>(items: readonly T[], rand: () => number = Math.random): T[] {
    const out = [...items];
    for (let i = out.length - 1; i > 0; i--) {
        const j = Math.floor(rand() * (i + 1));
        [out[i], out[j]] = [out[j]!, out[i]!];
    }
    return out;
}

/** Sources of the scenes of a selection (scene ids). */
export function sceneSources(ids: readonly number[]): MosaicSource[] {
    return ids.map((sceneId) => ({ kind: 'scene', sceneId }));
}

/** Sources of markers by id (resolved for the viewer by the mosaic page). */
export function markerSources(ids: readonly number[]): MosaicSource[] {
    return ids.map((markerId) => ({ kind: 'marker', markerId }));
}
