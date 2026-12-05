import { describe, expect, test } from 'bun:test';
import {
    DEFAULT_PLAYLIST_VIEW,
    PLAYLIST_VIEW_MEMORY,
    PLAYLIST_VIEW_OPTIONS,
    PLAYLIST_VIEW_STORAGE_KEY,
    fixedRowWindow,
    moveId,
    parsePlaylistView,
    playlistViewItems,
    rememberPlaylistView,
    rememberedPlaylistView,
    remainingDuration,
    resolvePlaylistView,
    scrollToRow,
} from '../app/utils/playlistView';
import { itemKeyAt, nextOrderIndex, orderIndexOfKey } from '../app/utils/playlistQueue';
import { parseSmartPlaylistCap } from '../app/utils/smartPlaylist';
import type {
    PlaylistDetail,
    PlaylistMarkerEntry,
    PlaylistSceneEntry,
} from '../app/types/playlist';

class MemoryStorage {
    data = new Map<string, string>();
    getItem(key: string) {
        return this.data.get(key) ?? null;
    }
    setItem(key: string, value: string) {
        this.data.set(key, value);
    }
}

describe('playlist view mode', () => {
    test('parses only the known views', () => {
        expect(parsePlaylistView('gallery')).toBe('gallery');
        expect(parsePlaylistView(['list', 'player'])).toBe('list');
        expect(parsePlaylistView('grid')).toBeNull();
        expect(parsePlaylistView('')).toBeNull();
        expect(parsePlaylistView(undefined)).toBeNull();
        expect(parsePlaylistView(3)).toBeNull();
        expect(PLAYLIST_VIEW_OPTIONS.map((o) => o.value)).toEqual([
            'player',
            'gallery',
            'list',
            'compact',
        ]);
    });

    test('the link wins, then the playlist, then the account, then the player', () => {
        expect(
            resolvePlaylistView({ query: 'compact', remembered: 'list', userDefault: 'gallery' }),
        ).toBe('compact');
        expect(
            resolvePlaylistView({ query: 'nope', remembered: 'list', userDefault: 'gallery' }),
        ).toBe('list');
        expect(resolvePlaylistView({ remembered: null, userDefault: 'gallery' })).toBe('gallery');
        expect(resolvePlaylistView({ userDefault: 'bogus' })).toBe(DEFAULT_PLAYLIST_VIEW);
        expect(resolvePlaylistView({})).toBe('player');
    });

    test('remembers the last view of each playlist', () => {
        const storage = new MemoryStorage();
        expect(rememberedPlaylistView(storage, 'a')).toBeNull();
        rememberPlaylistView(storage, 'a', 'gallery');
        rememberPlaylistView(storage, 'b', 'list');
        rememberPlaylistView(storage, 'a', 'compact');
        expect(rememberedPlaylistView(storage, 'a')).toBe('compact');
        expect(rememberedPlaylistView(storage, 'b')).toBe('list');
        // most recent last
        expect(JSON.parse(storage.getItem(PLAYLIST_VIEW_STORAGE_KEY)!)).toEqual([
            ['b', 'list'],
            ['a', 'compact'],
        ]);
    });

    test('forgets the least recently used playlists', () => {
        const storage = new MemoryStorage();
        for (let i = 0; i < PLAYLIST_VIEW_MEMORY + 5; i++) {
            rememberPlaylistView(storage, `p${i}`, 'list');
        }
        const kept = JSON.parse(storage.getItem(PLAYLIST_VIEW_STORAGE_KEY)!) as unknown[];
        expect(kept.length).toBe(PLAYLIST_VIEW_MEMORY);
        expect(rememberedPlaylistView(storage, 'p0')).toBeNull();
        expect(rememberedPlaylistView(storage, `p${PLAYLIST_VIEW_MEMORY + 4}`)).toBe('list');
    });

    test('ignores broken or missing storage', () => {
        const storage = new MemoryStorage();
        storage.setItem(PLAYLIST_VIEW_STORAGE_KEY, '{not json');
        expect(rememberedPlaylistView(storage, 'a')).toBeNull();
        storage.setItem(
            PLAYLIST_VIEW_STORAGE_KEY,
            JSON.stringify([['a', 'mosaic'], 'x', ['b', 'gallery']]),
        );
        expect(rememberedPlaylistView(storage, 'a')).toBeNull();
        expect(rememberedPlaylistView(storage, 'b')).toBe('gallery');
        expect(rememberedPlaylistView(null, 'b')).toBeNull();
        rememberPlaylistView(null, 'b', 'list');
        const full = {
            getItem: () => null,
            setItem: () => {
                throw new Error('quota');
            },
        };
        expect(() => rememberPlaylistView(full, 'a', 'list')).not.toThrow();
    });
});

