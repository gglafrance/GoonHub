import { afterEach, beforeEach, describe, expect, jest, test } from 'bun:test';
import * as vue from 'vue';
import { useEntityApi } from '../app/composables/useEntityApi';
import { useEntityInteractions } from '../app/composables/useEntityInteractions';
import { useEntityScenes } from '../app/composables/useEntityScenes';
import { useSceneSelection } from '../app/composables/useSceneSelection';
import * as cardSidecars from '../app/utils/cardSidecars';
import * as infinitePages from '../app/utils/infinitePages';

// The state of the actor and studio pages, without the pages
const globals = globalThis as Record<string, unknown>;
const saved: Record<string, unknown> = {};
const { effectScope, nextTick, reactive, ref } = vue;

const settings = reactive({
    videosPerPage: 2,
    infiniteScroll: false,
    listFieldsParam: 'f',
    sortPreferences: { actor_scenes: '', studio_scenes: 'title_asc' },
});
const url = { page: ref(1), q: ref(''), sort: ref(''), seed: ref(7) };

type Call = { name: string; args: unknown[]; done: (value: unknown) => void; fail: () => void };
let calls: Call[] = [];
const request =
    (name: string) =>
    (...args: unknown[]) =>
        new Promise((resolve, reject) => {
            calls.push({ name, args, done: resolve, fail: () => reject(new Error('network')) });
        });
const requests = (kind: string) =>
    new Proxy({}, { get: (_, name) => request(`${kind}.${String(name)}`) });

const settle = async () => {
    for (let i = 0; i < 5; i++) await nextTick();
};
let scope = effectScope();

beforeEach(() => {
    jest.useFakeTimers();
    calls = [];
    Object.assign(settings, { infiniteScroll: false });
    url.page.value = 1;
    url.q.value = '';
    scope = effectScope();
    const stubs: Record<string, unknown> = {
        ...vue,
        ...cardSidecars,
        ...infinitePages,
        useEntityApi,
        useSceneSelection,
        toggleSceneInSelection: (ids: Set<number>, _page: number[], id: number) =>
            new Set([...ids, id]),
        useApiActors: () => requests('actors'),
        useApiStudios: () => requests('studios'),
        useSettingsStore: () => settings,
        useMyPermissions: () => ({ has: () => true }),
        hasMyPermission: () => true,
        sanitizeSceneSort: (sort: string) => sort,
        sceneSortAllowed: () => true,
        allowedSortOptions: (options: unknown) => options,
        useUrlPagination: () => url.page,
        useUrlString: () => url.q,
        useUrlSort: (initial: string) => {
            url.sort.value = initial;
            return url.sort;
        },
        useUrlSeed: () => ({ seed: url.seed, reshuffle: () => url.seed.value++ }),
        useSceneListView: () => ({ isTable: ref(false) }),
        useCardSelectMode: () => {},
        useInfiniteScrollPosition: () => ({ keepPositionWhile: (fn: () => unknown) => fn() }),
    };
    for (const [name, stub] of Object.entries(stubs)) {
        if (name === 'default') continue;
        saved[name] = globals[name];
        globals[name] = stub;
    }
});
afterEach(() => {
    scope.stop();
    jest.useRealTimers();
    Object.assign(globals, saved);
});

