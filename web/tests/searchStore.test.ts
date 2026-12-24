import { beforeEach, describe, expect, mock, test } from 'bun:test';
import { createPinia, setActivePinia } from 'pinia';
import { nextTick } from 'vue';
import { api, granted, later, settings } from './support/nuxtGlobals';
import { useDataVersion } from '../app/composables/useDataVersion';
import * as searchText from '../app/utils/searchText';
import type { SavedSearchFilters } from '../app/types/saved_search';

const stores = await import('../app/stores/search');
const { usePickerSearchStore, useSearchStore } = stores;
// The alias of the app does not exist in the tests
mock.module('~/stores/search', () => stores);
mock.module('~/utils/searchText', () => searchText);
const { searchStateFromQuery, searchStateToQuery } = await import('../app/utils/searchUrlState');

type Params = Record<string, string | number | undefined>;

let calls: Params[] = [];

/** The scenes of a page: page 2 of 3 per page holds 4, 5, 6. */
const pageOf = (params: Params) => {
    const [page, limit] = [Number(params.page), Number(params.limit)];
    const ids = Array.from({ length: limit }, (_, i) => (page - 1) * limit + i + 1);
    return { data: ids.map((id) => ({ id })), total: 90, ratings: { [ids[0]!]: page } };
};

beforeEach(() => {
    setActivePinia(createPinia());
    calls = [];
    granted.clear();
    Object.assign(settings, { videosPerPage: 3, infiniteScroll: false });
    api.searchScenes = async (params: Params) => {
        calls.push(params);
        return pageOf(params);
    };
});

const ids = (store: { scenes: { id: number }[] }) => store.scenes.map((s) => s.id);

/** Every criterion of the search page, none at its default. */
const everything: SavedSearchFilters = {
    query: 'two words',
    match_type: 'words',
    search_in: ['title', 'tags'],
    selected_tags: ['a', 'b'],
    selected_actors: ['Al'],
    studio: 'Lab',
    resolution: '1080p',
    min_duration: 60,
    max_duration: 600,
    min_size: 10,
    max_size: 20,
    watched: false,
    rated: true,
    has_markers: false,
    has_actors: true,
    has_tags: false,
    has_studio: true,
    has_source: false,
    source_sites: ['one.test'],
    min_date: '2024-01-01',
    max_date: '2024-02-01',
    liked: true,
    min_rating: 1.5,
    max_rating: 4,
    min_jizz_count: 1,
    max_jizz_count: 9,
    selected_marker_labels: ['x'],
    sort: 'title_asc',
};

describe('search criteria', () => {
    test('a saved search keeps every criterion', () => {
        const store = useSearchStore();
        expect(store.getCurrentFilters()).toEqual({});
        store.page = 4;
        store.loadFilters(everything);
        expect(store.getCurrentFilters()).toEqual(everything);
        expect(store.page).toBe(1);
        store.resetFilters();
        expect(store.getCurrentFilters()).toEqual({});
        expect(store.hasActiveFilters).toBe(false);
    });

    test('the URL keeps every criterion, the page and nothing at its default', () => {
        const store = useSearchStore();
        expect(searchStateToQuery(store.getUrlState())).toEqual({});
        store.loadFilters(everything);
        store.page = 3;
        const query = searchStateToQuery(store.getUrlState());
        expect(query.page).toBe('3');
        expect(query.watched).toBe('false');

        const other = usePickerSearchStore();
        expect(other.applyUrlState(searchStateFromQuery(query))).toBe(true);
        expect(other.getCurrentFilters()).toEqual(everything);
        expect(other.page).toBe(3);
    });

    test('nonsense in the URL is ignored', () => {
        const state = searchStateFromQuery({
            page: '-2',
            min_duration: 'x',
            watched: 'maybe',
            match_type: 'strict',
            search_in: 'nowhere,title',
            seed: '1.5',
        });
        expect(state).toMatchObject({ page: 1, minDuration: 0, matchType: 'words', seed: 0 });
        expect(state.status.watched).toBeNull();
        expect(state.searchIn).toEqual(['title']);
    });

    test('the sizes are only asked for with the permission', () => {
        const store = useSearchStore();
        store.loadFilters({ min_size: 10, max_size: 20, sort: 'size_desc' });
        expect(store.getSearchParams()).toEqual({});
        granted.add('files:view_size');
        expect(store.getSearchParams()).toEqual({ min_size: 10, max_size: 20, sort: 'size_desc' });
    });

    test('the text options are only sent with a text', () => {
        const store = useSearchStore();
        store.loadFilters({ match_type: 'exact', search_in: ['title'] });
        expect(store.getSearchParams()).toEqual({});
        store.query = 'x';
        expect(store.getSearchParams()).toEqual({
            q: 'x',
            match_type: 'exact',
            search_in: 'title',
        });
    });

    test('a random sort always has a seed, kept on Back', async () => {
        const store = useSearchStore();
        store.sort = 'random';
        await nextTick();
        const seed = store.seed;
        expect(seed).toBeGreaterThan(0);
        expect(store.getSearchParams()).toEqual({ sort: 'random', seed });

        // The URL has no seed yet: it must be completed
        expect(store.applyUrlState(searchStateFromQuery({ sort: 'random' }))).toBe(false);
        expect(store.seed).toBeGreaterThan(0);
        expect(store.applyUrlState(searchStateFromQuery({ sort: 'random', seed: '42' }))).toBe(
            true,
        );
        await nextTick();
        expect(store.seed).toBe(42);
        store.sort = 'title_asc';
        await nextTick();
        expect(store.seed).toBe(0);
    });
});

