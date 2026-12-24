import {
    afterAll,
    afterEach,
    beforeAll,
    beforeEach,
    describe,
    expect,
    jest,
    test,
} from 'bun:test';
import { seededShuffle, usePlaylistPlayer } from '../app/composables/usePlaylistPlayer';
import type { PlaylistDetail } from '../app/types/playlist';
import * as playlistQueue from '../app/utils/playlistQueue';
import type { PlaylistQueueItem } from '../app/utils/playlistQueue';
import { mountComposable, stubGlobals, vueGlobals } from './helpers/composable';

const settings = { playlist_auto_advance: 'countdown', playlist_countdown_seconds: 3 };
let playlists: Record<string, PlaylistDetail> = {};
const saved: unknown[][] = [];

let restore: () => void;
beforeAll(() => {
    restore = stubGlobals({
        ...vueGlobals(),
        ...playlistQueue,
        useSettingsStore: () => ({ settings }),
        useApiPlaylists: () => ({
            fetchPlaylist: async (uuid: string) => playlists[uuid],
            updateProgress: async (...args: unknown[]) => void saved.push(args),
        }),
    });
});
afterAll(() => restore());

const item = (id: number, extra: Partial<PlaylistQueueItem> = {}): PlaylistQueueItem => ({
    key: `scene-${id}`,
    kind: 'scenes',
    sceneId: id,
    markerId: null,
    title: `Scene ${id}`,
    subtitle: '',
    thumbnailUrl: null,
    duration: 60,
    start: null,
    end: null,
    ...extra,
});
const header = { name: 'Queue', to: '/queue', icon: null };

const playlist = (uuid: string, ids: number[]) =>
    ({
        uuid,
        name: uuid,
        kind: 'scenes',
        scenes: ids.map((id, position) => ({
            position,
            scene: { id, title: `Scene ${id}`, duration: 60, thumbnail_path: '' },
        })),
    }) as unknown as PlaylistDetail;

let pp: ReturnType<typeof usePlaylistPlayer>;
let unmount: () => void;
const mount = () => {
    const mounted = mountComposable(() => usePlaylistPlayer());
    pp = mounted.result;
    unmount = mounted.unmount;
};

beforeEach(() => {
    jest.useFakeTimers();
    settings.playlist_auto_advance = 'countdown';
    playlists = {};
    saved.length = 0;
    mount();
});
afterEach(() => {
    unmount();
    jest.useRealTimers();
});

const order = () => pp.effectiveOrder.value;
const shuffleState = () => [pp.isShuffled.value, pp.shuffleSeed.value];
const countdown = () => [pp.showCountdown.value, pp.countdownRemaining.value];

describe('play order', () => {
    test('empty until something is loaded', () => {
        expect(pp.hasQueue.value).toBe(false);
        expect(pp.header.value).toBeNull();
        expect(order()).toEqual([]);
        expect(pp.currentItem.value).toBeNull();
        pp.shuffle();
        expect(shuffleState()).toEqual([false, 0]);
        expect(pp.goToItem(0)).toBeNull();
    });

    test('next, previous and jump, with a loop', () => {
        pp.loadQueue({ header, items: [item(1), item(2), item(3)] }, 1);
        expect(pp.header.value).toEqual(header);
        expect(pp.currentItem.value?.sceneId).toBe(2);
        expect(pp.previousItem.value?.sceneId).toBe(1);
        expect(pp.goToNext()?.sceneId).toBe(3);
        expect(pp.hasNext.value).toBe(false);
        expect(pp.goToNext()).toBeNull();
        pp.loop.value = true;
        expect(pp.goToNext()?.sceneId).toBe(1);
        expect(pp.goToPrevious()).toBeNull();
        expect(pp.goToItem(3)).toBeNull();
        expect(pp.goToItem(2)?.sceneId).toBe(3);
        expect(pp.goToPrevious()?.sceneId).toBe(2);
    });

    test('a shuffle is the order of its seed, until unshuffled', () => {
        const items = [1, 2, 3, 4, 5].map((id) => item(id));
        pp.loadQueue({ header, items }, 4);
        pp.shuffleWithSeed(42, 2);
        expect(shuffleState()).toEqual([true, 42]);
        expect(order()).toEqual(seededShuffle(5, 42));
        expect(pp.currentIndex.value).toBe(2);
        expect(pp.currentItem.value).toEqual(items[seededShuffle(5, 42)[2]!]!);
        pp.unshuffle();
        expect(shuffleState()).toEqual([false, 0]);
        expect(order()).toEqual([0, 1, 2, 3, 4]);
        // The position is the one in the order, not the item
        expect(pp.currentIndex.value).toBe(2);
        pp.shuffle();
        expect(pp.isShuffled.value).toBe(true);
        expect(pp.currentIndex.value).toBe(0);
    });

    test('another queue or playlist plays in its own order', async () => {
        pp.loadQueue({ header, items: [item(1), item(2)] });
        pp.shuffleWithSeed(7);
        pp.loadQueue({ header, items: [item(3), item(4)] }, 1);
        expect(shuffleState()).toEqual([false, 0]);
        expect(order()).toEqual([0, 1]);
        expect(pp.currentItem.value?.sceneId).toBe(4);
        pp.shuffleWithSeed(7);
        playlists.a = playlist('a', [5, 6, 7]);
        await pp.loadPlaylist('a', 2);
        expect(pp.isShuffled.value).toBe(false);
        expect(pp.isLoading.value).toBe(false);
        expect(pp.header.value).toEqual({ name: 'a', to: '/playlists/a', icon: null });
        expect(pp.currentItem.value?.sceneId).toBe(7);
    });
});

