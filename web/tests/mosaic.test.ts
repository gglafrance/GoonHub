import { describe, expect, test } from 'bun:test';
import {
    MOSAIC_MAX_TILES,
    bestGrid,
    clampSeek,
    effectiveVolume,
    isAudible,
    isSolo,
    markerPlayRange,
    mosaicGridStyle,
    mosaicLocation,
    mosaicSourceKey,
    muteAll,
    newTileAudio,
    parseMasterVolume,
    parseMosaicAudio,
    parseMosaicFocus,
    parseMosaicSourceKey,
    parseMosaicSources,
    randomSeekTime,
    sceneSources,
    serializeMasterVolume,
    serializeMosaicAudio,
    serializeMosaicFocus,
    serializeMosaicSources,
    shuffled,
    soloMix,
    timelinePercent,
    unmuteAll,
    unmuted,
} from '../app/utils/mosaic';
import type { MosaicAudio, MosaicSource } from '../app/utils/mosaic';
import { MOSAIC_SHORTCUTS, mosaicKeyAction } from '../app/utils/mosaicShortcuts';

const on = (volume = 1): MosaicAudio => ({ volume, muted: false });
const off = (volume = 1): MosaicAudio => ({ volume, muted: true });

describe('source keys', () => {
    test('round trip', () => {
        const sources: MosaicSource[] = [
            { kind: 'scene', sceneId: 12 },
            { kind: 'marker', markerId: 56 },
            { kind: 'range', sceneId: 34, start: 30, end: 61.25 },
        ];
        const raw = serializeMosaicSources(sources);
        expect(raw).toBe('s12,m56,r34@30-61.3');
        expect(parseMosaicSources(raw)).toEqual([
            sources[0]!,
            sources[1]!,
            { kind: 'range', sceneId: 34, start: 30, end: 61.3 },
        ]);
    });

    test('invalid keys are dropped', () => {
        for (const key of ['', 's', 's0', 's-1', 'x12', 'm1.5', 'r3@60-30', 'r3@5', 's01']) {
            expect(parseMosaicSourceKey(key)).toBeNull();
        }
    });

    test('duplicates dropped and capped', () => {
        const raw = Array.from({ length: 12 }, (_, i) => `s${i + 1}`).join(',');
        expect(parseMosaicSources(`s1,s1,${raw}`)).toHaveLength(MOSAIC_MAX_TILES);
        expect(parseMosaicSources('s1,s1,m1').map(mosaicSourceKey)).toEqual(['s1', 'm1']);
    });

    test('location of the mosaic page', () => {
        expect(mosaicLocation(sceneSources([3, 4]))).toEqual({
            path: '/mosaic/new',
            query: { t: 's3,s4' },
        });
        expect(mosaicLocation([])).toEqual({ path: '/mosaic/new', query: {} });
        const many = sceneSources(Array.from({ length: 20 }, (_, i) => i + 1));
        expect(mosaicLocation(many).query.t!.split(',')).toHaveLength(MOSAIC_MAX_TILES);
    });
});

describe('audio state in the URL', () => {
    test('new tiles: only the first one is heard', () => {
        expect(newTileAudio(0)).toEqual(on());
        expect(newTileAudio(1)).toEqual(off());
        expect(newTileAudio(5)).toEqual(off());
    });

    test('default mix is left out of the URL', () => {
        expect(serializeMosaicAudio([newTileAudio(0), newTileAudio(1)])).toBe('');
        expect(serializeMosaicAudio([])).toBe('');
    });

    test('round trip of a custom mix', () => {
        const mix = [on(0.8), on(0.35), off(1)];
        const raw = serializeMosaicAudio(mix);
        expect(raw).toBe('80,35,x100');
        expect(parseMosaicAudio(raw, 3)).toEqual(mix);
    });

    test('missing or invalid entries get the defaults', () => {
        expect(parseMosaicAudio('', 2)).toEqual([on(), off()]);
        expect(parseMosaicAudio('abc,x50', 3)).toEqual([on(), off(0.5), off()]);
        expect(parseMosaicAudio('250', 1)).toEqual([on(1)]);
    });

    test('master volume', () => {
        expect(parseMasterVolume('')).toBe(1);
        expect(parseMasterVolume('40')).toBe(0.4);
        expect(parseMasterVolume('nope')).toBe(1);
        expect(serializeMasterVolume(1)).toBe('');
        expect(serializeMasterVolume(0.25)).toBe('25');
    });

    test('focus is 1-based in the URL', () => {
        expect(parseMosaicFocus('2', 3)).toBe(1);
        expect(parseMosaicFocus('4', 3)).toBe(-1);
        expect(parseMosaicFocus('0', 3)).toBe(-1);
        expect(parseMosaicFocus('', 3)).toBe(-1);
        expect(serializeMosaicFocus(1)).toBe('2');
        expect(serializeMosaicFocus(-1)).toBe('');
    });
});

