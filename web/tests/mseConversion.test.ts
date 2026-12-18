import { describe, expect, test } from 'bun:test';
import {
    MSE_KEEP_BEHIND_S,
    MSE_WAIT_AHEAD_S,
    evictionRange,
    positionCovered,
    rangeAt,
    streamEnd,
    toRanges,
} from '../app/utils/mseConversion';

const ranges = [
    { start: 0, end: 60 },
    { start: 1497.9, end: 1590 },
];

describe('MSE conversion buffer', () => {
    test('toRanges reads TimeRanges', () => {
        const tr = {
            length: 2,
            start: (i: number) => [0, 10][i]!,
            end: (i: number) => [5, 20][i]!,
        };
        expect(toRanges(tr)).toEqual([
            { start: 0, end: 5 },
            { start: 10, end: 20 },
        ]);
        expect(toRanges(null)).toEqual([]);
    });

    test('a position just before the start of a range is in it (first frame offset)', () => {
        expect(rangeAt(ranges, 1497.7)).toEqual(ranges[1]!);
        expect(rangeAt(ranges, 1497)).toBeNull();
        expect(rangeAt(ranges, 60)).toBeNull();
    });

    test('streamEnd is the end of the range holding the start of the stream', () => {
        expect(streamEnd(ranges, 1497.9)).toBe(1590);
        expect(streamEnd(ranges, 800)).toBe(800);
    });

    test('a seek inside the loaded data needs no new stream', () => {
        expect(positionCovered(ranges, 30, 2874, null)).toBe(true);
        expect(positionCovered(ranges, 1500, 2874, null)).toBe(true);
    });

    test('a seek at the very end of a range is not covered, unless it is the end of the scene', () => {
        expect(positionCovered(ranges, 59.5, 2874, null)).toBe(false);
        expect(positionCovered([{ start: 2800, end: 2874 }], 2873.5, 2874, null)).toBe(true);
    });

    test('a seek outside the loaded data needs a new stream', () => {
        expect(positionCovered(ranges, 200, 2874, null)).toBe(false);
        expect(positionCovered(ranges, 1497, 2874, null)).toBe(false);
    });

    test('a seek just ahead of the stream being loaded waits for it', () => {
        const stream = { start: 1497.9, end: 1590 };
        expect(positionCovered(ranges, 1590 + MSE_WAIT_AHEAD_S - 1, 2874, stream)).toBe(true);
        expect(positionCovered(ranges, 1590 + MSE_WAIT_AHEAD_S + 1, 2874, stream)).toBe(false);
        // before its start: the stream does not go there
        expect(positionCovered(ranges, 1490, 2874, stream)).toBe(false);
    });

    test('a full buffer drops what lies well behind the playhead first', () => {
        expect(evictionRange([{ start: 0, end: 120 }], 100)).toEqual({
            start: 0,
            end: 100 - MSE_KEEP_BEHIND_S,
        });
    });

    test('everything behind the playhead goes at once (gaps included)', () => {
        expect(evictionRange(ranges, 1500)).toEqual({ start: 0, end: 1500 - MSE_KEEP_BEHIND_S });
    });

    test('then a range away from the playhead', () => {
        expect(
            evictionRange(
                [
                    { start: 0, end: 60 },
                    { start: 1497.9, end: 1590 },
                ],
                5,
            ),
        ).toEqual({
            start: 1497.9,
            end: 1590,
        });
        expect(evictionRange([{ start: 0, end: 60 }], 5)).toBeNull();
        expect(evictionRange([], 5)).toBeNull();
    });
});
