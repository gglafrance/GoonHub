// Corrections of the rhythm of a PMV music (docs/PMV.md): tempo, beat grid, bars, sections.
// Pure functions, tested in web/tests/pmvRhythm.test.ts. The server checks what is saved.
import type { PmvRhythm, PmvSection, PmvSectionKind } from '~/types/pmv';

export const PMV_MIN_BPM = 40;
export const PMV_MAX_BPM = 250;
/** Shortest section, seconds. */
export const PMV_MIN_SECTION = 1;

const round3 = (v: number) => Math.round(v * 1000) / 1000;
const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));

/** Beats at a constant tempo over the whole music, one of them at anchor. */
export function regularBeats(bpm: number, anchor: number, duration: number): number[] {
    const period = 60 / clamp(bpm, PMV_MIN_BPM, PMV_MAX_BPM);
    const first = ((anchor % period) + period) % period;
    const out: number[] = [];
    for (let k = 0; first + k * period <= duration; k++) out.push(round3(first + k * period));
    return out;
}

/** The tempo of a list of beats, from their median interval (0 when unknown). */
export function tempoOf(beats: number[]): number {
    const gaps = beats.slice(1).map((b, i) => b - (beats[i] as number));
    if (!gaps.length) return 0;
    gaps.sort((a, b) => a - b);
    const median = gaps[gaps.length >> 1] as number;
    return median > 0 ? Math.round((60 / median) * 100) / 100 : 0;
}

/** Index of the beat closest to t. */
function nearest(beats: number[], t: number): number {
    let best = 0;
    beats.forEach((b, i) => {
        if (Math.abs(b - t) < Math.abs((beats[best] as number) - t)) best = i;
    });
    return best;
}

const mod = (a: number, n: number) => ((a % n) + n) % n;

/** Keeps the bars where they were: the new beat closest to the former first beat of a bar. */
function rebar(r: PmvRhythm, beats: number[]): number {
    const from = r.beats[r.downbeat];
    return from === undefined || !beats.length ? 0 : mod(nearest(beats, from), r.beats_per_bar);
}

/** A constant tempo over the whole music, on the current grid around `at`. */
export function setTempo(r: PmvRhythm, bpm: number, duration: number, at = 0): PmvRhythm {
    const tempo = clamp(bpm, PMV_MIN_BPM, PMV_MAX_BPM);
    const anchor = r.beats[nearest(r.beats, at)] ?? 0;
    const beats = regularBeats(tempo, anchor, duration);
    return {
        ...r,
        bpm: Math.round(tempo * 100) / 100,
        beats,
        downbeat: rebar(r, beats),
        edited: true,
    };
}

/** One beat between every two (a tempo found at half its speed). Follows tempo changes. */
export function doubleTempo(r: PmvRhythm): PmvRhythm {
    const beats = r.beats.flatMap((b, i) => {
        const next = r.beats[i + 1];
        return next === undefined ? [b] : [b, round3((b + next) / 2)];
    });
    return { ...r, bpm: tempoOf(beats), beats, downbeat: rebar(r, beats), edited: true };
}

/** Every other beat (a tempo found at twice its speed), the first beats of the bars kept. */
export function halveTempo(r: PmvRhythm): PmvRhythm {
    const beats = r.beats.filter((_, i) => (i - r.downbeat) % 2 === 0);
    if (beats.length < 2) return r;
    return { ...r, bpm: tempoOf(beats), beats, downbeat: rebar(r, beats), edited: true };
}

/** Moves the whole grid by delta seconds, with the beats that enter or leave the music. */
export function shiftBeats(r: PmvRhythm, delta: number, duration: number): PmvRhythm {
    const n = r.beats.length;
    if (n < 2 || !delta) return r;
    const moved = r.beats.map((b) => b + delta);
    const firstGap = (moved[1] as number) - (moved[0] as number);
    const lastGap = (moved[n - 1] as number) - (moved[n - 2] as number);
    let added = 0;
    while ((moved[0] as number) - firstGap >= 0) {
        moved.unshift((moved[0] as number) - firstGap);
        added++;
    }
    while ((moved[moved.length - 1] as number) + lastGap <= duration)
        moved.push((moved[moved.length - 1] as number) + lastGap);
    const dropped = moved.filter((b) => b < 0).length;
    const beats = moved.filter((b) => b >= 0 && b <= duration).map(round3);
    return {
        ...r,
        beats,
        downbeat: mod(r.downbeat + added - dropped, r.beats_per_bar),
        edited: true,
    };
}