const sceneEntry = (id: number, duration = 100): PlaylistSceneEntry => ({
    position: id,
    added_at: '2026-12-01T10:00:00Z',
    scene: {
        id,
        title: `Scene ${id}`,
        duration,
        thumbnail_path: id === 2 ? '' : `t${id}.webp`,
        preview_video_path: '',
        processing_status: 'completed',
        is_corrupted: false,
        created_at: '2026-11-01T10:00:00Z',
        updated_at: '2026-11-01T10:00:00Z',
        studio: 'Studio',
        actors: ['A', 'B'],
    } as PlaylistSceneEntry['scene'],
});

const markerEntry = (id: number, sceneId: number): PlaylistMarkerEntry => ({
    position: 0,
    added_at: '2026-12-01T10:00:00Z',
    marker: {
        id,
        user_id: 1,
        scene_id: sceneId,
        timestamp: 10,
        end_timestamp: 40,
        label: `L${id}`,
        color: '#FFFFFF',
        has_thumbnail: true,
        has_animated_thumbnail: id === 7,
        thumbnail_version: 1,
    },
    scene: { id: sceneId, title: `Scene ${sceneId}`, duration: 600 },
    start: 10,
    end: 40,
});

type Detail = Pick<PlaylistDetail, 'kind' | 'scenes' | 'markers' | 'watched_scene_ids'>;

describe('playlist view items', () => {
    test('scenes: position, scene, watched', () => {
        const detail: Detail = {
            kind: 'scenes',
            scenes: [sceneEntry(1), sceneEntry(2), sceneEntry(3)],
            markers: [],
            watched_scene_ids: [3],
        };
        const items = playlistViewItems(detail);
        expect(items.map((i) => [i.index, i.id, i.watched])).toEqual([
            [0, 1, false],
            [1, 2, false],
            [2, 3, true],
        ]);
        expect(items[0]!.scene?.actors).toEqual(['A', 'B']);
        expect(items[0]!.item.key).toBe('scene-1');
        expect(items[1]!.item.thumbnailUrl).toBeNull();
        expect(items[0]!.marker).toBeNull();
    });

    test('markers: the marker id, its scene watched', () => {
        const detail: Detail = {
            kind: 'markers',
            scenes: [],
            markers: [markerEntry(7, 10), markerEntry(8, 11)],
            watched_scene_ids: [11],
        };
        const items = playlistViewItems(detail);
        expect(items.map((i) => [i.id, i.item.sceneId, i.watched])).toEqual([
            [7, 10, false],
            [8, 11, true],
        ]);
        expect(items[0]!.marker?.marker.has_animated_thumbnail).toBe(true);
        expect(items[0]!.item.duration).toBe(30);
    });

    test('no watched list (older server)', () => {
        const items = playlistViewItems({ kind: 'smart', scenes: [sceneEntry(1)], markers: [] });
        expect(items[0]!.watched).toBe(false);
    });
});

describe('reordering', () => {
    test('moves an id', () => {
        expect(moveId([1, 2, 3, 4], 0, 2)).toEqual([2, 3, 1, 4]);
        expect(moveId([1, 2, 3, 4], 3, 0)).toEqual([4, 1, 2, 3]);
        expect(moveId([1, 2, 3, 4], 1, 1)).toEqual([1, 2, 3, 4]);
        expect(moveId([1, 2], 0, 5)).toEqual([1, 2]);
        const ids = [1, 2, 3];
        moveId(ids, 0, 1);
        expect(ids).toEqual([1, 2, 3]);
    });
});

