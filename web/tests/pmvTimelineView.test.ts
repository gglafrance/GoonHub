import { describe, expect, test } from 'bun:test';
import { edgeNear, timelineHit } from '../app/utils/pmvTimelineView';
import type { PmvCut, PmvRhythm } from '../app/types/pmv';

const cut = (id: string, start: number, end: number): PmvCut => ({
    id,
    scene_id: 1,
    src_in: 0,
    src_out: end - start,
    start,
    end,
});
const cuts = [cut('a', 0, 2), cut('b', 2, 2.2), cut('c', 2.2, 6)];
const rhythm: PmvRhythm = {
    bpm: 120,
    beats: [0, 0.5, 1],
    beats_per_bar: 4,
    downbeat: 0,
    edited: false,
    sections: [
        { id: 's1', start: 0, end: 3, kind: 'calm', energy: 0 },
        { id: 's2', start: 3, end: 6, kind: 'drop', energy: 1 },
    ],
};

describe('timeline hits', () => {
    test('the closest edge, never the start of the music', () => {
        expect(edgeNear(cuts, 0, 1)).toBe(0);
        expect(edgeNear(cuts, 2.05, 0.2)).toBe(1);
        expect(edgeNear(cuts, 2.18, 0.2)).toBe(2);
        expect(edgeNear(cuts, 4, 0.2)).toBe(0);
    });
    test('rows: sections, music, cuts', () => {
        const hit = (x: number, y: number) => timelineHit(x, y, 100, cuts, rhythm);
        expect(hit(302, 5)).toEqual({ kind: 'section-edge', index: 1 });
        expect(hit(250, 5)).toEqual({ kind: 'time' });
        expect(hit(200, 40)).toEqual({ kind: 'time' });
        expect(hit(100, 100)).toEqual({ kind: 'cut', index: 0 });
        expect(hit(201, 100)).toEqual({ kind: 'cut-edge', index: 1 });
    });
    test('the middle of a very short cut can still be clicked', () => {
        // b is 4 pixels wide
        expect(timelineHit(42, 100, 20, cuts, rhythm)).toEqual({ kind: 'cut', index: 1 });
        expect(timelineHit(40, 100, 20, cuts, rhythm)).toEqual({ kind: 'cut-edge', index: 1 });
    });
    test('without cuts, the row moves the position', () => {
        expect(timelineHit(50, 100, 20, [], rhythm)).toEqual({ kind: 'time' });
    });
});
