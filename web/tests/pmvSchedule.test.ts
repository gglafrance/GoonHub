import { describe, expect, test } from 'bun:test';
import {
    PmvClock,
    correctionRate,
    cutKey,
    planSlots,
    prerollTarget,
    slotCount,
    type PmvPlanInput,
} from '../app/utils/pmvSchedule';
import type { PmvCut } from '../app/types/pmv';

const cuts: PmvCut[] = [1, 2, 3, 4, 2, 5].map((scene, i) => ({
    id: `c${i}`,
    scene_id: scene,
    src_in: 10,
    src_out: 11,
    start: i,
    end: i + 1,
}));
const holding = (i: number, converting = false) => ({
    key: cutKey(cuts[i] as PmvCut),
    scene: (cuts[i] as PmvCut).scene_id,
    converting,
});
const empty = { key: '', scene: 0, converting: false };
const plan = (over: Partial<PmvPlanInput>) =>
    planSlots({
        slots: [empty, empty, empty],
        shown: -1,
        cuts,
        index: 0,
        time: 0,
        needsConversion: () => false,
        maxConversions: 2,
        failed: () => false,
        ...over,
    }).map(({ slot, cut }) => [slot, cut.id]);

describe('PMV schedule', () => {
    test('loads the current cut then the next ones', () => {
        expect(plan({})).toEqual([
            [0, 'c0'],
            [1, 'c1'],
            [2, 'c2'],
        ]);
    });

    test('never touches the slot on screen, even when its cut is over', () => {
        expect(plan({ slots: [holding(0), holding(1), holding(2)], shown: 0, index: 1 })).toEqual(
            [],
        );
        expect(plan({ slots: [holding(0), holding(1), holding(2)], shown: 1, index: 1 })).toEqual([
            [0, 'c3'],
        ]);
    });

    test('prefers the slot already on the scene', () => {
        const slots = [holding(3), empty, holding(1), holding(2)];
        expect(plan({ slots, shown: 0, index: 3 })).toEqual([
            [2, 'c4'],
            [1, 'c5'],
        ]);
    });

    test('keeps the conversions under the limit', () => {
        const all = { needsConversion: () => true, slots: [empty, empty, empty, empty] };
        expect(plan({ ...all, maxConversions: 2 })).toEqual([
            [0, 'c0'],
            [1, 'c1'],
        ]);
        // One already running on screen counts
        expect(
            plan({ ...all, slots: [holding(0, true), empty, empty], shown: 0, maxConversions: 2 }),
        ).toEqual([[1, 'c1']]);
        // Direct cuts still load behind a cut that waits
        expect(
            plan({
                slots: [empty, empty, empty],
                needsConversion: (c) => c.id === 'c1',
                maxConversions: 0,
            }),
        ).toEqual([
            [0, 'c0'],
            [1, 'c2'],
        ]);
    });

    test('skips what failed and what is far away', () => {
        expect(plan({ failed: (c) => c.id === 'c0' })).toEqual([
            [0, 'c1'],
            [1, 'c2'],
            [2, 'c3'],
        ]);
        const far = cuts.map((c, i) =>
            i ? { ...c, start: 100 + i, end: 101 + i } : { ...c, end: 101 },
        );
        expect(plan({ cuts: far })).toEqual([[0, 'c0']]);
    });

    test('preroll, slots, speed correction', () => {
        expect(prerollTarget(cuts[0] as PmvCut)).toEqual({ at: 9.75, lead: 0.25 });
        expect(prerollTarget({ ...(cuts[0] as PmvCut), src_in: 0.1 }).at).toBe(0);
        expect(slotCount({ phone: true, maxStreams: 10, light: false })).toBe(3);
        expect(slotCount({ phone: false, maxStreams: 0, light: false })).toBe(5);
        expect(slotCount({ phone: false, maxStreams: 3, light: false })).toBe(2);
        expect(correctionRate(0.01)).toBe(1);
        expect(correctionRate(0.1)).toBeLessThan(1);
        expect(correctionRate(-5)).toBe(1.1);
    });

    test('the clock is smooth between coarse updates and follows jumps', () => {
        const clock = new PmvClock();
        clock.reset(10, 0);
        let last = 10;
        for (let ms = 16; ms < 3000; ms += 16) {
            // The element only updates its position every 100 ms
            const { time, jumped } = clock.tick(10 + Math.floor(ms / 100) / 10, ms, true);
            expect(jumped).toBe(false);
            expect(time).toBeGreaterThanOrEqual(last);
            expect(time - last).toBeLessThan(0.06);
            expect(Math.abs(time - (10 + ms / 1000))).toBeLessThan(0.11);
            last = time;
        }
        expect(clock.tick(40, 3016, true)).toEqual({ time: 40, jumped: true });
        expect(clock.tick(40, 3032, false)).toEqual({ time: 40, jumped: false });
    });
});
