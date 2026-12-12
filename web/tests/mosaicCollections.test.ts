import { describe, expect, test } from 'bun:test';
import type { SavedMosaic, SavedMosaicTile } from '../app/types/mosaic';
import { MOSAIC_MAX_TILES, mosaicSourceKey, type MosaicSource } from '../app/utils/mosaic';
import {
    abLoopSource,
    formatMosaicRange,
    isMosaicFullError,
    isMosaicPlayerPath,
    isMosaicVersionConflict,
    legacyMosaicRedirect,
    mosaicMenuEntries,
    mosaicPreviewColumns,
    mosaicPreviewIds,
    mosaicStateBody,
    parseMosaicChanged,
    rebaseMosaicState,
    sameMosaicState,
    savedMosaicState,
    savedTileSource,
    sortMosaicsByUse,
    sourceTileInput,
    type MosaicState,
} from '../app/utils/mosaicCollections';

const scene = (sceneId: number): MosaicSource => ({ kind: 'scene', sceneId });
const marker = (markerId: number): MosaicSource => ({ kind: 'marker', markerId });

const tile = (key: string, extra: Partial<SavedMosaicTile> = {}): SavedMosaicTile => ({
    kind: 'scene',
    scene_id: Number(key.slice(1)) || 1,
    volume: 100,
    muted: false,
    key,
    preview_scene_id: 1,
    ...extra,
});

const saved = (
    uuid: string,
    keys: string[],
    lastUsed: string,
    extra: Partial<SavedMosaic> = {},
): SavedMosaic => ({
    uuid,
    name: uuid,
    tiles: keys.map((k) => tile(k)),
    master_volume: 100,
    focus_index: -1,
    layout: 'smart',
    version: 1,
    created_at: lastUsed,
    updated_at: lastUsed,
    last_used_at: lastUsed,
    ...extra,
});

const state = (keys: MosaicSource[], extra: Partial<MosaicState> = {}): MosaicState => ({
    name: 'M',
    sources: keys,
    audios: keys.map((_, i) => ({ volume: 1, muted: i > 0 })),
    master: 1,
    focus: -1,
    layout: 'smart',
    ...extra,
});

const keys = (s: MosaicState) => s.sources.map(mosaicSourceKey);

describe('paths', () => {
    test('player paths and old links', () => {
        expect(isMosaicPlayerPath('/mosaic/new')).toBe(true);
        expect(isMosaicPlayerPath('/mosaic/6f1d8a4e-1111-4c2b-9d3e-000000000136')).toBe(true);
        expect(isMosaicPlayerPath('/mosaic')).toBe(false);
        expect(isMosaicPlayerPath('/mosaics')).toBe(false);
        expect(isMosaicPlayerPath('/mosaic/a/b')).toBe(false);
        expect(legacyMosaicRedirect({ t: 's1,m2', a: 'x50' })).toEqual({
            path: '/mosaic/new',
            query: { t: 's1,m2', a: 'x50' },
        });
        expect(legacyMosaicRedirect({})).toBeNull();
        expect(legacyMosaicRedirect({ t: '' })).toBeNull();
    });
});

describe('tiles', () => {
    test('saved tiles to sources and back', () => {
        expect(savedTileSource({ kind: 'scene', scene_id: 4 })).toEqual(scene(4));
        expect(savedTileSource({ kind: 'marker', marker_id: 9 })).toEqual(marker(9));
        expect(savedTileSource({ kind: 'range', scene_id: 4, start: 10, end: 20 })).toEqual({
            kind: 'range',
            sceneId: 4,
            start: 10,
            end: 20,
        });
        expect(savedTileSource({ kind: 'range', scene_id: 4, start: 20, end: 10 })).toBeNull();
        expect(savedTileSource({ kind: 'range', scene_id: 4, start: 0, end: 10.8 })).toEqual({
            kind: 'range',
            sceneId: 4,
            start: 0,
            end: 10.8,
        });
        expect(savedTileSource({ kind: 'range', scene_id: 4, end: 10.8 })).toEqual({
            kind: 'range',
            sceneId: 4,
            start: 0,
            end: 10.8,
        });
        expect(savedTileSource({ kind: 'range', scene_id: 4 })).toBeNull();
        expect(savedTileSource({ kind: 'marker' })).toBeNull();
        expect(sourceTileInput(scene(4))).toEqual({ kind: 'scene', scene_id: 4 });
        expect(sourceTileInput(marker(9), { volume: 0.456, muted: true })).toEqual({
            kind: 'marker',
            marker_id: 9,
            volume: 46,
            muted: true,
        });
        expect(sourceTileInput({ kind: 'range', sceneId: 2, start: 1.26, end: 3 })).toEqual({
            kind: 'range',
            scene_id: 2,
            start: 1.3,
            end: 3,
        });
    });

    test('A-B loop to a range tile', () => {
        expect(abLoopSource(5, 12.34, 45.67, 600)).toEqual({
            kind: 'range',
            sceneId: 5,
            start: 12.3,
            end: 45.7,
        });
        expect(abLoopSource(5, 590, 700, 600)).toEqual({
            kind: 'range',
            sceneId: 5,
            start: 590,
            end: 600,
        });
        expect(abLoopSource(5, null, 40)).toBeNull();
        expect(abLoopSource(5, 10, null)).toBeNull();
        expect(abLoopSource(5, 10, 10.02)).toBeNull();
        expect(abLoopSource(5, -3, 4)).toEqual({ kind: 'range', sceneId: 5, start: 0, end: 4 });
        expect(formatMosaicRange(83, 105)).toBe('1:23-1:45');
        expect(formatMosaicRange(3725, 3730)).toBe('1:02:05-1:02:10');
    });

    test('previews of a card', () => {
        const m = saved('a', ['s1', 's2'], '2026-01-01T00:00:00Z');
        m.tiles[1]!.preview_scene_id = 0;
        expect(mosaicPreviewIds(m)).toEqual([1, 0]);
        expect(mosaicPreviewColumns(1)).toBe(1);
        expect(mosaicPreviewColumns(4)).toBe(2);
        expect(mosaicPreviewColumns(9)).toBe(3);
    });
});

