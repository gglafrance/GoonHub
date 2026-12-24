import { describe, expect, test } from 'bun:test';
import {
    applyTaps,
    doubleTempo,
    halveTempo,
    moveSectionStart,
    regularBeats,
    removeSection,
    setDownbeat,
    setSectionKind,
    setTempo,
    shiftBeats,
    splitSection,
    tappedTempo,
    tempoOf,
} from '../app/utils/pmvRhythm';
import type { PmvRhythm } from '../app/types/pmv';

const rhythm = (): PmvRhythm => ({
    bpm: 120,
    beats: regularBeats(120, 0.25, 30),
    beats_per_bar: 4,
    downbeat: 1,
    edited: false,
    sections: [
        { id: 's1', start: 0, end: 10, kind: 'calm', energy: 0.2 },
        { id: 's2', start: 10, end: 20, kind: 'build', energy: 0.5 },
        { id: 's3', start: 20, end: 30, kind: 'drop', energy: 0.9 },
    ],
});
/** The sections must cover the music without a hole. */
const covers = (r: PmvRhythm) => {
    let at = 0;
    for (const s of r.sections) {
        expect(s.start).toBe(at);
        at = s.end;
    }
    expect(at).toBe(30);
};

describe('PMV rhythm', () => {
    test('a regular grid goes through its anchor', () => {
        const beats = regularBeats(100, 7.3, 30);
        expect(beats.some((b) => Math.abs(b - 7.3) < 0.002)).toBe(true);
        expect(beats[0]).toBeLessThan(0.6);
        expect(tempoOf(beats)).toBeCloseTo(100, 0);
    });

    test('a new tempo keeps the beat at the playhead', () => {
        const r = setTempo(rhythm(), 90, 30, 12);
        expect(r.bpm).toBe(90);
        expect(r.edited).toBe(true);
        expect(
            r.beats.some((b) => Math.abs(b - 12.25) < 0.002 || Math.abs(b - 11.75) < 0.002),
        ).toBe(true);
        expect(setTempo(rhythm(), 9999, 30).bpm).toBe(250);
    });

    test('half and double tempo, the bars keep their first beat', () => {
        const half = halveTempo(rhythm());
        expect(half.bpm).toBeCloseTo(60, 1);
        expect(half.beats[half.downbeat]).toBe(0.75);
        const twice = doubleTempo(rhythm());
        expect(twice.bpm).toBeCloseTo(240, 0);
        expect(twice.beats[twice.downbeat]).toBe(0.75);
    });

    test('shifting the grid fills the ends and keeps the bars', () => {
        for (const delta of [0.1, -0.1, 0.4, -0.3, 1.2]) {
            const r = shiftBeats(rhythm(), delta, 30);
            expect(r.beats[0]).toBeGreaterThanOrEqual(0);
            expect(r.beats[0]).toBeLessThan(0.5);
            expect(30 - (r.beats.at(-1) as number)).toBeLessThan(0.5);
            // The former first beat of a bar, moved, is still the first of a bar
            const i = r.beats.findIndex((b) => Math.abs(b - (4.75 + delta)) < 0.002);
            expect((i - r.downbeat) % 4).toBe(0);
        }
        expect(setDownbeat(rhythm(), 1.3).downbeat).toBe(2);
    });

    test('tapping gives the tempo despite irregular and missed taps', () => {
        const errors = [0.02, -0.015, 0.01, -0.02, 0.005, 0.015, -0.01, 0];
        const taps = [0, 1, 2, 3, 5, 6, 7, 8].map((k, i) => 4 + k * 0.5 + (errors[i] as number));
        const tap = tappedTempo(taps);
        expect(tap?.bpm).toBeGreaterThan(118.5);
        expect(tap?.bpm).toBeLessThan(121.5);
        const r = applyTaps(rhythm(), tap as { bpm: number; anchor: number }, 30);
        expect(Math.min(...r.beats.map((b) => Math.abs(b - 6)))).toBeLessThan(0.03);
        expect(tappedTempo([1, 2, 3])).toBeNull();
        expect(tappedTempo([1, 1, 1, 1])).toBeNull();
        expect(tappedTempo([0, 5, 10, 15])).toBeNull();
    });

    test('sections: split, remove, move, change', () => {
        const split = splitSection(rhythm(), 15);
        covers(split);
        expect(split.sections.map((s) => s.id)).toEqual(['s1', 's2', 's4', 's3']);
        const near = rhythm();
        expect(splitSection(near, 10.3)).toBe(near);
        const first = removeSection(rhythm(), 0);
        covers(first);
        expect(first.sections[0]?.kind).toBe('build');
        covers(removeSection(rhythm(), 2));
        const moved = moveSectionStart(rhythm(), 1, 100);
        covers(moved);
        expect(moved.sections[1]?.start).toBe(19);
        covers(moveSectionStart(rhythm(), 1, 4));
        expect(setSectionKind(rhythm(), 0, 'drop').sections[0]?.kind).toBe('drop');
    });
});