describe('rating and like', () => {
    const setup = () => {
        const entity = ref<{ uuid: string } | null>({ uuid: 'u1' });
        return scope.run(() => useEntityInteractions('actor', entity))!;
    };

    test('loads the rating and the like of the user', async () => {
        const state = setup();
        const loading = state.load();
        expect(calls[0]).toMatchObject({ name: 'actors.fetchActorInteractions', args: ['u1'] });
        calls[0]!.done({ rating: 3.5, liked: true });
        await loading;
        expect(state.displayRating.value).toBe(3.5);
        expect([3, 4, 5].map(state.starState)).toEqual(['full', 'half', 'empty']);
        expect(state.liked.value).toBe(true);
    });

    test('hovering shows the rating under the pointer', () => {
        const state = setup();
        state.hoverStar(4, true);
        expect(state.displayRating.value).toBe(3.5);
        state.leaveStars();
        expect(state.displayRating.value).toBe(0);
    });

    test('a click rates at once, a failure puts the old rating back', async () => {
        const state = setup();
        const rating = state.clickStar(4, false);
        expect(state.displayRating.value).toBe(4);
        expect(calls[0]).toMatchObject({ name: 'actors.setActorRating', args: ['u1', 4] });
        calls[0]!.done(null);
        await rating;

        const failing = state.clickStar(2, true);
        expect(state.displayRating.value).toBe(1.5);
        calls[1]!.fail();
        await failing;
        expect(state.displayRating.value).toBe(4);
    });

    test('the same rating again clears it', async () => {
        const state = setup();
        const rating = state.clickStar(4, false);
        calls[0]!.done(null);
        await rating;
        const clearing = state.clickStar(4, false);
        expect(state.displayRating.value).toBe(0);
        expect(calls[1]).toMatchObject({ name: 'actors.deleteActorRating', args: ['u1'] });
        calls[1]!.fail();
        await clearing;
        expect(state.displayRating.value).toBe(4);
    });

    test('like: shown at once, then the answer; the old value after a failure', async () => {
        const state = setup();
        const liking = state.toggleLike();
        expect(state.liked.value).toBe(true);
        expect(state.likeAnimating.value).toBe(true);
        jest.advanceTimersByTime(300);
        expect(state.likeAnimating.value).toBe(false);
        calls[0]!.done({ liked: true });
        await liking;
        const failing = state.toggleLike();
        expect(state.liked.value).toBe(false);
        calls[1]!.fail();
        await failing;
        expect(state.liked.value).toBe(true);
    });
});

describe('scene list', () => {
    const setup = () => {
        const entity = ref<{ name: string } | null>({ name: 'Studio X' });
        return scope.run(() => useEntityScenes('studio', entity, ref('u2')))!;
    };
    const answer = (call: Call, ids: number[], total: number) =>
        call.done({ data: ids.map((id) => ({ id })), total });
    const shown = (list: ReturnType<typeof setup>) => list.scenes.value.map((s) => s.id);

    test('asks for the page with the search, the default sort and the card fields', async () => {
        const list = setup();
        list.load(1);
        expect(calls[0]).toMatchObject({
            name: 'studios.fetchStudioScenes',
            args: ['u2', 1, 2, undefined, 'title_asc', 'Studio X', undefined, 'f'],
        });
        answer(calls[0]!, [1, 2], 5);
        await settle();
        expect(shown(list)).toEqual([1, 2]);
        expect(list.total.value).toBe(5);
        expect(list.hasMore.value).toBe(true);
        expect(list.isLoading.value).toBe(false);
    });

    test('an answer older than the last request is ignored', async () => {
        const list = setup();
        list.load(1);
        list.load(2);
        answer(calls[1]!, [3, 4], 5);
        await settle();
        answer(calls[0]!, [1, 2], 5);
        await settle();
        expect(shown(list)).toEqual([3, 4]);
    });

    test('a search waits 300 ms, drops the selection and goes back to page 1', async () => {
        const list = setup();
        url.page.value = 3;
        await settle();
        list.selection.selectAll([1]);
        calls = [];
        list.query.value = 'beach';
        list.onSearchInput();
        jest.advanceTimersByTime(299);
        expect(url.q.value).toBe('');
        jest.advanceTimersByTime(1);
        await settle();
        expect(url.q.value).toBe('beach');
        expect(url.page.value).toBe(1);
        expect(list.selection.hasSelection.value).toBe(false);
        expect(calls).toHaveLength(1);
        expect(calls[0]!.args.slice(1, 4)).toEqual([1, 2, 'beach']);
    });

    test('"Select all" takes the scenes of the search', async () => {
        url.q.value = 'beach';
        const list = setup();
        list.load(1);
        answer(calls[0]!, [1, 2], 3);
        const selecting = list.selectAllScenes();
        expect(calls[1]).toMatchObject({
            name: 'studios.fetchAllStudioSceneIDs',
            args: ['u2', 'Studio X', 'beach'],
        });
        expect(list.selection.isSelectingAll.value).toBe(true);
        calls[1]!.done([1, 2, 3]);
        await selecting;
        expect(list.allSelected.value).toBe(true);
        expect(list.selection.isSelectingAll.value).toBe(false);
    });

    test('infinite scroll: the next page is added to the list', async () => {
        settings.infiniteScroll = true;
        const list = setup();
        list.load(1);
        answer(calls[0]!, [1, 2], 3);
        await settle();
        list.loadMore();
        await settle();
        expect(list.isLoadingMore.value).toBe(true);
        answer(calls[1]!, [3], 3);
        await settle();
        expect(shown(list)).toEqual([1, 2, 3]);
        expect(list.hasMore.value).toBe(false);
    });
});
