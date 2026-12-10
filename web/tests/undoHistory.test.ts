import { describe, expect, test } from 'bun:test';
import {
    canRedo,
    canUndo,
    createUndoHistory,
    pushUndo,
    redoStep,
    replaceUndoPresent,
    undoStep,
} from '../app/utils/undoHistory';

describe('undo history', () => {
    test('undo and redo walk the steps, a new edit drops the redo steps', () => {
        let h = createUndoHistory('a');
        expect(canUndo(h)).toBe(false);
        h = pushUndo(h, 'b', { now: 0 });
        h = pushUndo(h, 'c', { now: 10_000 });
        expect(h.past).toEqual(['a', 'b']);
        h = undoStep(h);
        expect(h.present).toBe('b');
        expect(canRedo(h)).toBe(true);
        h = undoStep(h);
        expect(h.present).toBe('a');
        expect(canUndo(h)).toBe(false);
        expect(undoStep(h)).toBe(h);
        h = redoStep(h);
        expect(h.present).toBe('b');
        h = pushUndo(h, 'd', { now: 20_000 });
        expect(canRedo(h)).toBe(false);
        expect(h.past).toEqual(['a', 'b']);
        expect(redoStep(h)).toBe(h);
    });

    test('the same value is not a step', () => {
        const value = { x: 1 };
        const h = createUndoHistory(value);
        expect(pushUndo(h, value)).toBe(h);
    });

    test('edits of one group close in time make one step', () => {
        let h = createUndoHistory('');
        h = pushUndo(h, 'h', { group: 'bio', now: 0 });
        h = pushUndo(h, 'he', { group: 'bio', now: 300 });
        h = pushUndo(h, 'hel', { group: 'bio', now: 900 });
        expect(h.past).toEqual(['']);
        expect(h.present).toBe('hel');
        // a pause starts a new step, so does another group
        h = pushUndo(h, 'hell', { group: 'bio', now: 3000 });
        h = pushUndo(h, 'hello', { group: 'name', now: 3100 });
        expect(h.past).toEqual(['', 'hel', 'hell']);
        // undo breaks the group
        h = undoStep(h);
        h = pushUndo(h, 'help', { group: 'bio', now: 3200 });
        expect(h.past).toEqual(['', 'hel', 'hell']);
        expect(h.present).toBe('help');
    });

    test('the number of steps is limited', () => {
        let h = createUndoHistory(0);
        for (let i = 1; i <= 5; i++) h = pushUndo(h, i, { limit: 3, now: i * 10_000 });
        expect(h.past).toEqual([2, 3, 4]);
    });

    test('replacing the present adds no step', () => {
        let h = pushUndo(createUndoHistory('a'), 'b');
        h = replaceUndoPresent(h, 'c');
        expect(h.past).toEqual(['a']);
        expect(undoStep(h).present).toBe('a');
    });
});
