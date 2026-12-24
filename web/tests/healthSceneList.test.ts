import { afterEach, beforeEach, expect, test } from 'bun:test';
import { ref } from 'vue';
import { useHealthSceneList } from '../app/composables/useHealthSceneList';

const globals = globalThis as Record<string, unknown>;
const savedRef = globals.ref;

let requests: {
    page: number;
    done: (rows: string[], pages: number) => void;
    fail: () => void;
}[] = [];
const fetchPage = (page: number) =>
    new Promise<{ data: string[]; pagination: { total_items: number; total_pages: number } }>(
        (resolve, reject) => {
            requests.push({
                page,
                done: (data, pages) =>
                    resolve({ data, pagination: { total_items: pages * 25, total_pages: pages } }),
                fail: () => reject(new Error('network')),
            });
        },
    );
const settle = async () => {
    for (let i = 0; i < 10; i++) await Promise.resolve();
};

beforeEach(() => {
    requests = [];
    globals.ref = ref;
});
afterEach(() => {
    globals.ref = savedRef;
});

test('loads a page and its totals', async () => {
    const list = useHealthSceneList(fetchPage);
    list.goTo(2);
    expect(list.loading.value).toBe(true);
    requests[0]!.done(['a'], 3);
    await settle();
    expect(list.rows.value).toEqual(['a']);
    expect([list.page.value, list.total.value, list.totalPages.value]).toEqual([2, 75, 3]);
    expect(list.loading.value).toBe(false);
});

test('a list that got shorter goes back to its last page', async () => {
    const list = useHealthSceneList(fetchPage);
    list.goTo(4);
    requests[0]!.done([], 2);
    await settle();
    expect(requests.map((r) => r.page)).toEqual([4, 2]);
    expect(list.loading.value).toBe(true);
    requests[1]!.done(['b'], 2);
    await settle();
    expect(list.rows.value).toEqual(['b']);
    expect(list.loading.value).toBe(false);
});

test('a failure shows its message', async () => {
    const list = useHealthSceneList(fetchPage);
    list.load();
    requests[0]!.fail();
    await settle();
    expect(list.error.value).toBe('network');
    expect(list.loading.value).toBe(false);
});

test('an answer older than the last request is ignored (filter changed meanwhile)', async () => {
    const list = useHealthSceneList(fetchPage);
    list.goTo(3);
    list.goTo(1);
    requests[1]!.done(['new'], 1);
    await settle();
    // Late: it must not replace the rows, nor ask for another page
    requests[0]!.done(['old'], 2);
    await settle();
    expect(list.rows.value).toEqual(['new']);
    expect(list.totalPages.value).toBe(1);
    expect(requests).toHaveLength(2);
    list.load();
    list.load();
    requests[2]!.fail();
    await settle();
    expect(list.error.value).toBe('');
    expect(list.loading.value).toBe(true);
});
