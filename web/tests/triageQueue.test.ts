import { afterAll, beforeAll, beforeEach, describe, expect, test } from 'bun:test';
import { triageQueueKey, useTriageQueue } from '../app/composables/useTriageQueue';
import { deferred, mountComposable, settle, stubGlobals, vueGlobals } from './helpers/composable';

const PAGE = 50;

// The scenes the search answers, in order; `gate` holds the answers back
let library: number[] = [];
let gate: Promise<void> | null = null;
let failing = false;
const requests: { page: number; tag: string | null }[] = [];
const storage = new Map<string, string>();

let restore: () => void;
beforeAll(() => {
    restore = stubGlobals({
        ...vueGlobals(),
        sessionStorage: {
            getItem: (key: string) => storage.get(key) ?? null,
            setItem: (key: string, value: string) => void storage.set(key, value),
            removeItem: (key: string) => void storage.delete(key),
        },
        fetch: async (url: string) => {
            const query = new URLSearchParams(url.split('?')[1]);
            const page = Number(query.get('page'));
            requests.push({ page, tag: query.get('tag') });
            await gate;
            if (failing) throw new Error('offline');
            const found = [...library];
            return {
                data: found.slice((page - 1) * PAGE, page * PAGE).map((id) => ({ id })),
                total: found.length,
            };
        },
        useApiCore: () => ({
            fetchOptions: () => ({}),
            getAuthHeaders: () => ({}),
            handleResponse: async (response: unknown) => response,
        }),
    });
});
afterAll(() => restore());

const range = (from: number, to: number) =>
    Array.from({ length: to - from + 1 }, (_, i) => from + i);

let queue: ReturnType<typeof useTriageQueue>;
const mount = () => {
    queue = mountComposable(() => useTriageQueue()).result;
};

beforeEach(() => {
    library = range(1, 120);
    gate = null;
    failing = false;
    requests.length = 0;
    storage.clear();
    mount();
});

const A = { tag: 'a' };
const B = { tag: 'b' };
const at = () => [queue.currentId.value, queue.position.value, queue.total.value];

