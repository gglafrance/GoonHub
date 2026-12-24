import { afterEach, beforeEach, expect, jest, test } from 'bun:test';
import * as vue from 'vue';
import { useDialogSearchList } from '../app/composables/useDialogSearchList';

// The searched lists of the bulk dialogs (actors, studios)
const globals = globalThis as Record<string, unknown>;
const names = ['ref', 'computed', 'watch', 'nextTick'] as const;
const saved: Record<string, unknown> = {};
const { effectScope, nextTick, ref } = vue;

let requests: {
    query: string | undefined;
    done: (names: string[]) => void;
    fail: () => void;
}[] = [];
const fetchItems = (query: string | undefined) =>
    new Promise<{ data: string[] }>((resolve, reject) => {
        requests.push({
            query,
            done: (data) => resolve({ data }),
            fail: () => reject(new Error('network')),
        });
    });
const settle = async () => {
    for (let i = 0; i < 5; i++) await nextTick();
};

const visible = ref(false);
const onClose = jest.fn();
let scope = effectScope();
const setup = () =>
    scope.run(() => useDialogSearchList(() => visible.value, fetchItems, 'Failed', onClose))!;

beforeEach(() => {
    jest.useFakeTimers();
    requests = [];
    visible.value = false;
    onClose.mockClear();
    scope = effectScope();
    for (const name of names) {
        saved[name] = globals[name];
        globals[name] = vue[name];
    }
});
afterEach(() => {
    scope.stop();
    jest.useRealTimers();
    Object.assign(globals, saved);
});

test('loads when the dialog opens, with a skeleton until the first answer', async () => {
    const list = setup();
    expect(requests).toHaveLength(0);
    visible.value = true;
    await settle();
    expect(requests.map((r) => r.query)).toEqual([undefined]);
    expect(list.showSkeleton.value).toBe(true);
    requests[0]!.done(['a']);
    await settle();
    expect(list.items.value).toEqual(['a']);
    list.load();
    expect(list.loadingItems.value).toBe(true);
    expect(list.showSkeleton.value).toBe(false);
});

test('searches 300 ms after the last key', async () => {
    visible.value = true;
    const list = setup();
    requests[0]!.done(['a']);
    list.searchQuery.value = 'x';
    await settle();
    jest.advanceTimersByTime(200);
    list.searchQuery.value = 'xy';
    await settle();
    jest.advanceTimersByTime(299);
    expect(requests).toHaveLength(1);
    jest.advanceTimersByTime(1);
    expect(requests.slice(1).map((r) => r.query)).toEqual(['xy']);
});

test('closing empties the list and lets the dialog reset the rest', async () => {
    visible.value = true;
    const list = setup();
    requests[0]!.fail();
    await settle();
    expect(list.error.value).toBe('network');
    visible.value = false;
    await settle();
    expect(list.items.value).toEqual([]);
    expect(list.error.value).toBeNull();
    expect(onClose).toHaveBeenCalledTimes(1);
});

test('an answer older than the last search is ignored', async () => {
    visible.value = true;
    const list = setup();
    list.load();
    requests[1]!.done(['new']);
    await settle();
    requests[0]!.done(['old']);
    await settle();
    expect(list.items.value).toEqual(['new']);
    expect(list.loadingItems.value).toBe(false);
});

test('a closed dialog loads nothing and forgets the answers under way', async () => {
    visible.value = true;
    const list = setup();
    list.searchQuery.value = 'x';
    await settle();
    visible.value = false;
    await settle();
    requests[0]!.done(['late']);
    jest.advanceTimersByTime(1000);
    await settle();
    expect(requests).toHaveLength(1);
    expect(list.items.value).toEqual([]);
    // Opened again: the skeleton, then the list
    visible.value = true;
    await settle();
    expect(list.showSkeleton.value).toBe(true);
});