/** Makes the beat closest to t the first of a bar. */
export function setDownbeat(r: PmvRhythm, t: number): PmvRhythm {
    return { ...r, downbeat: mod(nearest(r.beats, t), r.beats_per_bar), edited: true };
}

/**
 * The tempo tapped by the user, from the positions of their taps in the music: a line fitted
 * through them (their irregularity averages out). Null with fewer than 4 taps or a rhythm
 * without sense.
 */
export function tappedTempo(taps: number[]): { bpm: number; anchor: number } | null {
    const n = taps.length;
    if (n < 4) return null;
    const mean = (values: number[]) => values.reduce((a, b) => a + b, 0) / values.length;
    const first = taps[0] as number;
    const rough = tempoOf(taps);
    if (!rough) return null;
    // A missed tap counts for the beats it skipped
    const index = taps.map((t) => Math.round(((t - first) * rough) / 60));
    const mi = mean(index);
    const mt = mean(taps);
    let num = 0;
    let den = 0;
    taps.forEach((t, k) => {
        const di = (index[k] as number) - mi;
        num += di * (t - mt);
        den += di * di;
    });
    const period = den > 0 ? num / den : 0;
    if (!(period > 0)) return null;
    const bpm = 60 / period;
    if (bpm < PMV_MIN_BPM || bpm > PMV_MAX_BPM) return null;
    return { bpm: Math.round(bpm * 100) / 100, anchor: mt - mi * period };
}

/** The grid of a tapped tempo. */
export function applyTaps(
    r: PmvRhythm,
    tap: { bpm: number; anchor: number },
    duration: number,
): PmvRhythm {
    const beats = regularBeats(tap.bpm, tap.anchor, duration);
    return { ...r, bpm: tap.bpm, beats, downbeat: rebar(r, beats), edited: true };
}

export function sectionIndexAt(sections: PmvSection[], t: number): number {
    const i = sections.findIndex((s) => t < s.end);
    return i < 0 ? sections.length - 1 : i;
}

const withSections = (r: PmvRhythm, sections: PmvSection[]): PmvRhythm => ({
    ...r,
    sections,
    edited: true,
});

export function setSectionKind(r: PmvRhythm, i: number, kind: PmvSectionKind): PmvRhythm {
    return withSections(
        r,
        r.sections.map((s, k) => (k === i ? { ...s, kind } : s)),
    );
}

/** Cuts the section at t in two. */
export function splitSection(r: PmvRhythm, t: number): PmvRhythm {
    const i = sectionIndexAt(r.sections, t);
    const s = r.sections[i];
    const at = round3(t);
    if (!s || at - s.start < PMV_MIN_SECTION || s.end - at < PMV_MIN_SECTION) return r;
    const taken = new Set(r.sections.map((x) => x.id));
    let n = r.sections.length + 1;
    while (taken.has(`s${n}`)) n++;
    return withSections(r, [
        ...r.sections.slice(0, i),
        { ...s, end: at },
        { ...s, id: `s${n}`, start: at },
        ...r.sections.slice(i + 1),
    ]);
}

/** Removes section i: the previous one goes on (the next one starts earlier for the first). */
export function removeSection(r: PmvRhythm, i: number): PmvRhythm {
    const s = r.sections[i];
    if (!s || r.sections.length < 2) return r;
    const heir = i > 0 ? i - 1 : 1;
    const grown = r.sections.map((x, k) => {
        if (k !== heir) return x;
        return i > 0 ? { ...x, end: s.end } : { ...x, start: s.start };
    });
    return withSections(
        r,
        grown.filter((_, k) => k !== i),
    );
}

/** Moves the start of section i (i > 0), both sections staying long enough. */
export function moveSectionStart(r: PmvRhythm, i: number, t: number): PmvRhythm {
    const before = r.sections[i - 1];
    const s = r.sections[i];
    if (!before || !s) return r;
    const at = round3(clamp(t, before.start + PMV_MIN_SECTION, s.end - PMV_MIN_SECTION));
    if (at <= before.start || at >= s.end) return r;
    return withSections(
        r,
        r.sections.map((x, k) =>
            k === i - 1 ? { ...x, end: at } : k === i ? { ...x, start: at } : x,
        ),
    );
}