describe('playlist edited while it plays', () => {
    test('keeps the item played', () => {
        pp.setPlaylist(playlist('a', [1, 2, 3]));
        expect(pp.currentIndex.value).toBe(0);
        pp.goToItem(1);
        pp.setPlaylist(playlist('a', [3, 1, 2]));
        expect(pp.currentItem.value?.sceneId).toBe(2);
        // Removed: the item now at its place
        pp.setPlaylist(playlist('a', [3, 1]));
        expect(pp.currentItem.value?.sceneId).toBe(1);
    });

    test('keeps the shuffle, drawn again from its seed when the number of items changed', () => {
        pp.setPlaylist(playlist('a', [1, 2, 3, 4]));
        pp.shuffleWithSeed(9, 1);
        const played = pp.currentItem.value!.sceneId;
        pp.setPlaylist(playlist('a', [4, 3, 2, 1]));
        expect(shuffleState()).toEqual([true, 9]);
        expect(order()).toEqual(seededShuffle(4, 9));
        expect(pp.currentItem.value?.sceneId).toBe(played);
        pp.setPlaylist(playlist('a', [4, 3, 2, 1, 5]));
        expect(shuffleState()).toEqual([true, 9]);
        expect(order()).toEqual(seededShuffle(5, 9));
        expect(pp.currentItem.value?.sceneId).toBe(played);
        pp.setPlaylist(playlist('b', [1, 2]));
        expect(pp.isShuffled.value).toBe(false);
        expect(pp.currentIndex.value).toBe(0);
    });
});

describe('end of an item', () => {
    test('counts down then goes to the next one', () => {
        const visited: [number, number][] = [];
        pp.onNavigate((entry, index) => visited.push([entry.sceneId, index]));
        pp.loadQueue({ header, items: [item(1), item(2)] });
        expect(pp.onSceneEnd()).toBeNull();
        expect(countdown()).toEqual([true, 3]);
        jest.advanceTimersByTime(2000);
        expect(countdown()).toEqual([true, 1]);
        expect(visited).toEqual([]);
        jest.advanceTimersByTime(1000);
        expect(countdown()).toEqual([false, 0]);
        expect(visited).toEqual([[2, 1]]);
        jest.advanceTimersByTime(5000);
        expect(visited).toHaveLength(1);
        // Last item: no countdown
        expect(pp.onSceneEnd()).toBeNull();
        expect(countdown()).toEqual([false, 0]);
    });

    test('a countdown stops when cancelled, when moving and when leaving', () => {
        const visited: number[] = [];
        pp.onNavigate((entry) => visited.push(entry.sceneId));
        pp.loadQueue({ header, items: [item(1), item(2), item(3)] });
        pp.startCountdown();
        pp.cancelCountdown();
        expect(countdown()).toEqual([false, 0]);
        pp.startCountdown();
        pp.goToItem(1);
        expect(countdown()).toEqual([false, 0]);
        pp.startCountdown();
        jest.advanceTimersByTime(1000);
        pp.startCountdown();
        expect(countdown()).toEqual([true, 3]);
        unmount();
        jest.advanceTimersByTime(10_000);
        expect(visited).toEqual([]);
        mount();
    });

    test('follows the auto-advance setting; a marker range never counts down', () => {
        const range = { markerId: 4, start: 5, end: 9 };
        const queue = { header, items: [item(1, range), item(2), item(3)] };
        pp.loadQueue(queue);
        expect(pp.onSceneEnd()?.sceneId).toBe(2);

        unmount();
        settings.playlist_auto_advance = 'instant';
        mount();
        pp.loadQueue(queue, 1);
        expect(pp.onSceneEnd()?.sceneId).toBe(3);

        unmount();
        settings.playlist_auto_advance = 'manual';
        mount();
        pp.loadQueue(queue);
        expect(pp.onSceneEnd()).toBeNull();
        pp.goToNext();
        expect(pp.onSceneEnd()).toBeNull();
        expect(countdown()).toEqual([false, 0]);
        expect(pp.currentIndex.value).toBe(1);
    });
});

test('the resume point is saved for playlists only', async () => {
    pp.loadQueue({ header, items: [item(1)] });
    await pp.saveProgress(item(1), 12);
    expect(saved).toEqual([]);
    pp.setPlaylist(playlist('a', [1]));
    await pp.saveProgress(item(1, { markerId: 8 }), -3);
    await pp.saveProgress(item(1), 12);
    expect(saved).toEqual([
        ['a', 1, 0, 8],
        ['a', 1, 12, undefined],
    ]);
});
