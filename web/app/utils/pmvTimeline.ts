// The edit of a PMV on the client (docs/PMV.md): a list of cuts covering the music without a
// hole. Every change returns a new list (undo/redo keeps references). Pure functions, tested
// in web/tests/pmvTimeline.test.ts.
import type { PmvCut, PmvMoment, PmvScene } from '~/types/pmv';

/** Shortest cut the editor makes, seconds (the server accepts 0.1). */
export const PMV_MIN_CUT = 0.15;

const round3 = (v: number) => Math.round(v * 1000) / 1000;

/** Index of the cut playing at t: the last one started (0 before the first). */
export function cutIndexAt(cuts: PmvCut[], t: number): number {
    let lo = 0;
    let hi = cuts.length - 1;
    while (lo < hi) {
        const mid = (lo + hi + 1) >> 1;
        if ((cuts[mid] as PmvCut).start <= t) lo = mid;
        else hi = mid - 1;
    }
    return lo;
}

export function newCutId(cuts: PmvCut[]): string {
    const taken = new Set(cuts.map((c) => c.id));
    for (;;) {
        const id = `n${Math.random().toString(36).slice(2, 10)}`;
        if (!taken.has(id)) return id;
    }
}

/** What a cut shows, without its place. */
type Excerpt = Pick<PmvCut, 'scene_id' | 'marker_id' | 'label' | 'src_in' | 'fit'>;

/** The excerpt in a place of the timeline, kept inside its scene (duration 0: unknown). */
function placed(cut: PmvCut, excerpt: Excerpt, sceneDuration: number): PmvCut {
    const length = cut.end - cut.start;
    const last = sceneDuration > 0 ? Math.max(0, sceneDuration - length) : Infinity;
    const src_in = round3(Math.min(Math.max(0, excerpt.src_in), last));
    return {
        id: cut.id,
        locked: cut.locked,
        start: cut.start,
        end: cut.end,
        scene_id: excerpt.scene_id,
        marker_id: excerpt.marker_id,
        label: excerpt.label,
        fit: excerpt.fit,
        src_in,
        src_out: round3(src_in + length),
    };
}

type Durations = Record<number, Pick<PmvScene, 'duration'>>;
const durationOf = (scenes: Durations, id: number) => scenes[id]?.duration ?? 0;

const replaceAt = (cuts: PmvCut[], i: number, cut: PmvCut) =>
    cuts.map((c, k) => (k === i ? cut : c));

/** Puts another excerpt in cut i. */
export function replaceExcerpt(
    cuts: PmvCut[],
    i: number,
    excerpt: Excerpt,
    scenes: Durations,
): PmvCut[] {
    const cut = cuts[i];
    return cut
        ? replaceAt(cuts, i, placed(cut, excerpt, durationOf(scenes, excerpt.scene_id)))
        : cuts;
}

/** The start of a chosen passage as an excerpt. */
export function momentExcerpt(moment: PmvMoment): Excerpt {
    return {
        scene_id: moment.scene_id,
        marker_id: moment.marker_id,
        label: moment.label,
        src_in: moment.start,
    };
}

/** Moves the in-point of cut i by delta seconds; the cut keeps its place and length. */
export function slipCut(cuts: PmvCut[], i: number, delta: number, scenes: Durations): PmvCut[] {
    const cut = cuts[i];
    if (!cut) return cuts;
    return replaceExcerpt(cuts, i, { ...cut, src_in: cut.src_in + delta }, scenes);
}

export function setCutLocked(cuts: PmvCut[], i: number, locked: boolean): PmvCut[] {
    const cut = cuts[i];
    return cut ? replaceAt(cuts, i, { ...cut, locked }) : cuts;
}

export function setCutFit(cuts: PmvCut[], i: number, fit: PmvCut['fit']): PmvCut[] {
    const cut = cuts[i];
    return cut ? replaceAt(cuts, i, { ...cut, fit }) : cuts;
}

/** The closest beat to t, or t itself without a beat nearer than reach. */
export function snapToBeat(t: number, beats: number[], reach = Infinity): number {
    let lo = 0;
    let hi = beats.length;
    while (lo < hi) {
        const mid = (lo + hi) >> 1;
        if ((beats[mid] as number) < t) lo = mid + 1;
        else hi = mid;
    }
    let best = t;
    let gap = reach;
    for (const b of [beats[lo - 1], beats[lo]]) {
        if (b !== undefined && Math.abs(b - t) <= gap) {
            gap = Math.abs(b - t);
            best = b;
        }
    }
    return best;
}

/** The beat before (-1) or after (1) t, or t itself at the ends. */
export function nextBeat(t: number, beats: number[], direction: -1 | 1): number {
    if (direction > 0) return beats.find((b) => b > t + 0.02) ?? t;
    return beats.findLast((b) => b < t - 0.02) ?? t;
}

/**
 * Moves the boundary between cuts i-1 and i to t (kept so that both stay long enough). The
 * first keeps its in-point; the second keeps showing the same image at the same time.
 */
