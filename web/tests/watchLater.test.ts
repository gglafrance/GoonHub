import { describe, expect, test } from 'bun:test';
import {
    WATCH_LATER_QUEUE,
    isWatchLaterQuery,
    moveListItem,
    watchLaterItemQuery,
    watchLaterQueueItems,
    watchLaterTotalDuration,
} from '../app/utils/watchLater';
import type { WatchLaterItem } from '../app/types/watchLater';
import type { SceneListItem } from '../app/types/scene';

const scene = (id: number, duration: number, thumbnail = true): SceneListItem =>
    ({
        id,
        title: `Scene ${id}`,
        duration,
        thumbnail_path: thumbnail ? `thumb-${id}.jpg` : '',
    }) as unknown as SceneListItem;

const sceneItem = (id: number, duration = 600): WatchLaterItem => ({
    id: id * 10,
    kind: 'scene',
    position: id,
    added_at: '2026-12-01T00:00:00Z',
    watched_at: null,
    scene: scene(id, duration),
    marker: null,
});

const markerItem = (
    markerId: number,
    sceneId: number,
    timestamp: number,
    end: number | null,
    hasThumbnail = true,
): WatchLaterItem => ({
    id: markerId * 100,
    kind: 'marker',
    position: 0,
    added_at: '2026-12-01T00:00:00Z',
    watched_at: null,
    scene: scene(sceneId, 600, false),
    marker: {
        id: markerId,
        user_id: 1,
        timestamp,
        end_timestamp: end,
        label: 'Intro',
        color: '#FF0000',
        has_thumbnail: hasThumbnail,
        thumbnail_version: 1700000000000,
    },
});

describe('watchLaterQueueItems', () => {
    test('a scene plays whole', () => {
        const [item] = watchLaterQueueItems([sceneItem(3, 120)]);
        expect(item).toEqual({
            key: 'scene-3',
            kind: 'scenes',
            sceneId: 3,
            markerId: null,
            title: 'Scene 3',
            subtitle: '',
            thumbnailUrl: '/thumbnails/3',
            duration: 120,
            start: null,
            end: null,
        });
    });

    test('a marker with an end plays its range', () => {
        const [item] = watchLaterQueueItems([markerItem(7, 4, 30, 90)]);
        expect(item?.key).toBe('marker-7');
        expect(item?.kind).toBe('markers');
        expect(item?.sceneId).toBe(4);
        expect(item?.markerId).toBe(7);
        expect(item?.title).toBe('Intro');
        expect(item?.subtitle).toBe('Scene 4');
        expect(item?.start).toBe(30);
        expect(item?.end).toBe(90);
        expect(item?.duration).toBe(60);
        expect(item?.thumbnailUrl).toContain('/marker-thumbnails/7');
    });

    test('a marker without an end plays to the end of its scene', () => {
        const [item] = watchLaterQueueItems([markerItem(8, 4, 100, null, false)]);
        expect(item?.start).toBe(100);
        expect(item?.end).toBeNull();
        expect(item?.duration).toBe(500);
        // no marker thumbnail and a scene without one either
        expect(item?.thumbnailUrl).toBeNull();
    });

    test('total duration', () => {
        const items = watchLaterQueueItems([sceneItem(1, 100), markerItem(2, 3, 10, 40)]);
        expect(watchLaterTotalDuration(items)).toBe(130);
    });
});

describe('watchLaterItemQuery', () => {
    test('a scene: queue and position, the seed when shuffled', () => {
        expect(watchLaterItemQuery({ start: null }, 2)).toEqual({
            queue: WATCH_LATER_QUEUE,
            pos: '2',
        });
        expect(watchLaterItemQuery({ start: null }, 0, 42)).toEqual({
            queue: WATCH_LATER_QUEUE,
            pos: '0',
            shuffle: '42',
        });
    });

    test('a marker starts at its time, without an end (no loop)', () => {
        const query = watchLaterItemQuery({ start: 12.7 }, 1);
        expect(query).toEqual({ queue: WATCH_LATER_QUEUE, pos: '1', t: '12' });
        expect(query.end).toBeUndefined();
    });

    test('isWatchLaterQuery', () => {
        expect(isWatchLaterQuery({ queue: 'watch-later' })).toBe(true);
        expect(isWatchLaterQuery({ playlist: 'x' })).toBe(false);
    });
});

describe('moveListItem', () => {
    test('moves down and up', () => {
        expect(moveListItem(['a', 'b', 'c', 'd'], 0, 2)).toEqual(['b', 'c', 'a', 'd']);
        expect(moveListItem(['a', 'b', 'c', 'd'], 3, 0)).toEqual(['d', 'a', 'b', 'c']);
    });

    test('out of range or same index: unchanged copy', () => {
        const list = ['a', 'b'];
        const same = moveListItem(list, 1, 1);
        expect(same).toEqual(list);
        expect(same).not.toBe(list);
        expect(moveListItem(list, 0, 5)).toEqual(list);
        expect(moveListItem(list, -1, 0)).toEqual(list);
    });
});
