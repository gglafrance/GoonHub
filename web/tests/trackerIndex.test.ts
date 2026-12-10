import { describe, expect, test } from 'bun:test';
import {
    defaultTrackerSearchState,
    trackerActiveFilterCount,
    trackerApiErrorText,
    trackerCategoryTree,
    trackerCrawlProgress,
    trackerErrorText,
    trackerIntervalMs,
    trackerSearchQueryString,
    trackerStateFromQuery,
    trackerStateToQuery,
    trackerTotalLabel,
} from '../app/utils/trackerIndex';

describe('tracker search state in the URL', () => {
    test('defaults leave the URL empty and round trip', () => {
        const d = defaultTrackerSearchState();
        expect(trackerStateToQuery(d)).toEqual({});
        expect(trackerStateFromQuery({})).toEqual(d);
    });

    test('a full state round trips through the query', () => {
        const s = {
            ...defaultTrackerSearchState(),
            q: 'bear "big party"',
            mode: 'exact' as const,
            trackers: ['gaytor', 'gaytorrents'],
            source: 'live' as const,
            categories: ['12'],
            tags: ['bear', 'outdoor'],
            excludeTags: ['solo'],
            sizeMin: 0.5,
            sizeMax: 4,
            addedAfter: '2024-01-01',
            addedBefore: '2024-12-31',
            minSeeders: 3,
            freeleech: true,
            hideDead: true,
            showExcluded: true,
            sort: 'seeders' as const,
            order: 'asc' as const,
            page: 3,
        };
        expect(trackerStateFromQuery(trackerStateToQuery(s))).toEqual(s);
    });

    test('invalid values fall back to the defaults', () => {
        const s = trackerStateFromQuery({
            mode: 'fuzzy',
            sort: 'random',
            page: '-2',
            size_min: 'abc',
            added_after: 'yesterday',
            source: 'index',
        });
        expect(s.mode).toBe('smart');
        expect(s.sort).toBe('relevance');
        expect(s.page).toBe(1);
        expect(s.sizeMin).toBe(0);
        expect(s.addedAfter).toBe('');
        expect(s.source).toBe('');
    });
});

describe('search API parameters', () => {
    test('sizes in bytes, flags, live cursors', () => {
        const qs = trackerSearchQueryString({
            ...defaultTrackerSearchState(),
            q: ' twink ',
            sizeMin: 1,
            freeleech: true,
            trackers: ['gaytor'],
            perPage: 50,
            cursor: { gaytor: 'abc 1', gaytorrents: '' },
        });
        const sp = new URLSearchParams(qs);
        expect(sp.get('q')).toBe('twink');
        expect(sp.get('size_min')).toBe(String(1024 ** 3));
        expect(sp.get('freeleech')).toBe('true');
        expect(sp.get('trackers')).toBe('gaytor');
        expect(sp.get('cursor[gaytor]')).toBe('abc 1');
        expect(sp.has('cursor[gaytorrents]')).toBe(false);
        expect(sp.has('mode')).toBe(false);
        expect(sp.has('page')).toBe(false);
        expect(sp.get('sort')).toBe('relevance');
    });

    test('active filters count the filters only', () => {
        const d = defaultTrackerSearchState();
        expect(trackerActiveFilterCount({ ...d, q: 'x', page: 4, sort: 'size' })).toBe(0);
        expect(trackerActiveFilterCount({ ...d, sizeMin: 1, sizeMax: 2, freeleech: true })).toBe(2);
    });
});

describe('labels and errors', () => {
    test('capped totals', () => {
        expect(trackerTotalLabel(10000, true)).toBe('10,000+');
        expect(trackerTotalLabel(42, false)).toBe('42');
    });

    test('tracker error codes, lower or upper case', () => {
        expect(trackerErrorText('signed_out')).toContain('Settings > Torrents > Trackers');
        expect(trackerErrorText('TRACKER_SIGNED_OUT')).toContain('Session expired');
        expect(trackerErrorText('unreachable', 'proxy refused')).toBe('proxy refused');
        expect(trackerErrorText('weird', 'raw')).toBe('raw');
    });

    test('API errors: quota and tracker codes', () => {
        const quota = Object.assign(new Error('the download quota is used up'), {
            status: 409,
            body: { code: 'CONFLICT' },
        });
        expect(trackerApiErrorText(quota, 'x')).toContain('quota');
        const signed = Object.assign(new Error('Not signed in'), {
            status: 502,
            body: { code: 'TRACKER_SIGNED_OUT' },
        });
        expect(trackerApiErrorText(signed, 'x')).toContain('Session expired');
        expect(trackerApiErrorText('nope', 'fallback')).toBe('fallback');
    });
});

describe('crawl and categories', () => {
    test('backfill progress', () => {
        const crawl = { remote_total: 200, backfill_done: false };
        expect(
            trackerCrawlProgress({
                stats: { torrents: 50, with_details: 0, details_queued: 0, excluded: 0 },
                crawl: crawl as never,
            }).percent,
        ).toBe(25);
        expect(trackerCrawlProgress({}).percent).toBeNull();
    });

    test('category tree', () => {
        const tree = trackerCategoryTree([
            { id: '1', name: 'Movies' },
            { id: '2', name: 'HD', parent: '1' },
            { id: '3', name: 'Pics' },
        ]);
        expect(tree.map((t) => [t.main.id, t.subs.map((s) => s.id)])).toEqual([
            ['1', ['2']],
            ['3', []],
        ]);
    });

    test('request interval stays at 1 s at least', () => {
        expect(trackerIntervalMs(0.2)).toBe(1000);
        expect(trackerIntervalMs(3)).toBe(3000);
    });
});
