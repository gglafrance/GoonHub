import { describe, expect, test } from 'bun:test';
import type { FeedGroup, FeedItem } from '../app/types/feed';
import {
    FEED_FILTERS,
    feedActionText,
    feedKindsOf,
    feedQueryString,
    feedRatingText,
    feedUnreadBadge,
} from '../app/utils/feed';

const actor = { id: 1, username: 'alex', created_at: '2026-01-01T00:00:00Z' };

function group(
    kind: FeedGroup['kind'],
    items: Partial<FeedItem>[],
    count = items.length,
): FeedGroup {
    return {
        id: 'a1',
        kind,
        actor,
        count,
        created_at: '2026-12-01T00:00:00Z',
        oldest_at: '2026-12-01T00:00:00Z',
        items: items.map((it, i) => ({
            activity_id: i + 1,
            created_at: '2026-12-01T00:00:00Z',
            ...it,
        })),
    };
}

describe('feed filters', () => {
    test('no filter selected asks for every kind', () => {
        expect(feedKindsOf([])).toEqual([]);
    });

    test('filters map to their kinds, in catalog order', () => {
        expect(feedKindsOf(['social', 'likes'])).toEqual(['scene_liked', 'friendship', 'follow']);
        expect(feedKindsOf(['playlists'])).toEqual(['playlist_published', 'playlist_updated']);
        expect(feedKindsOf(['nope'])).toEqual([]);
    });

    test('every kind is reachable by a filter, once', () => {
        const kinds = FEED_FILTERS.flatMap((f) => f.kinds);
        expect(new Set(kinds).size).toBe(kinds.length);
        expect(kinds.length).toBe(10);
    });
});

describe('feedQueryString', () => {
    test('empty query', () => {
        expect(feedQueryString({})).toBe('');
    });

    test('every option', () => {
        const q = feedQueryString({
            kinds: ['scene_liked', 'follow'],
            userId: 7,
            includeOwn: true,
            cursor: 'abc',
            limit: 20,
        });
        const params = new URLSearchParams(q.slice(1));
        expect(params.get('kinds')).toBe('scene_liked,follow');
        expect(params.get('user_id')).toBe('7');
        expect(params.get('include_own')).toBe('true');
        expect(params.get('cursor')).toBe('abc');
        expect(params.get('limit')).toBe('20');
    });

    test('false and empty options are left out', () => {
        expect(feedQueryString({ kinds: [], userId: null, includeOwn: false, cursor: null })).toBe(
            '',
        );
    });
});

describe('feedActionText', () => {
    const scene = { id: 3, title: 'A video', duration: 60, updated_at: '' };

    test('likes', () => {
        expect(feedActionText(group('scene_liked', [{ scene }]))).toBe('liked a video');
        expect(feedActionText(group('scene_liked', [{ scene }, { scene }, { scene }]))).toBe(
            'liked 3 videos',
        );
    });

    test('a single rating shows its value', () => {
        expect(feedActionText(group('scene_rated', [{ scene, rating: 4.5 }]))).toBe(
            'rated a video 4.5/5',
        );
        expect(feedActionText(group('scene_rated', [{ scene }, { scene }]))).toBe('rated 2 videos');
    });

    test('jizz counts', () => {
        expect(feedActionText(group('scene_jizzed', [{ scene, count: 1 }]))).toBe(
            'came to a video',
        );
        expect(feedActionText(group('scene_jizzed', [{ scene, count: 3 }]))).toBe(
            'came to a video (3 times)',
        );
    });

    test('markers name their video', () => {
        const marker = {
            id: 1,
            scene_id: 3,
            scene_title: 'Z',
            timestamp: 10,
            end_timestamp: null,
            label: 'Kiss',
            color: '#fff',
            updated_at: '',
        };
        expect(feedActionText(group('marker_created', [{ marker }, { marker }]))).toBe(
            'created 2 markers on Z',
        );
    });

    test('the group count wins over the items shown', () => {
        expect(feedActionText(group('scene_liked', [{ scene }], 14))).toBe('liked 14 videos');
    });

    test('playlists, people and lobbies', () => {
        expect(feedActionText(group('playlist_updated', [{ added: 1 }]))).toBe(
            'added an item to a playlist',
        );
        expect(feedActionText(group('playlist_updated', [{ added: 4 }]))).toBe(
            'added 4 items to a playlist',
        );
        expect(feedActionText(group('friendship', [{}]))).toBe('is now friends with');
        expect(feedActionText(group('follow', [{}, {}]))).toBe('started following 2 people');
        expect(feedActionText(group('lobby_opened', [{}]))).toBe(
            'opened a public Goon2gether lobby',
        );
    });
});

describe('small formats', () => {
    test('ratings', () => {
        expect(feedRatingText(4)).toBe('4');
        expect(feedRatingText(3.5)).toBe('3.5');
        expect(feedRatingText(undefined)).toBe('');
    });

    test('unread badge', () => {
        expect(feedUnreadBadge(0, 100)).toBe('');
        expect(feedUnreadBadge(5, 100)).toBe('5');
        expect(feedUnreadBadge(100, 100)).toBe('99+');
    });
});
