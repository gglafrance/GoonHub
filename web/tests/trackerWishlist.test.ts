import { describe, expect, test } from 'bun:test';
import {
    filterWishlist,
    wishlistIdOf,
    wishlistItemState,
    wishlistItemTorrent,
    wishlistTrackers,
} from '../app/utils/trackerWishlist';
import type { TrackerClientMatch, TrackerWishlistItem } from '../app/types/trackerIndex';

const item = (over: Partial<TrackerWishlistItem>): TrackerWishlistItem => ({
    id: 1,
    key: 'gaytor:1',
    tracker: 'gaytor',
    tracker_name: 'gaytor.rent',
    external_id: '1',
    title: 'Bear party',
    size: 1000,
    category_name: 'Bears',
    note: '',
    status: 'wanted',
    created_at: '2026-12-01T10:00:00Z',
    details_url: 'https://example.invalid/1',
    ...over,
});

const client = (progress: number, state = 'downloading'): TrackerClientMatch => ({
    id: 9,
    torrent_id: 'h',
    name: 'n',
    method: 'id',
    progress,
    state,
    dlspeed: 0,
});

describe('state of a wishlist item', () => {
    test('gone first, then the qBittorrent torrent', () => {
        expect(wishlistItemState(item({ status: 'gone' }), client(1))).toBe('gone');
        expect(wishlistItemState(item({}), undefined)).toBe('none');
        expect(wishlistItemState(item({}), client(0.5))).toBe('downloading');
        expect(wishlistItemState(item({}), client(0.5, 'stoppedDL'))).toBe('downloading');
        expect(wishlistItemState(item({}), client(1, 'stalledUP'))).toBe('downloaded');
    });
});

describe('wishlist filters', () => {
    const items = [
        item({ id: 1, key: 'gaytor:1', created_at: '2026-12-01T10:00:00Z' }),
        item({
            id: 2,
            key: 'gaytorrents:2',
            tracker: 'gaytorrents',
            tracker_name: 'gay-torrents.net',
            title: 'Otter weekend',
            note: 'for the trip',
            created_at: '2026-12-03T10:00:00Z',
        }),
        item({ id: 3, key: 'gaytor:3', status: 'gone', created_at: '2026-12-02T10:00:00Z' }),
    ];
    const clients: Record<number, TrackerClientMatch> = { 1: client(1) };
    const clientOf = (i: TrackerWishlistItem) => clients[i.id];
    const ids = (f: Partial<Parameters<typeof filterWishlist>[1]>) =>
        filterWishlist(items, { tracker: '', state: 'all', text: '', ...f }, clientOf).map(
            (i) => i.id,
        );

    test('newest first, all', () => {
        expect(ids({})).toEqual([2, 3, 1]);
    });

    test('tracker, state and text (title or note, every word)', () => {
        expect(ids({ tracker: 'gaytor' })).toEqual([3, 1]);
        expect(ids({ state: 'downloaded' })).toEqual([1]);
        expect(ids({ state: 'none' })).toEqual([2]);
        expect(ids({ state: 'gone' })).toEqual([3]);
        expect(ids({ text: 'TRIP otter' })).toEqual([2]);
        expect(ids({ text: 'bear' })).toEqual([3, 1]);
    });

    test('trackers of the items, by name', () => {
        expect(wishlistTrackers(items)).toEqual([
            { tracker: 'gaytorrents', name: 'gay-torrents.net' },
            { tracker: 'gaytor', name: 'gaytor.rent' },
        ]);
    });
});

describe('torrent view of an item', () => {
    test('built from the copied values when the index does not have it', () => {
        const t = wishlistItemTorrent(item({ in_client: client(0.2) }));
        expect(t.key).toBe('gaytor:1');
        expect(t.title).toBe('Bear party');
        expect(t.wishlisted).toBe(true);
        expect(t.wishlist_id).toBe(1);
        expect(t.in_client?.progress).toBe(0.2);
    });

    test('wished state: the toggles of the session over the search', () => {
        const t = { key: 'k', wishlisted: true, wishlist_id: 4 };
        expect(wishlistIdOf(t, {})).toBe(4);
        expect(wishlistIdOf(t, { k: null })).toBeNull();
        expect(wishlistIdOf({ key: 'k', wishlisted: false }, { k: 7 })).toBe(7);
        expect(wishlistIdOf({ key: 'k' }, {})).toBeNull();
    });
});
