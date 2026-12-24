import { describe, expect, test } from 'bun:test';
import { buildReplayHeatmapPaths, createWatchedRangeTracker } from '../app/utils/replayHeatmap';

describe('watched ranges', () => {
    const play = (tracker: ReturnType<typeof createWatchedRangeTracker>, ...times: number[]) => {
        for (const time of times) tracker.advance(time);
    };

    test('a seek is not counted as watched', () => {
        const tracker = createWatchedRangeTracker();
        play(tracker, 0, 1, 2, 60, 61);
        expect(tracker.take()).toEqual([
            [0, 2],
            [60, 61],
        ]);
    });

    test('going back gives a second range over the same part', () => {
        const tracker = createWatchedRangeTracker();
        play(tracker, 10, 12, 10, 11);
        expect(tracker.take()).toEqual([
            [10, 12],
            [10, 11],
        ]);
    });

    test('the chunks sent while playing meet and never overlap', () => {
        const tracker = createWatchedRangeTracker();
        play(tracker, 0, 1.234, 2.345);
        const first = tracker.take();
        expect(tracker.take()).toEqual([]);
        play(tracker, 3.456);
        expect(first).toEqual([[0, 2.35]]);
        expect(tracker.take()).toEqual([[2.35, 3.46]]);
    });

    test('a fast playback makes bigger steps', () => {
        const slow = createWatchedRangeTracker();
        play(slow, 0, 6);
        expect(slow.take()).toEqual([]);
        const fast = createWatchedRangeTracker();
        fast.advance(0, 2);
        fast.advance(6, 2);
        expect(fast.take()).toEqual([[0, 6]]);
    });

    test('a pause ends the range, another scene forgets everything', () => {
        const tracker = createWatchedRangeTracker();
        play(tracker, 0, 1);
        tracker.close();
        play(tracker, 2, 3, Number.NaN, -1);
        expect(tracker.take()).toEqual([
            [0, 1],
            [2, 3],
        ]);
        play(tracker, 4);
        tracker.reset();
        expect(tracker.take()).toEqual([]);
    });
});

describe('most replayed curve', () => {
    test('nothing to draw without a view', () => {
        expect(buildReplayHeatmapPaths([])).toBeNull();
        expect(buildReplayHeatmapPaths([0, 0])).toBeNull();
    });

    test('stays in its box, the most watched part at the top', () => {
        const paths = buildReplayHeatmapPaths([0, 0, 50, 0, 0, 1], 600, 100)!;
        const points = [...paths.line.matchAll(/(-?[\d.]+),(-?[\d.]+)/g)].map((m) => ({
            x: Number(m[1]),
            y: Number(m[2]),
        }));
        for (const { x, y } of points) {
            expect(x).toBeGreaterThanOrEqual(0);
            expect(x).toBeLessThanOrEqual(600);
            expect(y).toBeGreaterThanOrEqual(0);
            expect(y).toBeLessThanOrEqual(100);
        }
        expect(Math.min(...points.map((p) => p.y))).toBe(8);
        expect(points).toContainEqual({ x: 250, y: 8 });
        expect(paths.area.startsWith('M0,100')).toBe(true);
        expect(paths.area.endsWith('L600,100Z')).toBe(true);
    });
});