describe('search results', () => {
    test('a page replaces the list, with infinite scroll the next one is added', async () => {
        const store = useSearchStore();
        await store.search();
        expect(ids(store)).toEqual([1, 2, 3]);
        store.page = 2;
        await store.search();
        expect(ids(store)).toEqual([4, 5, 6]);

        settings.infiniteScroll = true;
        store.page = 3;
        await store.search();
        expect(ids(store)).toEqual([4, 5, 6, 7, 8, 9]);
        expect(store.ratings).toEqual({ 4: 2, 7: 3 });
        await store.loadPrevious();
        expect(ids(store)).toEqual([1, 2, 3, 4, 5, 6, 7, 8, 9]);

        // Other criteria: nothing of the old list stays
        store.studio = 'Lab';
        store.page = 1;
        await store.search();
        expect(ids(store)).toEqual([1, 2, 3]);
    });

    test('the answer of an older search is dropped', async () => {
        const store = useSearchStore();
        const slow = later<ReturnType<typeof pageOf>>();
        api.searchScenes = () => slow.promise;
        const first = store.search();
        expect(store.isLoading).toBe(true);

        api.searchScenes = async () => ({ data: [{ id: 50 }], total: 1 });
        store.query = 'x';
        await store.search();
        slow.resolve(pageOf({ page: 1, limit: 3 }));
        await first;
        expect(ids(store)).toEqual([50]);
        expect(store.total).toBe(1);
        expect(store.isLoading).toBe(false);
    });

    test('a failure is told and the next search clears it', async () => {
        const store = useSearchStore();
        const works = api.searchScenes;
        api.searchScenes = async () => {
            throw new Error('down');
        };
        await store.search();
        expect(store.error).toBe('down');
        expect(store.isLoading).toBe(false);
        api.searchScenes = works;
        await store.search();
        expect(store.error).toBe('');
        expect(ids(store)).toEqual([1, 2, 3]);
    });

    test('back to the same list: refreshed in place, unless something was edited', async () => {
        settings.infiniteScroll = true;
        const store = useSearchStore();
        await store.search();
        store.page = 2;
        await store.search();
        calls = [];

        const back = store.search();
        expect(store.isLoading).toBe(false);
        expect(ids(store)).toEqual([1, 2, 3, 4, 5, 6]);
        await back;
        expect(calls.map((c) => c.page)).toEqual([1, 2]);

        useDataVersion().bump();
        const reload = store.search();
        expect(store.isLoading).toBe(true);
        await reload;
        expect(ids(store)).toEqual([1, 2, 3, 4, 5, 6]);
    });

    test('the picker does not change the search page', async () => {
        const page = useSearchStore();
        const picker = usePickerSearchStore();
        page.query = 'mine';
        await page.search();
        picker.query = 'other';
        picker.page = 2;
        await picker.search();
        expect(page.query).toBe('mine');
        expect(ids(page)).toEqual([1, 2, 3]);
    });
});