describe('triage queue', () => {
    test('its key ignores the order of the filters and the empty ones', () => {
        expect(triageQueueKey({ b: 1, a: 'x', c: '', d: 0, e: undefined })).toBe(
            triageQueueKey({ a: 'x', b: 1 }),
        );
    });

    test('walks the search and loads the next page before the end of the loaded one', async () => {
        await queue.open(A, 1, null);
        expect(at()).toEqual([1, 1, 120]);
        expect(queue.upcoming(2)).toEqual([2, 3]);
        for (let i = 0; i < 43; i++) await queue.next();
        expect(requests).toHaveLength(1);
        for (let i = 0; i < 6; i++) await queue.next();
        await settle();
        expect(requests).toHaveLength(2);
        expect(at()).toEqual([50, 50, 120]);
        await queue.next();
        expect(at()).toEqual([51, 51, 120]);
        await queue.previous();
        expect(at()).toEqual([50, 50, 120]);
    });

    test('says when the queue is over, and at its start', async () => {
        library = [1, 2];
        await queue.open(A, 1, null);
        expect(await queue.previous()).toBe(false);
        expect(await queue.next()).toBe(true);
        expect(await queue.next()).toBe(false);
        expect(at()).toEqual([2, 2, 2]);
        expect(await queue.previous()).toBe(true);
    });

    test('an empty search is an empty queue', async () => {
        library = [];
        expect(queue.isEmpty.value).toBe(false);
        await queue.open(A, 1, null);
        expect(queue.isEmpty.value).toBe(true);
        expect(at()).toEqual([null, 0, 0]);
    });

    test('scenes that left the search do not make it skip others', async () => {
        await queue.open(A, 1, null);
        // 10 scenes leave the search: the ones after come 10 places earlier
        for (const id of range(1, 10)) queue.touch(id);
        library = range(11, 120);
        for (let i = 0; i < 50; i++) await queue.next();
        expect(queue.currentId.value).toBe(51);
    });

    test('skipped scenes are stepped over both ways, until kept again', async () => {
        await queue.open(A, 1, null);
        await queue.next();
        queue.skip(2);
        await queue.next();
        expect(queue.currentId.value).toBe(3);
        await queue.previous();
        expect(queue.currentId.value).toBe(1);
        queue.unskip(2);
        queue.goTo(2);
        expect(queue.currentId.value).toBe(2);
        queue.skip(3);
        expect(queue.upcoming(2)).toEqual([4, 5]);
    });

    test('opens in the middle, and loads the pages before when going back', async () => {
        await queue.open(A, 51, 53);
        expect(requests).toEqual([{ page: 2, tag: 'a' }]);
        expect(at()).toEqual([53, 53, 120]);
        await queue.previous();
        await queue.previous();
        await queue.previous();
        expect(at()).toEqual([50, 50, 120]);
    });

    test('a position past the end starts the queue over', async () => {
        library = range(1, 3);
        await queue.open(A, 80, null);
        expect(at()).toEqual([1, 1, 3]);
    });

    test('comes back where it was after another page', async () => {
        await queue.open(A, 1, null);
        await queue.next();
        mount();
        library = range(2, 120);
        requests.length = 0;
        await queue.open(A, 2, 2);
        expect(at()).toEqual([2, 2, 120]);
        expect(requests).toEqual([]);
        await queue.open(B, 1, null);
        expect(at()).toEqual([2, 1, 119]);
    });

    test('a failed load is shown and tried again by the next move', async () => {
        failing = true;
        await queue.open(A, 1, null);
        expect(queue.error.value).toBe('offline');
        expect(queue.loading.value).toBe(false);
        expect(queue.isEmpty.value).toBe(false);
        await settle();
        failing = false;
        await queue.next();
        expect(queue.error.value).toBe('');
    });

    test('tells the end until the next move', async () => {
        library = [1, 2, 3];
        await queue.open(A, 1, 3);
        expect(queue.atEnd.value).toBe(false);
        await queue.next();
        expect(queue.atEnd.value).toBe(true);
        // Undo of a trash on the last scene: still there
        queue.goTo(3);
        expect(queue.atEnd.value).toBe(true);
        await queue.previous();
        expect(queue.atEnd.value).toBe(false);
        await queue.next();
        await queue.next();
        expect(queue.atEnd.value).toBe(true);
        queue.goTo(1);
        expect(queue.atEnd.value).toBe(false);
    });

    test('starting over reads the queue again, without the scenes that left it', async () => {
        library = [1, 2, 3];
        await queue.open(A, 1, 3);
        await queue.next();
        library = [2, 3];
        await queue.restart(A);
        expect(at()).toEqual([2, 1, 2]);
        expect(queue.atEnd.value).toBe(false);
    });

    test('a move of the queue left meanwhile does not end the new one', async () => {
        await queue.open(A, 1, 45);
        const held = deferred<void>();
        gate = held.promise;
        for (let i = 0; i < 5; i++) void queue.next();
        // Last scene loaded: this move waits for the next page
        const move = queue.next();
        gate = null;
        await queue.open(B, 1, null);
        held.resolve();
        expect(await move).toBe(false);
        expect(queue.atEnd.value).toBe(false);
        expect(queue.currentId.value).toBe(1);
    });

    test('the answers of a queue left meanwhile are dropped', async () => {
        const held = deferred<void>();
        gate = held.promise;
        const first = queue.open(A, 1, null);
        await settle();
        gate = null;
        library = [7, 8];
        const second = queue.open(B, 1, null);
        await second;
        library = [1, 2, 3];
        held.resolve();
        await first;
        expect(at()).toEqual([7, 1, 2]);
        expect(queue.loading.value).toBe(false);
    });
});