describe('state', () => {
    test('saved mosaic to state and body', () => {
        const m = saved('a', ['s1', 's2'], '2026-01-01T00:00:00Z', {
            master_volume: 70,
            focus_index: 1,
        });
        m.tiles[1] = tile('s2', { volume: 40, muted: true });
        const s = savedMosaicState(m);
        expect(keys(s)).toEqual(['s1', 's2']);
        expect(s.audios[1]).toEqual({ volume: 0.4, muted: true });
        expect(s.master).toBe(0.7);
        expect(s.focus).toBe(1);
        expect(mosaicStateBody(s, 3)).toEqual({
            expected_version: 3,
            name: 'a',
            tiles: [
                { kind: 'scene', scene_id: 1, volume: 100, muted: false },
                { kind: 'scene', scene_id: 2, volume: 40, muted: true },
            ],
            master_volume: 70,
            focus_index: 1,
            layout: 'smart',
        });
        expect(savedMosaicState({ ...m, layout: 'grid' }).layout).toBe('grid');
    });

    test('a malformed tile is left out, the focus follows', () => {
        const m = saved('a', ['s1', 's2', 's3'], '2026-01-01T00:00:00Z', { focus_index: 2 });
        m.tiles[0] = { ...m.tiles[0]!, kind: 'marker', marker_id: undefined };
        const s = savedMosaicState(m);
        expect(keys(s)).toEqual(['s2', 's3']);
        expect(s.focus).toBe(1);
    });

    test('same state: volumes in percent', () => {
        const a = state([scene(1)]);
        expect(sameMosaicState(a, { ...a, audios: [{ volume: 1.0001, muted: false }] })).toBe(true);
        expect(sameMosaicState(a, { ...a, audios: [{ volume: 0.9, muted: false }] })).toBe(false);
        expect(sameMosaicState(a, { ...a, name: 'N' })).toBe(false);
        expect(sameMosaicState(a, { ...a, focus: 0 })).toBe(false);
        expect(sameMosaicState(a, { ...a, layout: 'grid' })).toBe(false);
        expect(sameMosaicState(a, state([scene(2)]))).toBe(false);
    });
});

