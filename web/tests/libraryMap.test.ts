import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import {
    MAP_GROUPINGS,
    MAX_SEEN_ZONES,
    cappedTileSize,
    compareLevels,
    coverCounts,
    defaultMapState,
    expeditionHeader,
    expeditionItemQuery,
    expeditionItems,
    fogOpening,
    formatShare,
    isExpeditionQuery,
    mapCrumbs,
    mapGroupingsIn,
    mapQuery,
    mapZoneLimit,
    openMapZone,
    parseExpedition,
    parseMapQuery,
    parseSeenShares,
    rememberShares,
    seenKey,
    sortMapZones,
    zoneLabel,
    zoneShare,
} from '../app/utils/libraryMap';
import type { MapState } from '../app/utils/libraryMap';
import type { LibraryMapZone } from '../app/types/libraryMap';
import type { SceneListItem } from '../app/types/scene';

const zone = (ref: string, scenes: number, watched = 0, extra = {}): LibraryMapZone => ({
    ref,
    name: `Zone ${ref}`,
    scenes,
    duration: scenes * 100,
    watched,
    watched_duration: watched * 100,
    covers: [],
    ...extra,
});

const state = (patch: Partial<MapState> = {}): MapState => ({ ...defaultMapState(), ...patch });

describe('groupings', () => {
    test('same as the server', () => {
        const go = readFileSync(
            join(import.meta.dir, '../../internal/data/library_map_repository.go'),
            'utf8',
        );
        const ids = [...go.matchAll(/LibraryMapBy\w+\s+LibraryMapGrouping = "(\w+)"/g)].map(
            (m) => m[1]!,
        );
        expect(ids.length).toBeGreaterThan(0);
        expect(MAP_GROUPINGS.map((g) => g.id as string).sort()).toEqual(ids.sort());
    });

    test('a place is not split by what it already is, except folders', () => {
        expect(mapGroupingsIn([])).toHaveLength(MAP_GROUPINGS.length);
        expect(mapGroupingsIn(['tag:1'])).not.toContain('tags');
        expect(mapGroupingsIn(['folder:1:a'])).toContain('folders');
        expect(mapGroupingsIn(['files:1:a'])).not.toContain('folders');
        expect(mapGroupingsIn(['folder:none'])).not.toContain('folders');
    });
});

describe('state in the URL', () => {
    test('defaults give an empty query', () => {
        expect(mapQuery(state())).toEqual({});
        expect(parseMapQuery({})).toEqual(state());
    });

    test('round trip', () => {
        for (const s of [
            state({ by: 'actors', path: ['tag:1'], size: 'duration', view: 'list', offset: 90 }),
            state({ by: 'folders', path: ['folder:2:a/b c'], hideNone: true, friend: 12 }),
            state({ by: 'scenes', path: ['tag:1', 'actor:none'], show: 'dark', page: 3 }),
            state({ by: 'tags', path: ['actor:4'] }),
        ]) {
            expect(parseMapQuery(mapQuery(s))).toEqual(s);
        }
    });

    test('anything else is ignored', () => {
        expect(
            parseMapQuery({
                by: 'tags',
                in: ['tag:1', 'tag:2', 'nope:3', null, 'x'],
                size: 'weight',
                offset: '-4',
                with: 'bob',
                page: '1.5',
                show: 'all',
            }),
        ).toEqual(state({ by: 'actors', path: ['tag:1'] }));
        expect(parseMapQuery({ by: ['studios', 'tags'] }).by).toBe('studios');
        expect(parseMapQuery({ in: 'actor:3' }).path).toEqual(['actor:3']);
    });
});

