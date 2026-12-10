// Tracker index (docs/TRACKER_INDEX.md): the search state in the URL, the API parameters of the
// search, and the texts of the tracker errors. Pure helpers, tests in tests/trackerIndex.test.ts.
import type { LocationQuery } from 'vue-router';
import type {
    TrackerAccountView,
    TrackerCategory,
    TrackerSearchMode,
    TrackerSearchParams,
    TrackerSearchState,
    TrackerSort,
} from '~/types/trackerIndex';
import { queryEnum, queryList, queryPositiveInt, queryString } from './urlQuery';

export const TRACKER_SORTS: { value: TrackerSort; label: string }[] = [
    { value: 'relevance', label: 'Relevance' },
    { value: 'added', label: 'Newest' },
    { value: 'seeders', label: 'Seeders' },
    { value: 'size', label: 'Size' },
    { value: 'snatched', label: 'Snatched' },
    { value: 'title', label: 'Title' },
];

const SORT_VALUES: TrackerSort[] = [
    'relevance',
    'added',
    'seeders',
    'leechers',
    'size',
    'snatched',
    'title',
];
const MODE_VALUES: TrackerSearchMode[] = ['smart', 'words', 'exact'];

/** Bytes in a GB (the size filters are typed in GB). */
export const TRACKER_GB = 1024 ** 3;

/** Results per page of the index section. */
export const TRACKER_PER_PAGE = 50;

export function defaultTrackerSearchState(): TrackerSearchState {
    return {
        q: '',
        mode: 'smart',
        trackers: [],
        source: '',
        categories: [],
        tags: [],
        excludeTags: [],
        sizeMin: 0,
        sizeMax: 0,
        addedAfter: '',
        addedBefore: '',
        minSeeders: 0,
        freeleech: false,
        hideDead: false,
        showExcluded: false,
        sort: 'relevance',
        order: 'desc',
        page: 1,
    };
}

const positiveNumber = (raw: string): number => {
    const n = Number(raw);
    return Number.isFinite(n) && n > 0 ? n : 0;
};
const isDate = (v: string): string => (/^\d{4}-\d{2}-\d{2}$/.test(v) ? v : '');
const flag = (raw: string): boolean => raw === '1' || raw === 'true';

/** The search state of the page URL (missing values take the defaults). */
export function trackerStateFromQuery(query: LocationQuery): TrackerSearchState {
    const d = defaultTrackerSearchState();
    return {
        q: queryString(query.q),
        mode: queryEnum(query.mode, MODE_VALUES, d.mode),
        trackers: queryList(query.trackers),
        source: queryString(query.source) === 'live' ? 'live' : '',
        categories: queryList(query.categories),
        tags: queryList(query.tags),
        excludeTags: queryList(query.exclude_tags),
        sizeMin: positiveNumber(queryString(query.size_min)),
        sizeMax: positiveNumber(queryString(query.size_max)),
        addedAfter: isDate(queryString(query.added_after)),
        addedBefore: isDate(queryString(query.added_before)),
        minSeeders: Math.floor(positiveNumber(queryString(query.min_seeders))),
        freeleech: flag(queryString(query.freeleech)),
        hideDead: flag(queryString(query.hide_dead)),
        showExcluded: flag(queryString(query.show_excluded)),
        sort: queryEnum(query.sort, SORT_VALUES, d.sort),
        order: queryString(query.order) === 'asc' ? 'asc' : 'desc',
        page: queryPositiveInt(query.page, 1),
    };
}

/** The page URL query of a state: only the values that differ from the defaults. */
export function trackerStateToQuery(state: TrackerSearchState): Record<string, string> {
    const out: Record<string, string> = {};
    const put = (
        key: string,
        value: string | number | boolean,
        unless: string | number | boolean,
    ) => {
        if (value !== unless && value !== '') out[key] = String(value === true ? 1 : value);
    };
    put('q', state.q.trim(), '');
    put('mode', state.mode, 'smart');
    put('trackers', state.trackers.join(','), '');
    put('source', state.source, '');
    put('categories', state.categories.join(','), '');
    put('tags', state.tags.join(','), '');
    put('exclude_tags', state.excludeTags.join(','), '');
    put('size_min', state.sizeMin, 0);
    put('size_max', state.sizeMax, 0);
    put('added_after', state.addedAfter, '');
    put('added_before', state.addedBefore, '');
    put('min_seeders', state.minSeeders, 0);
    put('freeleech', state.freeleech, false);
    put('hide_dead', state.hideDead, false);
    put('show_excluded', state.showExcluded, false);
    put('sort', state.sort, 'relevance');
    put('order', state.order, 'desc');
    put('page', state.page, 1);
    return out;
}

/** The query string of GET /torrents/indexer/search (sizes in bytes, live cursors as
 * `cursor[<tracker>]`). */