describe('queue window', () => {
    test('renders the rows in view plus the overscan', () => {
        // 1000 rows of 64px, 640px viewport at the top
        expect(fixedRowWindow(0, 640, 1000, 64, 5)).toEqual({
            start: 0,
            end: 16,
            padTop: 0,
            padBottom: (1000 - 16) * 64,
        });
        // scrolled to row 100
        const w = fixedRowWindow(6400, 640, 1000, 64, 5);
        expect(w.start).toBe(95);
        expect(w.end).toBe(116);
        expect(w.padTop).toBe(95 * 64);
        expect(w.padTop + (w.end - w.start) * 64 + w.padBottom).toBe(1000 * 64);
    });

    test('the end and small lists', () => {
        const end = fixedRowWindow(64 * 990, 640, 1000, 64, 5);
        expect(end.end).toBe(1000);
        expect(end.padBottom).toBe(0);
        expect(fixedRowWindow(0, 640, 3, 64)).toEqual({
            start: 0,
            end: 3,
            padTop: 0,
            padBottom: 0,
        });
        expect(fixedRowWindow(0, 640, 0, 64)).toEqual({
            start: 0,
            end: 0,
            padTop: 0,
            padBottom: 0,
        });
        // scrolled past the end (the list shrank)
        const past = fixedRowWindow(64 * 5000, 640, 10, 64, 2);
        expect(past.start).toBeLessThanOrEqual(past.end);
        expect(past.end).toBe(10);
    });

    test('scrolls a row into view only when needed', () => {
        expect(scrollToRow(0, 640, 3, 64)).toBe(0);
        expect(scrollToRow(0, 640, 20, 64)).toBe(21 * 64 - 640);
        expect(scrollToRow(64 * 50, 640, 10, 64)).toBe(640);
    });

    test('time left after the current item', () => {
        const items = [{ duration: 10 }, { duration: 20 }, { duration: 30 }] as never[];
        expect(remainingDuration(items, [0, 1, 2], 0)).toBe(50);
        expect(remainingDuration(items, [2, 0, 1], 0)).toBe(30);
        expect(remainingDuration(items, [0, 1, 2], 2)).toBe(0);
    });
});

describe('play order', () => {
    test('next index, with and without loop', () => {
        expect(nextOrderIndex(0, 3, false)).toBe(1);
        expect(nextOrderIndex(2, 3, false)).toBeNull();
        expect(nextOrderIndex(2, 3, true)).toBe(0);
        expect(nextOrderIndex(0, 1, true)).toBeNull();
        expect(nextOrderIndex(0, 0, true)).toBeNull();
    });

    test('keeps the item playing when the playlist changes', () => {
        const before = [{ key: 'a' }, { key: 'b' }, { key: 'c' }];
        // playing order index 1 of the shuffled order [2, 0, 1]: item a
        const key = itemKeyAt(before, [2, 0, 1], 1);
        expect(key).toBe('a');
        expect(itemKeyAt(before, null, 2)).toBe('c');
        expect(itemKeyAt(before, null, 5)).toBeNull();
        // reordered: c, a, b (no shuffle)
        const after = [{ key: 'c' }, { key: 'a' }, { key: 'b' }];
        expect(orderIndexOfKey(after, [0, 1, 2], key)).toBe(1);
        // removed
        expect(orderIndexOfKey([{ key: 'b' }], [0], key)).toBe(-1);
        expect(orderIndexOfKey(after, [0, 1, 2], null)).toBe(-1);
    });
});

describe('smart playlist cap setting', () => {
    test('a whole number or the default', () => {
        expect(parseSmartPlaylistCap('2500')).toBe(2500);
        expect(parseSmartPlaylistCap(' 300 ')).toBe(300);
        expect(parseSmartPlaylistCap(1200.7)).toBe(1200);
        expect(parseSmartPlaylistCap('')).toBeNull();
        expect(parseSmartPlaylistCap(null)).toBeNull();
        expect(parseSmartPlaylistCap('0')).toBeNull();
        expect(parseSmartPlaylistCap('-4')).toBeNull();
        expect(parseSmartPlaylistCap('abc')).toBeNull();
    });
});
