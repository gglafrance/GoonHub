// Sound and effects of a PMV at a given time (docs/PMV.md). Pure functions, tested in
// web/tests/pmvMix.test.ts.
import type { PmvCut, PmvMixLevel, PmvRhythm, PmvSection, PmvSettings } from '~/types/pmv';

/** Seconds of the ramp between the volumes of two sections. */
const RAMP = 0.25;
/** Flashes are never closer than this (at most 3 per second: photosensitive epilepsy). */
export const PMV_FLASH_GAP = 0.34;
/** Strongest opacity of a flash. */
export const PMV_FLASH_MAX = 0.35;
const FLASH_LENGTH = 0.14;
const FADE_LENGTH = 0.12;
const ZOOM_MAX = 0.06;

/** The level of a section: its own, the one of its kind, or the one of the project. */
export function sectionLevel(
    mix: PmvSettings['mix'],
    section: PmvSection | undefined,
): PmvMixLevel {
    const own = section && (mix.sections?.[section.id] ?? mix.sections?.[section.kind]);
    return own ?? { music: mix.music, original: mix.original };
}

/** Volumes (0 to 1) at t, with a short ramp at the start of a section. */
export function mixAt(
    mix: PmvSettings['mix'],
    sections: PmvSection[],
    t: number,
): { music: number; original: number } {
    let i = sections.findIndex((s) => t < s.end);
    if (i < 0) i = sections.length - 1;
    const now = sectionLevel(mix, sections[i]);
    const start = sections[i]?.start ?? 0;
    const k = i > 0 ? Math.min(1, Math.max(0, (t - start) / RAMP)) : 1;
    const before = k < 1 ? sectionLevel(mix, sections[i - 1]) : now;
    const blend = (a: number, b: number) => Math.min(1, Math.max(0, (a + (b - a) * k) / 100));
    return {
        music: blend(before.music, now.music),
        original: blend(before.original, now.original),
    };
}

/** Whether some section plays the original sound. */
export function usesOriginalSound(mix: PmvSettings['mix'], sections: PmvSection[]): boolean {
    return sections.some((s) => sectionLevel(mix, s).original > 0) || mix.original > 0;
}

export interface PmvEffectState {
    /** Scale of the picture */
    scale: number;
    /** Opacity of the white layer */
    flash: number;
    /** Opacity of the black layer */
    fade: number;
}

export const PMV_NO_EFFECT: PmvEffectState = { scale: 1, flash: 0, fade: 0 };

/** Start times of the cuts that flash: those of the strong parts, spaced enough. */
export function flashTimes(cuts: PmvCut[], sections: PmvSection[]): number[] {
    const out: number[] = [];
    for (const c of cuts) {
        const section = sections.find((s) => c.start < s.end - 0.05);
        const last = out[out.length - 1];
        if (section?.kind !== 'drop' || (last !== undefined && c.start - last < PMV_FLASH_GAP))
            continue;
        out.push(c.start);
    }
    return out;
}

function lastBefore(times: number[], t: number): number | null {
    let lo = 0;
    let hi = times.length;
    while (lo < hi) {
        const mid = (lo + hi) >> 1;
        if ((times[mid] as number) <= t) lo = mid + 1;
        else hi = mid;
    }
    return lo ? (times[lo - 1] as number) : null;
}

/**
 * The effects at t: a pulse of the picture on every beat, a flash on the cuts of the strong
 * parts, a short fade in on the cuts of the calm ones. Nothing with reduced motion.
 */
export function effectState(
    effects: PmvSettings['effects'],
    rhythm: Pick<PmvRhythm, 'beats' | 'sections'>,
    flashes: number[],
    cut: PmvCut | undefined,
    t: number,
    reducedMotion: boolean,
): PmvEffectState {
    if (reducedMotion || !cut) return PMV_NO_EFFECT;
    const strength = Math.min(1, Math.max(0, effects.strength / 100));
    const kind = rhythm.sections.find((s) => t < s.end)?.kind ?? 'build';
    const state = { ...PMV_NO_EFFECT };
    if (effects.zoom && kind !== 'calm') {
        const beat = lastBefore(rhythm.beats, t);
        if (beat !== null) {
            const pulse = Math.exp(-(t - beat) * 9) * (kind === 'drop' ? 1 : 0.5);
            state.scale = 1 + ZOOM_MAX * strength * pulse;
        }
    }
    if (effects.flash) {
        const at = lastBefore(flashes, t);
        const age = at === null ? FLASH_LENGTH : t - at;
        state.flash = PMV_FLASH_MAX * strength * Math.max(0, 1 - age / FLASH_LENGTH);
    }
    if (effects.fade && kind === 'calm') {
        state.fade = strength * Math.max(0, 1 - Math.max(0, t - cut.start) / FADE_LENGTH);
    }
    return state;
}
