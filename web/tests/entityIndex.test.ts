import { afterEach, beforeEach, expect, jest, test } from 'bun:test';
import * as vue from 'vue';
import { useEntityIndex } from '../app/composables/useEntityIndex';

// The list pages of the actors and studios, without the pages
const globals = globalThis as Record<string, unknown>;
const saved: Record<string, unknown> = {};
const { effectScope, nextTick, ref } = vue;

type Answer = { data: { id: number }[]; total: number };
let requests: { args: unknown[]; done: (answer: Answer) => void; fail: () => void }[] = [];
const fetchPage = (...args: unknown[]) =>
    new Promise<Answer>((done, reject) => {
        requests.push({ args, done, fail: () => reject(new Error('network')) });
    });
const answer = (i: number, id: number) => requests[i]!.done({ data: [{ id }], total: 9 });
const settle = async () => {
    for (let i = 0; i < 5; i++) await nextTick();
};

const url = { page: ref(1), q: ref(''), sort: ref('') };
let mounted: () => void;
let scope = effectScope();
const setup = () => {
    const list = scope.run(() => useEntityIndex<{ id: number }>('actor', fetchPage))!;
    mounted();
    return list;
};

beforeEach(() => {
    jest.useFakeTimers();
    requests = [];
    url.page.value = 1;
    url.q.value = '';
    scope = effectScope();
    const stubs: Record<string, unknown> = {
        ref,
        watch: vue.watch,
        onMounted: (fn: () => void) => (mounted = fn),
        useSettingsStore: () => ({ sortPreferences: { actors: 'scene_count_desc' } }),
        useUrlPagination: () => url.page,
        useUrlString: () => url.q,
        useUrlSort: (initial: string) => {
            url.sort.value = initial;
            return url.sort;
        },
        usePageSize: () => ({ limit: ref(20), updatePageSize: () => {} }),
    };
    for (const [name, stub] of Object.entries(stubs)) {
        saved[name] = globals[name];
        globals[name] = stub;
    }
});
afterEach(() => {
    scope.stop();
    jest.useRealTimers();
    Object.assign(globals, saved);
});

test('loads the page of the URL with the preferred sort', async () => {
    url.page.value = 3;
    const list = setup();
    expect(requests[0]!.args).toEqual([3, 20, '', 'scene_count_desc']);
    expect(list.isLoading.value).toBe(true);
    answer(0, 5);
    await settle();
    expect(list.items.value).toEqual([{ id: 5 }]);
    expect(list.total.value).toBe(9);
    expect(list.isLoading.value).toBe(false);
    expect(requests).toHaveLength(1);
});

test('a search waits 300 ms and starts from page 1; a new sort too', async () => {
    url.page.value = 3;
    const list = setup();
    answer(0, 5);
    await settle();
    list.searchQuery.value = 'an';
    await settle();
    jest.advanceTimersByTime(299);
    await settle();
    expect(requests).toHaveLength(1);
    jest.advanceTimersByTime(1);
    await settle();
    expect(url.q.value).toBe('an');
    expect(requests.slice(1).map((r) => r.args)).toEqual([[1, 20, 'an', 'scene_count_desc']]);
    answer(1, 6);
    await settle();
    list.sortOrder.value = 'name_asc';
    await settle();
    expect(requests.slice(2).map((r) => r.args)).toEqual([[1, 20, 'an', 'name_asc']]);
});

test('a failure shows its message', async () => {
    const list = setup();
    requests[0]!.fail();
    await settle();
    expect(list.error.value).toBe('network');
    expect(list.isLoading.value).toBe(false);
});

test('an answer older than the last request is ignored', async () => {
    const list = setup();
    url.page.value = 2;
    await settle();
    url.page.value = 3;
    await settle();
    answer(2, 3);
    await settle();
    requests[0]!.fail();
    answer(1, 2);
    await settle();
    expect(list.items.value).toEqual([{ id: 3 }]);
    expect(list.error.value).toBeNull();
    // The late answer of page 2 used to bring page 2 back
    expect(url.page.value).toBe(3);
    expect(requests).toHaveLength(3);
});

test('loading until the last request is answered', async () => {
    const list = setup();
    url.page.value = 2;
    await settle();
    answer(0, 1);
    await settle();
    expect(list.isLoading.value).toBe(true);
    answer(1, 2);
    await settle();
    expect(list.isLoading.value).toBe(false);
});
