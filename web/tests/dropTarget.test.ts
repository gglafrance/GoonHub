import { describe, expect, test } from 'bun:test';
import { autoScrollSpeed, insertionIndex, reorderTarget } from '../app/utils/dropTarget';

const row = (top: number, height = 100, left = 0, width = 300) => ({
    top,
    bottom: top + height,
    left,
    right: left + width,
});

describe('insertionIndex', () => {
    const column = [row(0), row(110), row(220)];

    test('vertical lists: before the first item whose middle is below the pointer', () => {
        expect(insertionIndex(column, 10, 10, 'vertical')).toBe(0);
        expect(insertionIndex(column, 10, 60, 'vertical')).toBe(1);
        expect(insertionIndex(column, 10, 200, 'vertical')).toBe(2);
        expect(insertionIndex(column, 10, 500, 'vertical')).toBe(3);
        expect(insertionIndex([], 10, 10, 'vertical')).toBe(0);
    });

    test('horizontal lists use the middle of each item and wrap rows', () => {
        const tabs = [row(0, 30, 0, 80), row(0, 30, 90, 80), row(40, 30, 0, 80)];
        expect(insertionIndex(tabs, 10, 10, 'horizontal')).toBe(0);
        expect(insertionIndex(tabs, 60, 10, 'horizontal')).toBe(1);
        expect(insertionIndex(tabs, 160, 10, 'horizontal')).toBe(2);
        expect(insertionIndex(tabs, 100, 50, 'horizontal')).toBe(3);
    });
});

describe('reorderTarget', () => {
    test('accounts for the removal of the item from its own list', () => {
        expect(reorderTarget(0, 3)).toBe(2);
        expect(reorderTarget(3, 0)).toBe(0);
        expect(reorderTarget(1, 1)).toBeNull();
        expect(reorderTarget(1, 2)).toBeNull();
    });
});

describe('autoScrollSpeed', () => {
    test('scrolls faster closer to the edges', () => {
        expect(autoScrollSpeed(300, 0, 800)).toBe(0);
        expect(autoScrollSpeed(30, 0, 800)).toBeLessThan(0);
        expect(autoScrollSpeed(0, 0, 800)).toBe(-18);
        expect(autoScrollSpeed(790, 0, 800)).toBeGreaterThan(0);
        expect(autoScrollSpeed(100, 80, 800)).toBeLessThan(0);
    });
});
