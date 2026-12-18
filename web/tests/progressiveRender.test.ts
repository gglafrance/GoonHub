import { describe, expect, test } from 'bun:test';
import { groupOffset, groupRenderLimits } from '../app/utils/progressiveRender';

describe('groupRenderLimits', () => {
    test('renders the groups in order up to the limit', () => {
        expect(groupRenderLimits([10, 10, 10], 15)).toEqual([10, 5, null]);
        expect(groupRenderLimits([10, 10, 10], 10)).toEqual([10, null, null]);
        expect(groupRenderLimits([10, 10, 10], 0)).toEqual([null, null, null]);
    });

    test('a limit covering the list renders every group in full', () => {
        expect(groupRenderLimits([3, 0, 2], 5)).toEqual([3, 0, 2]);
        expect(groupRenderLimits([3, 0, 2], 100)).toEqual([3, 0, 2]);
        expect(groupRenderLimits([], 10)).toEqual([]);
    });

    test('an empty group is rendered once the list reaches it', () => {
        expect(groupRenderLimits([3, 0, 2], 4)).toEqual([3, 0, 1]);
        expect(groupRenderLimits([3, 0, 2], 3)).toEqual([3, null, null]);
    });
});

describe('groupOffset', () => {
    test('counts the items before a group', () => {
        expect(groupOffset([4, 5, 6], 0)).toBe(0);
        expect(groupOffset([4, 5, 6], 2)).toBe(9);
        expect(groupOffset([4, 5, 6], 9)).toBe(15);
    });
});