describe('audio mix', () => {
    test('several tiles can be heard together', () => {
        const mix = [on(1), on(0.5), off()];
        expect(mix.filter((a) => isAudible(a, 1))).toHaveLength(2);
        expect(effectiveVolume(on(0.5), 0.5)).toBe(0.25);
        expect(isAudible(on(0.5), 0)).toBe(false);
        expect(isAudible(on(0), 1)).toBe(false);
    });

    test('mute all keeps the volumes, unmute all brings silent tiles to full volume', () => {
        const muted = muteAll([on(0.3), off(0.7)]);
        expect(muted).toEqual([off(0.3), off(0.7)]);
        expect(unmuteAll([off(0.3), off(0)])).toEqual([on(0.3), on(1)]);
        expect(unmuted(off(0))).toEqual(on(1));
    });

    test('solo', () => {
        const mix = [on(0.4), on(0.6), off(0.2)];
        const solo = soloMix(mix, 2);
        expect(solo).toEqual([off(0.4), off(0.6), on(0.2)]);
        expect(isSolo(solo, 2)).toBe(true);
        expect(isSolo(solo, 0)).toBe(false);
        expect(isSolo(mix, 0)).toBe(false);
        // a single tile is never "solo"
        expect(isSolo([on()], 0)).toBe(false);
        // nothing heard with the master at 0
        expect(isSolo(solo, 2, 0)).toBe(false);
    });
});

describe('grid', () => {
    test('one column on a phone held upright', () => {
        expect(bestGrid(3, 360, 640)).toEqual({ cols: 1, rows: 3 });
    });

    test('wide screen', () => {
        expect(bestGrid(1, 1920, 1000)).toEqual({ cols: 1, rows: 1 });
        expect(bestGrid(2, 1920, 1000)).toEqual({ cols: 2, rows: 1 });
        expect(bestGrid(4, 1920, 1000)).toEqual({ cols: 2, rows: 2 });
        expect(bestGrid(9, 1920, 1000)).toEqual({ cols: 3, rows: 3 });
    });

    test('no empty column', () => {
        for (let n = 1; n <= MOSAIC_MAX_TILES; n++) {
            const { cols, rows } = bestGrid(n, 1600, 900);
            expect(cols * rows).toBeGreaterThanOrEqual(n);
            expect((cols - 1) * rows).toBeLessThan(n);
        }
    });

    test('unknown size: a square-ish grid', () => {
        expect(bestGrid(5, 0, 0)).toEqual({ cols: 3, rows: 2 });
    });

    test('focused tile beside the others, or above on a portrait box', () => {
        const wide = mosaicGridStyle(4, 1, 1600, 900);
        expect(wide.focused).toEqual({ gridColumn: '1', gridRow: '1 / -1' });
        expect(wide.rows).toBe('repeat(3, minmax(0, 1fr))');
        const tall = mosaicGridStyle(4, 0, 400, 800);
        expect(tall.focused).toEqual({ gridColumn: '1 / -1', gridRow: '1' });
        expect(tall.columns).toBe('repeat(3, minmax(0, 1fr))');
        // two side columns past 4 other tiles
        expect(mosaicGridStyle(9, 0, 1600, 900).rows).toBe('repeat(4, minmax(0, 1fr))');
        // no focus, or a single tile: the automatic grid
        expect(mosaicGridStyle(4, -1, 1600, 900).focused).toBeNull();
        expect(mosaicGridStyle(1, 0, 1600, 900).focused).toBeNull();
    });
});