export function trackerSearchQueryString(p: TrackerSearchParams): string {
    const sp = new URLSearchParams();
    const set = (key: string, value: string | number | boolean | undefined) => {
        if (value === undefined || value === '' || value === 0 || value === false) return;
        sp.set(key, value === true ? 'true' : String(value));
    };
    set('q', p.q.trim());
    set('mode', p.mode === 'smart' ? '' : p.mode);
    set('trackers', p.trackers.join(','));
    set('source', p.source);
    set('categories', p.categories.join(','));
    set('tags', p.tags.join(','));
    set('exclude_tags', p.excludeTags.join(','));
    set('size_min', p.sizeMin > 0 ? Math.round(p.sizeMin * TRACKER_GB) : 0);
    set('size_max', p.sizeMax > 0 ? Math.round(p.sizeMax * TRACKER_GB) : 0);
    set('added_after', p.addedAfter);
    set('added_before', p.addedBefore);
    set('min_seeders', p.minSeeders);
    set('freeleech', p.freeleech);
    set('hide_dead', p.hideDead);
    set('show_excluded', p.showExcluded);
    set('sort', p.sort);
    set('order', p.order);
    set('page', p.page > 1 ? p.page : 0);
    set('per_page', p.perPage);
    for (const [tracker, cursor] of Object.entries(p.cursor ?? {})) {
        if (cursor) sp.set(`cursor[${tracker}]`, cursor);
    }
    return sp.toString();
}

/** Number of filters set (the text, sort and page left out). */
export function trackerActiveFilterCount(s: TrackerSearchState): number {
    return [
        s.trackers.length > 0,
        s.source === 'live',
        s.categories.length > 0,
        s.tags.length > 0,
        s.excludeTags.length > 0,
        s.sizeMin > 0 || s.sizeMax > 0,
        s.addedAfter !== '' || s.addedBefore !== '',
        s.minSeeders > 0,
        s.freeleech,
        s.hideDead,
        s.showExcluded,
    ].filter(Boolean).length;
}

/** "10,000+" when the count stopped at the cap. */
export function trackerTotalLabel(total: number, capped: boolean): string {
    return `${total.toLocaleString('en-US')}${capped ? '+' : ''}`;
}

/** Text of a tracker error code (live sections, test results, API errors). */
export function trackerErrorText(code: string | undefined, fallback = ''): string {
    switch ((code ?? '').toLowerCase().replace(/^tracker_/, '')) {
        case 'signed_out':
            return 'Session expired, update the cookies in Settings > Torrents > Trackers.';
        case 'bad_credentials':
            return 'The tracker refused the user name or the password.';
        case 'rate_limited':
            return 'The tracker asks to slow down: try again in a moment.';
        case 'unreachable':
            return fallback || 'The tracker (or the proxy) could not be reached.';
        case 'quota':
            return 'The download quota of this account is used up for today.';
        case 'unexpected':
            return fallback || 'The tracker answered a page GoonHub cannot read.';
    }
    return fallback || 'The tracker search failed.';
}

/** Text of an error thrown by the API composables (status + body.code), quota included. */
export function trackerApiErrorText(e: unknown, fallback: string): string {
    if (!(e instanceof Error)) return fallback;
    const err = e as Error & { status?: number; body?: { code?: string } | null };
    const code = err.body?.code ?? '';
    if (err.status === 409 && /quota/i.test(err.message)) return trackerErrorText('quota');
    if (code.startsWith('TRACKER_')) return trackerErrorText(code, err.message);
    return err.message || fallback;
}

/** Backfill progress of an account: indexed torrents of the remote total (percent 0-100, null
 * when the total is unknown). */
export function trackerCrawlProgress(a: Pick<TrackerAccountView, 'stats' | 'crawl'>): {
    indexed: number;
    total: number;
    percent: number | null;
} {
    const indexed = a.stats?.torrents ?? 0;
    const total = a.crawl?.remote_total ?? 0;
    if (a.crawl?.backfill_done) return { indexed, total, percent: 100 };
    return {
        indexed,
        total,
        percent: total > 0 ? Math.min(100, Math.floor((indexed / total) * 100)) : null,
    };
}

/** Main categories with their subcategories, in the driver order. */
export function trackerCategoryTree(
    categories: readonly TrackerCategory[],
): { main: TrackerCategory; subs: TrackerCategory[] }[] {
    const mains = categories.filter((c) => !c.parent);
    return mains.map((main) => ({
        main,
        subs: categories.filter((c) => c.parent === main.id),
    }));
}

/** Toggles a value in a list (new list). */
export function trackerToggleValue(list: readonly string[], value: string): string[] {
    return list.includes(value) ? list.filter((v) => v !== value) : [...list, value];
}

/** Request interval in seconds (shown) <-> milliseconds (stored), at least 1 s. */
export function trackerIntervalSeconds(ms: number): number {
    return Math.round((ms / 1000) * 10) / 10;
}
export function trackerIntervalMs(seconds: number): number {
    return Math.max(1000, Math.round(seconds * 1000));
}

/** Trackers whose .torrent downloads count against a daily quota (Add asks first). */
const DOWNLOAD_QUOTA_TRACKERS = new Set(['gaytor']);
export function trackerHasDownloadQuota(tracker: string): boolean {
    return DOWNLOAD_QUOTA_TRACKERS.has(tracker);
}
