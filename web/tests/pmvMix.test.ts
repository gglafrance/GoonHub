import { describe, expect, test } from 'bun:test';
import {
    PMV_FLASH_GAP,
    PMV_FLASH_MAX,
    PMV_NO_EFFECT,
    effectState,
    flashTimes,
    mixAt,
    usesOriginalSound,
} from '../app/utils/pmvMix';
import type { PmvCut, PmvSection } from '../app/types/pmv';

const sections: PmvSection[] = [
    { id: 's1', start: 0, end: 10, kind: 'calm', energy: 0 },
    { id: 's2', start: 10, end: 20, kind: 'drop', energy: 1 },
    { id: 's3', start: 20, end: 30, kind: 'drop', energy: 1 },
];
const effects = { flash: true, zoom: true, fade: true, strength: 100 };
const beats = Array.from({ length: 60 }, (_, i) => i * 0.5);
const cut = (start: number): PmvCut => ({
    id: `${start}`,
    scene_id: 1,
    src_in: 0,
    src_out: 1,
    start,
    end: start + 1,
});

describe('PMV mix', () => {
    test('a section overrides its kind, which overrides the project, with a short ramp', () => {
        const mix = {
            music: 100,
            original: 0,
            sections: { drop: { music: 80, original: 40 }, s3: { music: 10, original: 100 } },
        };
        expect(mixAt(mix, sections, 5)).toEqual({ music: 1, original: 0 });
        expect(mixAt(mix, sections, 15)).toEqual({ music: 0.8, original: 0.4 });
        expect(mixAt(mix, sections, 25)).toEqual({ music: 0.1, original: 1 });
        expect(mixAt(mix, sections, 99)).toEqual({ music: 0.1, original: 1 });
        const ramp = mixAt(mix, sections, 10.125);
        expect(ramp.music).toBeCloseTo(0.9, 5);
        expect(ramp.original).toBeCloseTo(0.2, 5);
        expect(mixAt({ music: 50, original: 0 }, [], 3)).toEqual({ music: 0.5, original: 0 });
        expect(usesOriginalSound(mix, sections)).toBe(true);
        expect(usesOriginalSound({ music: 100, original: 0 }, sections)).toBe(false);
    });
});

describe('PMV effects', () => {
    test('flashes only on the strong parts, at most three per second', () => {
        const fast = Array.from({ length: 100 }, (_, i) => cut(i * 0.25));
        const flashes = flashTimes(fast, sections);
        expect(flashes[0]).toBe(10);
        flashes.slice(1).forEach((t, i) => {
            expect(t - (flashes[i] as number)).toBeGreaterThanOrEqual(PMV_FLASH_GAP);
        });
        for (let t = 0; t < 25; t += 0.01) {
            const s = effectState(effects, { beats, sections }, flashes, cut(0), t, false);
            expect(s.flash).toBeLessThanOrEqual(PMV_FLASH_MAX);
            expect(s.scale).toBeLessThanOrEqual(1.06);
        }
    });

    test('pulses on the beat, fades in the calm parts, nothing with reduced motion', () => {
        const on = (t: number, reduced = false, e = effects) =>
            effectState(e, { beats, sections }, [15], cut(t < 10 ? 5 : 15), t, reduced);
        expect(on(15).scale).toBeCloseTo(1.06, 5);
        expect(on(15.4).scale).toBeLessThan(1.005);
        expect(on(15).flash).toBeCloseTo(PMV_FLASH_MAX, 5);
        expect(on(15.2).flash).toBe(0);
        expect(on(5).fade).toBe(1);
        expect(on(5).scale).toBe(1);
        expect(on(5.2).fade).toBe(0);
        expect(on(15, true)).toEqual(PMV_NO_EFFECT);
        expect(on(15, false, { flash: false, zoom: false, fade: false, strength: 100 })).toEqual(
            PMV_NO_EFFECT,
        );
    });
});
