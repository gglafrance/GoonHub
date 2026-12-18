import { describe, expect, test } from 'bun:test';
import {
    applyTorrentUpdate,
    defaultTorrentFilters,
    formatEta,
    formatRatio,
    formatSpeed,
    matchesTorrentFilters,
    selectRange,
    sortTorrents,
    torrentStateGroup,
    torrentStateLabel,
} from '../app/utils/torrentList';
import type { TorrentListItem, TorrentLiveItem } from '../app/types/torrents';

const torrent = (over: Partial<TorrentListItem>): TorrentListItem => ({
    id: 1,
    torrent_id: 'a'.repeat(40),
    info_hash_v1: 'a'.repeat(40),
    info_hash_v2: '',
    name: 'Torrent',
    state: 'stoppedUP',
    progress: 1,
    dlspeed: 0,
    upspeed: 0,
    eta: 8640000,
    ratio: 1,
    num_seeds: 0,
    num_leechs: 0,
    num_complete: 0,
    num_incomplete: 0,
    category: '',
    tags: [],
    tracker_host: '',
    private: true,
    auto_tmm: false,
    seeding_time: 0,
    availability: 0,
    added_at: null,
    completed_at: null,
    file_count: 2,
    linked_count: 0,
    live: true,
    removed: false,
    ...over,
});

describe('states', () => {
    test('groups both qBittorrent 5 and older states', () => {
        expect(torrentStateGroup('stoppedDL')).toBe('stopped');
        expect(torrentStateGroup('pausedUP')).toBe('stopped');
        expect(torrentStateGroup('stalledUP')).toBe('seeding');
        expect(torrentStateGroup('metaDL')).toBe('metadata');
        expect(torrentStateGroup('missingFiles')).toBe('errored');
        expect(torrentStateGroup('checkingResumeData')).toBe('checking');
        expect(torrentStateGroup('whatever')).toBe('unknown');
    });

    test('labels', () => {
        expect(torrentStateLabel('stoppedUP')).toBe('Completed');
        expect(torrentStateLabel('stoppedDL')).toBe('Stopped');
        expect(torrentStateLabel('downloading', true)).toBe('Removed');
    });
});

describe('filters', () => {
    const f = defaultTorrentFilters();

    test('state groups', () => {
        const dl = torrent({ state: 'downloading', progress: 0.5, dlspeed: 10 });
        expect(matchesTorrentFilters(dl, { ...f, state: 'downloading' })).toBe(true);
        expect(matchesTorrentFilters(dl, { ...f, state: 'active' })).toBe(true);
        expect(matchesTorrentFilters(dl, { ...f, state: 'completed' })).toBe(false);
        expect(matchesTorrentFilters(torrent({}), { ...f, state: 'completed' })).toBe(true);
        expect(matchesTorrentFilters(torrent({}), { ...f, state: 'stopped' })).toBe(true);
        expect(matchesTorrentFilters(torrent({}), { ...f, state: 'active' })).toBe(false);
    });

    test('category, tag and tracker: null is any, "" is without', () => {
        const t = torrent({ category: 'goonhub', tags: ['x'], tracker_host: 'tr.example' });
        expect(matchesTorrentFilters(t, { ...f, category: 'goonhub' })).toBe(true);
        expect(matchesTorrentFilters(t, { ...f, category: '' })).toBe(false);
        expect(matchesTorrentFilters(torrent({}), { ...f, category: '' })).toBe(true);
        expect(matchesTorrentFilters(t, { ...f, tag: 'x' })).toBe(true);
        expect(matchesTorrentFilters(t, { ...f, tag: '' })).toBe(false);
        expect(matchesTorrentFilters(t, { ...f, tracker: 'other' })).toBe(false);
    });

    test('linked filter', () => {
        const none = torrent({ linked_count: 0 });
        const part = torrent({ linked_count: 1 });
        const all = torrent({ linked_count: 2 });
        expect(matchesTorrentFilters(none, { ...f, link: 'unlinked' })).toBe(true);
        expect(matchesTorrentFilters(part, { ...f, link: 'partial' })).toBe(true);
        expect(matchesTorrentFilters(part, { ...f, link: 'linked' })).toBe(false);
        expect(matchesTorrentFilters(all, { ...f, link: 'linked' })).toBe(true);
    });

    test('text matches every word in name, hash, category and tags', () => {
        const t = torrent({ name: 'Big Movie 2024', category: 'films', tags: ['hd'] });
        expect(matchesTorrentFilters(t, { ...f, text: 'big hd' })).toBe(true);
        expect(matchesTorrentFilters(t, { ...f, text: 'big sd' })).toBe(false);
        expect(matchesTorrentFilters(t, { ...f, text: 'aaaa' })).toBe(true);
    });
});

