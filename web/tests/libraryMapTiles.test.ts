import { describe, expect, test } from 'bun:test';
import { mapHours, mapTiles } from '../app/utils/libraryMapTiles';
import { defaultMapState } from '../app/utils/libraryMap';
import type { LibraryMapLevel, LibraryMapZone } from '../app/types/libraryMap';

const zone = (ref: string, scenes: number, watched = 0, extra = {}): LibraryMapZone => ({
    ref,
    name: `Zone ${ref}`,
    scenes,
    duration: scenes * 3600,
    watched,
    watched_duration: watched * 3600,
    covers: [],
    ...extra,
});

const level = (patch: Partial<LibraryMapLevel> = {}): LibraryMapLevel => ({
    path: [],
    total: { scenes: 1000, duration: 0 },
    watched: { scenes: 10, duration: 0 },
    overlaps: true,
    zones_total: 2,
    zones_started: 1,
    zones_done: 0,
    zones: [zone('tag:1', 300, 30), zone('tag:2', 100)],
    none: null,
    others: null,
    neglected: [],
    ...patch,
});

describe('mapTiles', () => {
    test('one tile per zone, to scale, nothing named in the dark', () => {
        const tiles = mapTiles(level(), defaultMapState(), { showNames: false });
        expect(tiles.map((t) => [t.key, t.weight, t.label])).toEqual([
            ['tag:1', 300, 'Zone tag:1'],
            ['tag:2', 100, '???'],
        ]);
        expect(tiles[0]!.detail).toBe('10% · 300 scenes');
        expect(tiles[0]!.query).toEqual({ by: 'actors', in: ['tag:1'] });
        // the name is nowhere, tooltip included
        expect(JSON.stringify({ ...tiles[1]!, zone: null })).not.toContain('Zone tag:2');
        expect(tiles[1]!.description).toBe('Unexplored zone: 0 of 100 scenes explored');
        expect(mapTiles(level(), defaultMapState(), { showNames: true })[1]!.label).toBe(
            'Zone tag:2',
        );
    });

    test('by duration', () => {
        const state = { ...defaultMapState(), size: 'duration' as const };
        const tiles = mapTiles(level(), state, { showNames: false });
        expect(tiles[0]!.weight).toBe(300 * 3600);
        expect(tiles[0]!.detail).toBe('10% · 300 h');
        expect(mapHours(90)).toBe('2 min');
        expect(mapHours(5400)).toBe('1.5 h');
    });

    test('the scenes without a value: shown, capped and said so, or hidden', () => {
        const l = level({ none: zone('tag:none', 90000, 3, { none: true, name: 'No tag' }) });
        const tiles = mapTiles(l, defaultMapState(), { showNames: false });
        const none = tiles[2]!;
        expect(none.label).toBe('No tag');
        expect(none.capped).toBe(true);
        expect(none.weight / (none.weight + 400)).toBeCloseTo(0.35, 9);
        expect(none.description).toContain('90,000 scenes');
        expect(none.description).toContain('drawn smaller');
        const hidden = { ...defaultMapState(), hideNone: true };
        expect(mapTiles(l, hidden, { showNames: false })).toHaveLength(2);
        // alone, it takes the map
        const alone = level({ zones: [], none: zone('tag:none', 50, 0, { none: true }) });
        expect(mapTiles(alone, defaultMapState(), { showNames: false })[0]!.weight).toBe(50);
    });

    test('the smaller zones open further in the list', () => {
        const l = level({ others: { zones: 1300, scenes: 80000, duration: 0 } });
        const others = mapTiles(l, defaultMapState(), { showNames: false })[2]!;
        expect(others.zone).toBeNull();
        expect(others.label).toBe('1,300 more tags');
        expect(others.query).toEqual({ offset: '2' });
        expect(others.weight / (others.weight + 400)).toBeCloseTo(0.15, 9);
    });

    test('with a friend', () => {
        const tiles = mapTiles(level(), defaultMapState(), {
            showNames: false,
            comparison: { overall: null, zones: { 'tag:1': { mine: 'some', theirs: 'most' } } },
        });
        expect(tiles.map((t) => t.comparison)).toEqual(['theirs', 'unknown']);
        expect(tiles[0]!.description).toContain('you know a little, they know most of it');
        expect(tiles[1]!.label).toBe('???');
    });
});