export function moveBoundary(cuts: PmvCut[], i: number, t: number, scenes: Durations): PmvCut[] {
    const left = cuts[i - 1];
    const right = cuts[i];
    if (!left || !right) return cuts;
    const at = round3(Math.min(right.end - PMV_MIN_CUT, Math.max(left.start + PMV_MIN_CUT, t)));
    if (at <= left.start || at >= right.end || at === right.start) return cuts;
    const nextLeft = placed({ ...left, end: at }, left, durationOf(scenes, left.scene_id));
    const nextRight = placed(
        { ...right, start: at },
        { ...right, src_in: right.src_in + (at - right.start) },
        durationOf(scenes, right.scene_id),
    );
    return cuts.map((c, k) => (k === i - 1 ? nextLeft : k === i ? nextRight : c));
}

/** Removes cut i: the previous one lasts longer (the next one starts earlier for the first). */
export function deleteCut(cuts: PmvCut[], i: number, scenes: Durations): PmvCut[] {
    const cut = cuts[i];
    if (!cut || cuts.length < 2) return cuts;
    const k = i > 0 ? i - 1 : 1;
    const heir = cuts[k] as PmvCut;
    const place = i > 0 ? { ...heir, end: cut.end } : { ...heir, start: cut.start };
    const grown = placed(place, heir, durationOf(scenes, heir.scene_id));
    return cuts.map((c, n) => (n === k ? grown : c)).filter((_, n) => n !== i);
}

/** Cuts the cut playing at t in two (the same excerpt goes on), ready to be replaced. */
export function splitCut(cuts: PmvCut[], t: number): PmvCut[] {
    const i = cutIndexAt(cuts, t);
    const cut = cuts[i];
    if (!cut) return cuts;
    const at = round3(t);
    if (at - cut.start < PMV_MIN_CUT || cut.end - at < PMV_MIN_CUT) return cuts;
    const middle = round3(cut.src_in + at - cut.start);
    const first = { ...cut, end: at, src_out: middle };
    const second = { ...cut, id: newCutId(cuts), start: at, src_in: middle, locked: false };
    return [...cuts.slice(0, i), first, second, ...cuts.slice(i + 1)];
}

/**
 * Moves the excerpt of cut `from` to the place of cut `to`; those between shift by one. The
 * places do not move, so that the cuts stay on the beat. The lock follows its excerpt.
 */
export function moveExcerpt(cuts: PmvCut[], from: number, to: number, scenes: Durations): PmvCut[] {
    if (from === to || !cuts[from] || !cuts[to]) return cuts;
    const order = [...cuts];
    const [moved] = order.splice(from, 1);
    order.splice(to, 0, moved as PmvCut);
    return cuts.map((place, k) => {
        const e = order[k] as PmvCut;
        if (e === place) return place;
        const slot = { ...place, id: e.id, locked: e.locked };
        return placed(slot, e, durationOf(scenes, e.scene_id));
    });
}

/** Indexes of the cuts whose scene cannot be played anymore. */
export function brokenCuts(cuts: PmvCut[], scenes: Record<number, unknown>): number[] {
    return cuts.flatMap((c, i) => (scenes[c.scene_id] ? [] : [i]));
}

/**
 * The edit as played: a broken cut takes an excerpt from elsewhere in the same PMV, so that
 * the rhythm stays (never the scene of its neighbours when there is another one). Empty when
 * nothing can be played.
 */
export function playableEdit(cuts: PmvCut[], scenes: Durations): PmvCut[] {
    const good = cuts.filter((c) => scenes[c.scene_id]);
    if (!good.length) return [];
    if (good.length === cuts.length) return cuts;
    const out = [...cuts];
    cuts.forEach((cut, i) => {
        if (scenes[cut.scene_id]) return;
        const near = [out[i - 1]?.scene_id, cuts[i + 1]?.scene_id];
        const length = cut.end - cut.start;
        let pick: PmvCut | undefined;
        for (let k = 0; k < good.length && !pick; k++) {
            const c = good[(i * 7 + k) % good.length] as PmvCut;
            const fits = durationOf(scenes, c.scene_id) >= length;
            if (fits && !near.includes(c.scene_id)) pick = c;
        }
        pick ??= good[i % good.length] as PmvCut;
        // Another part of the scene than the one already shown
        const src_in = pick.src_out + 1;
        out[i] = placed(cut, { ...pick, src_in }, durationOf(scenes, pick.scene_id));
    });
    return out;
}

/** Whether two edits show the same things at the same times. */
export function sameCuts(a: PmvCut[], b: PmvCut[]): boolean {
    return a === b || JSON.stringify(a) === JSON.stringify(b);
}

/** m:ss.t of a position in the music. */
export function formatPmvTime(t: number, tenths = false): string {
    const safe = Math.max(0, Number.isFinite(t) ? t : 0);
    const total = tenths ? Math.floor(safe * 10) / 10 : Math.floor(safe);
    const minutes = Math.floor(total / 60);
    const seconds = total - minutes * 60;
    return `${minutes}:${tenths ? seconds.toFixed(1).padStart(4, '0') : String(seconds).padStart(2, '0')}`;
}