describe('ranges and seeking', () => {
    test('marker range', () => {
        expect(markerPlayRange(10, 25)).toEqual({ start: 10, end: 25 });
        expect(markerPlayRange(10, null)).toEqual({ start: 10, end: 40 });
        expect(markerPlayRange(10, null, 0, 5)).toEqual({ start: 10, end: 15 });
        // cut at the end of the scene
        expect(markerPlayRange(100, null, 110)).toEqual({ start: 100, end: 110 });
        // an end before the start counts as no end
        expect(markerPlayRange(10, 5, 0, 20)).toEqual({ start: 10, end: 30 });
    });

    test('seeks stay inside the tile', () => {
        expect(clampSeek(5, { start: 10, end: 20 }, 100)).toBe(10);
        expect(clampSeek(25, { start: 10, end: 20 }, 100)).toBe(20);
        expect(clampSeek(-3, null, 100)).toBe(0);
        expect(clampSeek(200, null, 100)).toBe(99.5);
        expect(clampSeek(Number.NaN, null, 100)).toBe(0);
    });

    test('random seek', () => {
        expect(randomSeekTime({ start: 10, end: 20 }, 100, () => 0.5)).toBe(15);
        expect(randomSeekTime(null, 100, () => 0.999)).toBeLessThan(95.1);
        expect(randomSeekTime(null, 0, () => 0.5)).toBe(0);
    });

    test('timeline percent', () => {
        expect(timelinePercent(15, { start: 10, end: 20 })).toBe(50);
        expect(timelinePercent(5, { start: 10, end: 20 })).toBe(0);
        expect(timelinePercent(5, { start: 0, end: 0 })).toBe(0);
    });

    test('shuffle keeps every item', () => {
        const items = [1, 2, 3, 4, 5];
        let seed = 1;
        const rand = () => ((seed = (seed * 16807) % 2147483647) - 1) / 2147483646;
        const out = shuffled(items, rand);
        expect([...out].sort()).toEqual(items);
        expect(items).toEqual([1, 2, 3, 4, 5]);
    });
});

describe('keyboard', () => {
    const key = (k: string, mods: Partial<KeyboardEvent> = {}) =>
        mosaicKeyAction({
            key: k,
            shiftKey: false,
            ctrlKey: false,
            metaKey: false,
            altKey: false,
            ...mods,
        } as KeyboardEvent);

    test('actions', () => {
        expect(key(' ')).toEqual({ kind: 'toggleAll' });
        expect(key('m')).toEqual({ kind: 'muteAll' });
        expect(key('3')).toEqual({ kind: 'select', index: 2 });
        expect(key('s')).toEqual({ kind: 'solo' });
        expect(key('S', { shiftKey: true })).toEqual({ kind: 'shuffle' });
        expect(key('R', { shiftKey: true })).toEqual({ kind: 'random', all: true });
        expect(key('ArrowLeft')).toEqual({ kind: 'seek', delta: -10 });
        expect(key('?', { shiftKey: true })).toEqual({ kind: 'help' });
    });

    test('mute all, unmute all and the layout', () => {
        expect(key('m')).toEqual({ kind: 'muteAll' });
        expect(key('M', { shiftKey: true })).toEqual({ kind: 'unmuteAll' });
        expect(key('l')).toEqual({ kind: 'layout' });
        expect(key('L')).toEqual({ kind: 'layout' });
        const listed = MOSAIC_SHORTCUTS.flatMap((s) => s.keys);
        expect(listed).toContain('Shift M');
        expect(listed).toContain('L');
        expect(key('o')).toEqual({ kind: 'jizzAll' });
        expect(key('O', { shiftKey: true })).toEqual({ kind: 'jizzAll' });
        expect(listed).toContain('O');
    });

    test('modifiers and other keys are left alone', () => {
        expect(key('k', { ctrlKey: true })).toBeNull();
        expect(key('m', { altKey: true })).toBeNull();
        expect(key('0')).toBeNull();
        expect(key('q')).toBeNull();
    });

    test('every listed shortcut has a description', () => {
        for (const s of MOSAIC_SHORTCUTS) {
            expect(s.keys.length).toBeGreaterThan(0);
            expect(s.description.length).toBeGreaterThan(0);
        }
    });
});