describe('rebaseMosaicState', () => {
    const base = state([scene(1), scene(2), scene(3)]);

    test('no local change: the saved state', () => {
        const server = state([scene(1), scene(2), scene(3), marker(4)]);
        const out = rebaseMosaicState(base, base, server);
        expect(sameMosaicState(out, server)).toBe(true);
    });

    test('a tile added elsewhere joins the local reorder and sound changes', () => {
        const local = state([scene(3), scene(1), scene(2)]);
        local.audios = [
            { volume: 0.5, muted: false },
            { volume: 1, muted: false },
            { volume: 1, muted: true },
        ];
        const server = state([scene(1), scene(2), scene(3), marker(9)]);
        const out = rebaseMosaicState(base, local, server);
        expect(keys(out)).toEqual(['s3', 's1', 's2', 'm9']);
        expect(out.audios[0]).toEqual({ volume: 0.5, muted: false });
        expect(out.audios[3]).toEqual(server.audios[3]!);
    });

    test('removals on both sides, additions on both sides', () => {
        const local = state([scene(1), scene(3), marker(7)]); // removed s2, added m7
        const server = state([scene(2), scene(3), marker(8)]); // removed s1, added m8
        const out = rebaseMosaicState(base, local, server);
        expect(keys(out)).toEqual(['s3', 'm8', 'm7']);
    });

    test('sound changed elsewhere is kept when the page did not touch it', () => {
        const server = state([scene(1), scene(2), scene(3)]);
        server.audios[1] = { volume: 0.2, muted: false };
        server.master = 0.6;
        const local = state([scene(1), scene(2), scene(3)], { name: 'Renamed' });
        const out = rebaseMosaicState(base, local, server);
        expect(out.audios[1]).toEqual({ volume: 0.2, muted: false });
        expect(out.master).toBe(0.6);
        expect(out.name).toBe('Renamed');
    });

    test('the layout: the local choice when changed, else the saved one', () => {
        const server = state([scene(1), scene(2), scene(3)], { layout: 'grid' });
        expect(rebaseMosaicState(base, base, server).layout).toBe('grid');
        const local = state([scene(1), scene(2), scene(3)], { layout: 'grid' });
        const smartServer = state([scene(1), scene(2), scene(3)], { name: 'X' });
        expect(rebaseMosaicState(base, local, smartServer).layout).toBe('grid');
    });

    test('the big tile follows its tile, the local choice wins', () => {
        const server = state([marker(5), scene(1), scene(2), scene(3)], { focus: 2 }); // s2 big
        expect(rebaseMosaicState(base, base, server).focus).toBe(2);
        const local = state([scene(1), scene(2), scene(3)], { focus: 0 }); // s1 big
        const out = rebaseMosaicState(base, local, server);
        expect(keys(out)[out.focus]).toBe('s1');
        // the big tile was removed elsewhere
        const gone = state([scene(1), scene(3)]);
        expect(
            rebaseMosaicState(
                state([scene(1), scene(2)], { focus: 1 }),
                state([scene(1), scene(2)], { focus: 1 }),
                gone,
            ).focus,
        ).toBe(-1);
    });

    test('never more than the cap', () => {
        const nine = Array.from({ length: MOSAIC_MAX_TILES }, (_, i) => scene(i + 1));
        const b = state(nine.slice(0, 8));
        const local = state([...nine.slice(0, 8), marker(100)]);
        const server = state([...nine.slice(0, 8), marker(200)]);
        const out = rebaseMosaicState(b, local, server);
        expect(out.sources).toHaveLength(MOSAIC_MAX_TILES);
        expect(keys(out)).toContain('m100');
    });
});

describe('Add to mosaic menu', () => {
    const list = [
        saved('old', ['s1'], '2026-01-01T00:00:00Z'),
        saved(
            'full',
            ['s1', 's2', 's3', 's4', 's5', 's6', 's7', 's8', 's9'],
            '2026-01-03T00:00:00Z',
        ),
        saved('recent', ['s2'], '2026-01-05T00:00:00Z'),
    ];

    test('most recently used first', () => {
        expect(sortMosaicsByUse(list).map((m) => m.uuid)).toEqual(['recent', 'full', 'old']);
    });

    test('status per mosaic', () => {
        const entries = mosaicMenuEntries(list, ['s1']);
        expect(entries.map((e) => [e.uuid, e.status])).toEqual([
            ['recent', 'ok'],
            ['full', 'present'],
            ['old', 'present'],
        ]);
        const other = mosaicMenuEntries(list, ['m42']);
        expect(other.find((e) => e.uuid === 'full')!.status).toBe('full');
        expect(other.find((e) => e.uuid === 'recent')).toMatchObject({ count: 1, missing: 1 });
        // several at once: they must all fit
        const eight = saved(
            'eight',
            ['s1', 's2', 's3', 's4', 's5', 's6', 's7', 's8'],
            '2026-01-06T00:00:00Z',
        );
        expect(mosaicMenuEntries([eight], ['m1', 'm2'])[0]!.status).toBe('full');
        expect(mosaicMenuEntries([eight], ['s1', 'm2'])[0]!.status).toBe('ok');
    });

    test('errors and events', () => {
        expect(
            isMosaicVersionConflict({ status: 409, body: { code: 'MOSAIC_VERSION_CONFLICT' } }),
        ).toBe(true);
        expect(isMosaicVersionConflict({ status: 409, body: { code: 'OTHER' } })).toBe(false);
        expect(isMosaicVersionConflict({ status: 400 })).toBe(false);
        expect(isMosaicFullError({ status: 400, body: { code: 'MOSAIC_FULL' } })).toBe(true);
        expect(isMosaicFullError(new Error('x'))).toBe(false);
        expect(parseMosaicChanged({ uuid: 'u', version: 3, what: 'updated' })).toEqual({
            uuid: 'u',
            version: 3,
            what: 'updated',
        });
        expect(parseMosaicChanged({ uuid: 'u', what: 'renamed' })).toBeNull();
        expect(parseMosaicChanged(null)).toBeNull();
    });
});
