import { describe, expect, test } from 'bun:test';
import {
    PMV_MIN_CUT,
    brokenCuts,
    cutIndexAt,
    deleteCut,
    formatPmvTime,
    moveBoundary,
    nextBeat,
    moveExcerpt,
    playableEdit,
    replaceExcerpt,
    setCutLocked,
    slipCut,
    snapToBeat,
    splitCut,
} from '../app/utils/pmvTimeline';
import type { PmvCut } from '../app/types/pmv';

const cuts: PmvCut[] = [
    { id: 'a', scene_id: 1, src_in: 10, src_out: 12, start: 0, end: 2 },
    { id: 'b', scene_id: 2, marker_id: 7, src_in: 50, src_out: 51, start: 2, end: 3, locked: true },
    { id: 'c', scene_id: 3, src_in: 0, src_out: 4, start: 3, end: 7 },
    { id: 'd', scene_id: 4, src_in: 95, src_out: 98, start: 7, end: 10 },
];
const scenes = Object.fromEntries([1, 2, 3, 4].map((id) => [id, { duration: 100 }]));

/** What every edit must respect: no hole, sources as long as their place and in their scene. */
function check(edit: PmvCut[], end = 10) {
    let at = 0;
    for (const c of edit) {
        expect(c.start).toBeCloseTo(at, 3);
        expect(c.end - c.start).toBeGreaterThanOrEqual(PMV_MIN_CUT - 1e-6);
        expect(c.src_out - c.src_in).toBeCloseTo(c.end - c.start, 3);
        expect(c.src_in).toBeGreaterThanOrEqual(0);
        expect(c.src_out).toBeLessThanOrEqual(100);
        at = c.end;
    }
    expect(at).toBe(end);
    expect(new Set(edit.map((c) => c.id)).size).toBe(edit.length);
}

describe('beats around a time', () => {
    test('the beat before and after, not the one it is on', () => {
        const beats = [0, 0.5, 1, 1.5];
        expect(nextBeat(0.5, beats, 1)).toBe(1);
        expect(nextBeat(0.5, beats, -1)).toBe(0);
        expect(nextBeat(0.7, beats, -1)).toBe(0.5);
        expect(nextBeat(1.5, beats, 1)).toBe(1.5);
    });
});

describe('PMV timeline', () => {
    test('finds the cut playing at a time', () => {
        expect([-1, 0, 1.99, 2, 6.9, 7, 50].map((t) => cutIndexAt(cuts, t))).toEqual([
            0, 0, 0, 1, 2, 3, 3,
        ]);
    });

    test('slips the source inside its scene, without moving the cut', () => {
        expect(slipCut(cuts, 0, 1.5, scenes)[0]).toMatchObject({
            src_in: 11.5,
            src_out: 13.5,
            start: 0,
        });
        expect(slipCut(cuts, 0, -50, scenes)[0]?.src_in).toBe(0);
        const last = slipCut(cuts, 3, 50, scenes);
        expect(last[3]?.src_out).toBe(100);
        check(last);
    });

    test('replaces an excerpt and keeps the place, the id and the lock', () => {
        const out = replaceExcerpt(cuts, 1, { scene_id: 4, src_in: 99.9 }, scenes);
        expect(out[1]).toMatchObject({
            id: 'b',
            scene_id: 4,
            src_in: 99,
            src_out: 100,
            locked: true,
        });
        expect(out[1]?.marker_id).toBeUndefined();
        check(out);
        expect(cuts[1]?.scene_id).toBe(2);
    });

    test('moves a boundary: the image of the second cut does not jump', () => {
        const later = moveBoundary(cuts, 2, 4, scenes);
        expect(later[1]).toMatchObject({ end: 4, src_in: 50, src_out: 52 });
        expect(later[2]).toMatchObject({ start: 4, src_in: 1, src_out: 4 });
        check(later);
        const far = moveBoundary(cuts, 2, 50, scenes);
        expect((far[2] as PmvCut).end - (far[2] as PmvCut).start).toBeCloseTo(PMV_MIN_CUT, 3);
        check(far);
        check(moveBoundary(cuts, 2, 0, scenes));
        // Earlier than the beginning of the scene: it starts at 0
        expect(moveBoundary(cuts, 2, 2.5, scenes)[2]?.src_in).toBe(0);
        expect(moveBoundary(cuts, 0, 1, scenes)).toBe(cuts);
    });

    test('deletes a cut: a neighbour takes its place', () => {
        const middle = deleteCut(cuts, 1, scenes);
        expect(middle.map((c) => c.id)).toEqual(['a', 'c', 'd']);
        expect(middle[0]).toMatchObject({ end: 3, src_in: 10, src_out: 13 });
        check(middle);
        const first = deleteCut(cuts, 0, scenes);
        expect(first[0]).toMatchObject({ id: 'b', start: 0, end: 3 });
        check(first);
        const only = [cuts[0] as PmvCut];
        expect(deleteCut(only, 0, scenes)).toBe(only);
    });

    test('splits a cut where the image goes on', () => {
        const out = splitCut(cuts, 5);
        check(out);
        expect(out).toHaveLength(5);
        expect(out[3]).toMatchObject({ scene_id: 3, src_in: 2, start: 5, locked: false });
        expect(splitCut(cuts, 3.05)).toBe(cuts);
    });

    test('moves an excerpt: the places stay on the beat, the lock follows', () => {
        const out = moveExcerpt(cuts, 1, 3, scenes);
        check(out);
        expect(out.map((c) => c.scene_id)).toEqual([1, 3, 4, 2]);
        expect(out.map((c) => c.start)).toEqual([0, 2, 3, 7]);
        expect(out[3]).toMatchObject({ id: 'b', locked: true, src_in: 50, src_out: 53 });
        expect(moveExcerpt(cuts, 1, 1, scenes)).toBe(cuts);
    });

    test('a broken cut borrows an excerpt of the same PMV', () => {
        const left = { 1: { duration: 100 }, 3: { duration: 100 }, 4: { duration: 100 } };
        expect(brokenCuts(cuts, left)).toEqual([1]);
        const out = playableEdit(cuts, left);
        check(out);
        // Not one of its neighbours (1 and 3)
        expect(out[1]?.scene_id).toBe(4);
        expect(playableEdit(cuts, scenes)).toBe(cuts);
        expect(playableEdit(cuts, {})).toEqual([]);
        const one = playableEdit(cuts, { 1: { duration: 100 } });
        check(one);
        expect(one.every((c) => c.scene_id === 1)).toBe(true);
    });

    test('snaps to the closest beat within reach, locks, writes times', () => {
        const beats = [0.5, 1, 1.5, 2];
        expect([0, 0.8, 1.7, 9].map((t) => snapToBeat(t, beats))).toEqual([0.5, 1, 1.5, 2]);
        expect(snapToBeat(9, beats, 1)).toBe(9);
        expect(snapToBeat(3, [])).toBe(3);
        expect(setCutLocked(cuts, 0, true)[0]?.locked).toBe(true);
        expect([formatPmvTime(75.94), formatPmvTime(59.96, true), formatPmvTime(-1)]).toEqual([
            '1:15',
            '0:59.9',
            '0:00',
        ]);
    });
});