describe('zooming in', () => {
    test('a tag into its actors, then the scenes', () => {
        const tag = openMapZone(state({ offset: 90 }), zone('tag:1', 500));
        expect(tag).toMatchObject({ by: 'actors', path: ['tag:1'], offset: 0 });
        const actor = openMapZone(tag, zone('actor:3', 100));
        expect(actor).toMatchObject({ by: 'scenes', path: ['tag:1', 'actor:3'] });
        expect(openMapZone(state({ by: 'actors' }), zone('actor:3', 100)).by).toBe('tags');
    });

    test('a folder into its subfolders, its files as scenes', () => {
        const root = openMapZone(state({ by: 'folders' }), zone('folder:1:', 500));
        expect(root).toMatchObject({ by: 'folders', path: ['folder:1:'] });
        expect(openMapZone(root, zone('folder:1:a', 500))).toMatchObject({
            by: 'folders',
            path: ['folder:1:a'],
        });
        expect(openMapZone(root, zone('files:1:', 500, 0, { scenes_only: true }))).toMatchObject({
            by: 'scenes',
            path: ['files:1:'],
        });
    });

    test('small zones open as scenes', () => {
        expect(openMapZone(state(), zone('tag:1', 24)).by).toBe('scenes');
        expect(openMapZone(state(), zone('tag:1', 25)).by).toBe('actors');
    });

    test('breadcrumb: each step goes back to its zones', () => {
        const at = state({ by: 'scenes', path: ['tag:1', 'actor:3'], page: 4, size: 'duration' });
        const zones = [
            { ref: 'tag:1', name: 'Solo', known: true },
            { ref: 'actor:3', name: 'Bob', known: false },
        ];
        const crumbs = mapCrumbs(at, zones, true);
        expect(crumbs.map((c) => c.name)).toEqual(['Library', 'Solo', 'Bob']);
        expect(mapCrumbs(at, zones, false).map((c) => c.name)).toEqual(['Library', 'Solo', '???']);
        expect(crumbs.map((c) => c.state.by)).toEqual(['tags', 'actors', 'scenes']);
        expect(crumbs.map((c) => c.state.path.length)).toEqual([0, 1, 2]);
        expect(crumbs[0]!.state).toMatchObject({ page: 1, size: 'duration' });
    });

    test('breadcrumb of folders', () => {
        const crumbs = mapCrumbs(
            state({ by: 'scenes', path: ['files:2:a/b'] }),
            [{ ref: 'files:2:a/b', name: 'Videos', known: true }],
            false,
        );
        expect(crumbs.map((c) => c.name)).toEqual([
            'Library',
            'Videos',
            'a',
            'b',
            'Files in this folder',
        ]);
        expect(crumbs[2]!.state).toMatchObject({ by: 'folders', path: ['folder:2:a'] });
        expect(crumbs[0]!.state.by).toBe('folders');
    });
});

describe('fog', () => {
    test('share of a zone', () => {
        expect(zoneShare(zone('tag:1', 10, 0), 'scenes')).toBe(0);
        expect(zoneShare(zone('tag:1', 10, 5), 'scenes')).toBe(0.5);
        expect(zoneShare(zone('tag:1', 10, 10), 'duration')).toBe(1);
        const long = zone('tag:1', 10, 1, { duration: 1000, watched_duration: 900 });
        expect(zoneShare(long, 'duration')).toBe(0.9);
        // everything of known duration was watched, not every scene
        const unknown = zone('tag:1', 10, 9, { duration: 900, watched_duration: 900 });
        expect(zoneShare(unknown, 'duration')).toBeLessThan(1);
        expect(zoneShare(zone('tag:1', 0, 0, { duration: 0 }), 'duration')).toBe(0);
    });

    test('the fog recedes with the share, whole only at the ends', () => {
        expect(fogOpening(0)).toBe(0);
        expect(fogOpening(0.0001)).toBe(8);
        expect(fogOpening(0.5)).toBe(50);
        expect(fogOpening(0.999)).toBe(94);
        expect(fogOpening(1)).toBe(100);
    });

    test('percentages never round up to done nor down to nothing', () => {
        expect(formatShare(0, 95000)).toBe('0%');
        expect(formatShare(1, 95000)).toBe('<0.1%');
        expect(formatShare(94999, 95000)).toBe('99%');
        expect(formatShare(95000, 95000)).toBe('100%');
        expect(formatShare(32, 1000)).toBe('3.2%');
        expect(formatShare(47, 100)).toBe('47%');
        expect(formatShare(0, 0)).toBe('0%');
    });

    test('names of the unexplored zones are hidden', () => {
        expect(zoneLabel(zone('tag:1', 10), false)).toBe('???');
        expect(zoneLabel(zone('tag:1', 10), true)).toBe('Zone tag:1');
        expect(zoneLabel(zone('tag:1', 10, 1), false)).toBe('Zone tag:1');
        expect(zoneLabel(zone('tag:none', 10, 0, { none: true }), false)).toBe('Zone tag:none');
    });
});