describe('sortTorrents', () => {
    test('sorts by key, ties by id, without mutating', () => {
        const items = [
            torrent({ id: 1, name: 'b', size: 10 }),
            torrent({ id: 2, name: 'a', size: 30 }),
            torrent({ id: 3, name: 'c', size: 10 }),
        ];
        expect(sortTorrents(items, 'name', false).map((t) => t.id)).toEqual([2, 1, 3]);
        expect(sortTorrents(items, 'size', true).map((t) => t.id)).toEqual([2, 3, 1]);
        expect(items.map((t) => t.id)).toEqual([1, 2, 3]);
    });
});

describe('applyTorrentUpdate', () => {
    test('replaces the known torrents with updated copies, sizes when present', () => {
        const old = torrent({ torrent_id: 'h1', state: 'stoppedDL', progress: 0 });
        const map = new Map([['h1', old]]);
        const n = applyTorrentUpdate(map, {
            torrents: [
                {
                    id: 1,
                    torrent_id: 'h1',
                    name: 'Torrent',
                    state: 'downloading',
                    progress: 0.4,
                    dlspeed: 100,
                    upspeed: 0,
                    eta: 60,
                    ratio: 0,
                    num_seeds: 3,
                    num_leechs: 1,
                    category: 'c',
                    tags: ['t'],
                    seeding_time: 0,
                    availability: 1,
                    completion_on: 0,
                },
                { torrent_id: 'unknown' } as TorrentLiveItem,
            ],
            sizes: {
                h1: { size: 5, total_size: 6, downloaded: 2, uploaded: 0, amount_left: 3 },
            },
        });
        expect(n).toBe(1);
        const t = map.get('h1')!;
        expect(t).not.toBe(old);
        expect(old.state).toBe('stoppedDL');
        expect(t.state).toBe('downloading');
        expect(t.tags).toEqual(['t']);
        expect(t.size).toBe(5);
        expect(map.has('unknown')).toBe(false);
    });

    test('keeps sizes absent without files:view_size', () => {
        const map = new Map([['h1', torrent({ torrent_id: 'h1' })]]);
        applyTorrentUpdate(map, {
            torrents: [{ ...torrent({}), torrent_id: 'h1', completion_on: 0 } as TorrentLiveItem],
        });
        expect(map.get('h1')!.size).toBeUndefined();
    });
});

describe('selectRange', () => {
    const order = [5, 4, 3, 2, 1];

    test('plain click toggles', () => {
        expect([...selectRange(new Set(), order, null, 3, false)]).toEqual([3]);
        expect([...selectRange(new Set([3]), order, 3, 3, false)]).toEqual([]);
    });

    test('shift-click selects the range from the anchor in display order', () => {
        const out = selectRange(new Set([4]), order, 4, 2, true);
        expect([...out].sort()).toEqual([2, 3, 4]);
    });
});

describe('formatting', () => {
    test('eta, speed, ratio', () => {
        expect(formatEta(8640000)).toBe('');
        expect(formatEta(3700)).toBe('1h 1m');
        expect(formatEta(90000)).toBe('1d 1h');
        expect(formatSpeed(0)).toBe('');
        expect(formatSpeed(1536)).toBe('1.5 KiB/s');
        expect(formatRatio(1.234)).toBe('1.23');
        expect(formatRatio(10000)).toBe('inf');
    });
});
