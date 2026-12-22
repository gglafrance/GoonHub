import { describe, expect, test } from 'bun:test';
import { createSlotQueue } from '../app/utils/slotQueue';

describe('createSlotQueue', () => {
    test('a few at a time, in order', () => {
        const queue = createSlotQueue(2);
        const started: number[] = [];
        const slots = [0, 1, 2, 3, 4].map((i) => queue.acquire(() => started.push(i)));
        expect(started).toEqual([0, 1]);
        slots[1]!.release();
        slots[1]!.release();
        expect(started).toEqual([0, 1, 2]);
        // gone before its turn (the page was left)
        slots[3]!.release();
        slots[0]!.release();
        expect(started).toEqual([0, 1, 2, 4]);
        slots[2]!.release();
        slots[4]!.release();
        queue.acquire(() => started.push(5));
        queue.acquire(() => started.push(6));
        queue.acquire(() => started.push(7));
        expect(started).toEqual([0, 1, 2, 4, 5, 6]);
    });
});