describe('drawing', () => {
    test('fewer zones on a phone, never more than the instance allows', () => {
        expect(mapZoneLimit(390, 120)).toBe(20);
        expect(mapZoneLimit(1400, 120)).toBe(90);
        expect(mapZoneLimit(1400, 30)).toBe(30);
    });

    test('capped tiles', () => {
        const { size, capped } = cappedTileSize(92000, 3000, 0.25);
        expect(capped).toBe(true);
        expect(size / (size + 3000)).toBeCloseTo(0.25, 9);
        expect(cappedTileSize(10, 3000, 0.25)).toEqual({ size: 10, capped: false });
        expect(cappedTileSize(10, 0, 0.25)).toEqual({ size: 10, capped: false });
    });

    test('thumbnails: one each first, within the total', () => {
        const tiles = [
            { area: 90000, covers: 4 },
            { area: 20000, covers: 4 },
            { area: 5000, covers: 4 },
            { area: 100, covers: 4 },
            { area: 90000, covers: 0 },
        ];
        expect(coverCounts(tiles, 100)).toEqual([4, 2, 1, 0, 0]);
        expect(coverCounts(tiles, 4)).toEqual([2, 1, 1, 0, 0]);
        expect(coverCounts(tiles, 1)).toEqual([1, 0, 0, 0, 0]);
        const many = Array.from({ length: 200 }, () => ({ area: 50000, covers: 4 }));
        expect(coverCounts(many, 80).reduce((a, b) => a + b, 0)).toBe(80);
    });

    test('list order, unknown names last', () => {
        const zones = [zone('tag:1', 10, 10), zone('tag:2', 30, 0), zone('tag:3', 20, 1)];
        const order = (...args: [Parameters<typeof sortMapZones>[1], boolean, boolean?]) =>
            sortMapZones(zones, args[0], args[1], 'scenes', args[2] ?? false).map((z) => z.ref);
        expect(order('size', true)).toEqual(['tag:2', 'tag:3', 'tag:1']);
        expect(order('share', false)).toEqual(['tag:2', 'tag:3', 'tag:1']);
        expect(order('unexplored', true)).toEqual(['tag:2', 'tag:3', 'tag:1']);
        expect(order('name', false)).toEqual(['tag:1', 'tag:3', 'tag:2']);
        expect(order('name', true)).toEqual(['tag:3', 'tag:1', 'tag:2']);
        expect(order('name', false, true)).toEqual(['tag:1', 'tag:2', 'tag:3']);
    });
});

describe('comparison', () => {
    test('who knows it better', () => {
        expect(compareLevels({ mine: 'little', theirs: 'much' })).toBe('theirs');
        expect(compareLevels({ mine: 'most', theirs: 'some' })).toBe('mine');
        expect(compareLevels({ mine: 'part', theirs: 'part' })).toBe('both');
        expect(compareLevels({ mine: 'little', theirs: 'little' })).toBe('dark');
        expect(compareLevels(undefined)).toBe('unknown');
    });
});

describe('zones seen lit', () => {
    test('storage is validated and bounded', () => {
        expect(parseSeenShares(null)).toEqual({});
        expect(parseSeenShares('nope')).toEqual({});
        expect(parseSeenShares('[1]')).toEqual({});
        expect(parseSeenShares('{"tag:1": 0.5, "tag:2": "x", "tag:3": 7}')).toEqual({
            'tag:1': 0.5,
        });
        const old = Object.fromEntries(
            Array.from({ length: MAX_SEEN_ZONES }, (_, i) => [`tag:${i}`, 0.1]),
        );
        const next = rememberShares(old, { 'tag:0': 0.2, 'tag:x': 0.3 });
        expect(Object.keys(next)).toHaveLength(MAX_SEEN_ZONES);
        expect(next['tag:0']).toBe(0.2);
        expect(next['tag:x']).toBe(0.3);
        expect(next['tag:1']).toBeUndefined();
        expect(seenKey(['tag:1'], 'actor:2')).not.toBe(seenKey([], 'actor:2'));
    });
});

describe('expeditions', () => {
    const scenes = [
        { id: 5, title: 'Five', duration: 60, thumbnail_path: 'x' },
        { id: 6, title: 'Six', duration: 0, thumbnail_path: '' },
    ] as unknown as SceneListItem[];

    test('queue', () => {
        const items = expeditionItems(scenes);
        expect(items.map((i) => [i.sceneId, i.thumbnailUrl, i.end])).toEqual([
            [5, '/thumbnails/5', null],
            [6, null, null],
        ]);
        expect(expeditionItemQuery(1)).toEqual({ queue: 'expedition', pos: '1' });
        expect(isExpeditionQuery(expeditionItemQuery(0, 7))).toBe(true);
        expect(isExpeditionQuery({ queue: 'watch-later' })).toBe(false);
        expect(expeditionHeader({ place: 'Solo' }).name).toBe('Expedition: Solo');
    });

    test('storage: only the expedition of the user', () => {
        const stored = {
            userId: 3,
            place: 'Solo',
            path: ['tag:1'],
            pick: 'tags' as const,
            items: expeditionItems(scenes),
        };
        const raw = JSON.stringify(stored);
        expect(parseExpedition(raw, 3)).toEqual(stored);
        expect(parseExpedition(raw, 4)).toBeNull();
        expect(parseExpedition(null, 3)).toBeNull();
        expect(parseExpedition('{', 3)).toBeNull();
        expect(parseExpedition('{"userId":3,"items":[{}]}', 3)).toBeNull();
    });
});
