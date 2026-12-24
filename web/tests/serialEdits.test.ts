import { describe, expect, test } from 'bun:test';
import { createSerialEdits } from '../app/utils/serialEdits';
import { deferred, settle } from './helpers/composable';

describe('serial edits', () => {
    test('an edit starts from the result of the one before, whatever is shown', async () => {
        const edit = createSerialEdits<number[]>();
        const first = deferred<void>();
        const seen: number[][] = [];
        const add = (n: number, wait?: Promise<void>) => async (value: number[]) => {
            seen.push(value);
            await wait;
            return [...value, n];
        };
        const one = edit(1, [0], add(1, first.promise));
        const two = edit(1, [0], add(2));
        await settle();
        expect(seen).toEqual([[0]]);
        first.resolve();
        await Promise.all([one, two]);
        expect(seen).toEqual([[0], [0, 1]]);
        // Nothing running: from what is shown
        await edit(1, [9], add(3));
        expect(seen.at(-1)).toEqual([9]);
    });

    test('keys do not wait for each other', async () => {
        const edit = createSerialEdits<number>();
        const never = new Promise<number>(() => {});
        void edit(1, 0, () => never);
        let done = false;
        await edit(2, 0, async (v) => {
            done = true;
            return v;
        });
        expect(done).toBe(true);
    });
});
