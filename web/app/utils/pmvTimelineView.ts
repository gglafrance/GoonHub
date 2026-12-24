// Drawing and hit tests of the PMV timeline (docs/PMV.md "Editor"). Only the visible part is
// drawn: the canvas is as wide as the screen whatever the length of the music. Tested in
// web/tests/pmvTimelineView.test.ts (hit tests).
import type { PmvCut, PmvRhythm, PmvSectionKind } from '~/types/pmv';
import { cutIndexAt } from './pmvTimeline';

export const PMV_ROWS = { sections: 20, wave: 56, cuts: 56 } as const;
export const PMV_TIMELINE_HEIGHT = PMV_ROWS.sections + PMV_ROWS.wave + PMV_ROWS.cuts;
const CUTS_TOP = PMV_ROWS.sections + PMV_ROWS.wave;
/** How close (pixels) the pointer must be to grab an edge. */
export const PMV_GRAB = 6;

export const PMV_SECTION_LABELS: Record<PmvSectionKind, string> = {
    calm: 'Calm',
    build: 'Build-up',
    drop: 'Drop',
};

export type PmvHit =
    | { kind: 'section-edge'; index: number }
    | { kind: 'cut-edge'; index: number }
    | { kind: 'cut'; index: number }
    | { kind: 'time' };

/** Index (from 1) of the item starting within `reach` seconds of t, 0 for none. */
export function edgeNear(items: { start: number }[], t: number, reach: number): number {
    let best = 0;
    let gap = reach;
    for (let i = 1; i < items.length; i++) {
        const d = Math.abs((items[i] as { start: number }).start - t);
        if (d <= gap) {
            gap = d;
            best = i;
        }
    }
    return best;
}

/** What is under the pointer: x and y in pixels of the content. */
export function timelineHit(
    x: number,
    y: number,
    scale: number,
    cuts: PmvCut[],
    rhythm: PmvRhythm,
): PmvHit {
    const t = x / scale;
    if (y < PMV_ROWS.sections) {
        const index = edgeNear(rhythm.sections, t, PMV_GRAB / scale);
        return index ? { kind: 'section-edge', index } : { kind: 'time' };
    }
    if (y < CUTS_TOP || !cuts.length) return { kind: 'time' };
    const index = edgeNear(cuts, t, PMV_GRAB / scale);
    if (index) {
        // A short cut keeps a middle that can be clicked
        const inside = cutIndexAt(cuts, t);
        const c = cuts[inside] as PmvCut;
        const width = (c.end - c.start) * scale;
        const off = Math.abs((cuts[index] as PmvCut).start - t) * scale;
        if (off <= Math.max(1.5, Math.min(PMV_GRAB, width / 4))) return { kind: 'cut-edge', index };
    }
    return { kind: 'cut', index: cutIndexAt(cuts, t) };
}

export interface PmvTimelineColors {
    accent: string;
    dim: string;
    border: string;
    surface: string;
    good: string;
}

export interface PmvTimelineView {
    /** Pixels per second */
    scale: number;
    /** Left edge, pixels of the content */
    left: number;
    width: number;
    duration: number;
    cuts: PmvCut[];
    rhythm: PmvRhythm;
    /** Waveform over the whole music, 0 to 100 */
    peaks: number[];
    selected: number;
    /** Where a dragged excerpt would land (-1 for none) */
    target: number;
    broken: ReadonlySet<number>;
    late: ReadonlyMap<string, number>;
    image: (sceneId: number) => CanvasImageSource | null;
    colors: PmvTimelineColors;
}

const SECTION_ALPHA: Record<PmvSectionKind, number> = { calm: 0.12, build: 0.35, drop: 0.75 };

/** First index whose value is at least t in an ordered list. */
function lowerBound(values: number[], t: number): number {
    let lo = 0;
    let hi = values.length;
    while (lo < hi) {
        const mid = (lo + hi) >> 1;
        if ((values[mid] as number) < t) lo = mid + 1;
        else hi = mid;
    }
    return lo;
}

export function drawTimeline(ctx: CanvasRenderingContext2D, v: PmvTimelineView) {
    ctx.clearRect(0, 0, v.width, PMV_TIMELINE_HEIGHT);
    drawSections(ctx, v);
    drawWave(ctx, v);
    drawBeats(ctx, v);
    drawCuts(ctx, v);
    ctx.globalAlpha = 1;
}

function drawSections(ctx: CanvasRenderingContext2D, v: PmvTimelineView) {
    ctx.font = '10px sans-serif';
    ctx.textBaseline = 'middle';
    for (const s of v.rhythm.sections) {
        const x = s.start * v.scale - v.left;
        const w = (s.end - s.start) * v.scale;
        if (x + w < 0 || x > v.width) continue;
        ctx.globalAlpha = SECTION_ALPHA[s.kind];
        ctx.fillStyle = v.colors.accent;
        ctx.fillRect(x + 0.5, 1, w - 1, PMV_ROWS.sections - 3);
        ctx.globalAlpha = 1;
        const text = PMV_SECTION_LABELS[s.kind];
        const at = Math.max(4, x + 6);
        if (x + w - at > ctx.measureText(text).width + 6) {
            ctx.fillStyle = '#ffffff';
            ctx.fillText(text, at, PMV_ROWS.sections / 2);
        }
    }
}

function drawWave(ctx: CanvasRenderingContext2D, v: PmvTimelineView) {
    if (!v.peaks.length || !v.duration) return;
    const middle = PMV_ROWS.sections + PMV_ROWS.wave / 2;
    const perPeak = v.duration / v.peaks.length;
    ctx.fillStyle = v.colors.dim;
    ctx.globalAlpha = 0.55;
    for (let x = 0; x < v.width; x += 2) {
        const from = Math.floor((v.left + x) / v.scale / perPeak);
        const to = Math.max(from + 1, Math.ceil((v.left + x + 2) / v.scale / perPeak));
        if (from >= v.peaks.length) break;
        let peak = 0;
        for (let i = from; i < to && i < v.peaks.length; i++)
            peak = Math.max(peak, v.peaks[i] as number);
        const h = Math.max(1, (peak / 100) * (PMV_ROWS.wave - 6));
        ctx.fillRect(x, middle - h / 2, 1.4, h);
    }
}

function drawBeats(ctx: CanvasRenderingContext2D, v: PmvTimelineView) {
    const { beats, beats_per_bar, downbeat } = v.rhythm;
    const end = (v.left + v.width) / v.scale;
    const period = v.rhythm.bpm > 0 ? 60 / v.rhythm.bpm : 0.5;
    // Only the bars when the beats would touch each other
    const barsOnly = period * v.scale < 5;
    ctx.fillStyle = v.colors.accent;
    for (let i = lowerBound(beats, v.left / v.scale); i < beats.length; i++) {
        const b = beats[i] as number;
        if (b > end) break;
        const bar = (((i - downbeat) % beats_per_bar) + beats_per_bar) % beats_per_bar === 0;
        if (!bar && barsOnly) continue;
        ctx.globalAlpha = bar ? 0.8 : 0.35;
        const inset = bar ? 0 : 14;
        ctx.fillRect(b * v.scale - v.left, PMV_ROWS.sections + inset, 1, PMV_ROWS.wave - inset * 2);
    }
}

function drawCuts(ctx: CanvasRenderingContext2D, v: PmvTimelineView) {
    if (!v.cuts.length) return;
    const h = PMV_ROWS.cuts;
    const end = (v.left + v.width) / v.scale;
    for (let i = cutIndexAt(v.cuts, v.left / v.scale); i < v.cuts.length; i++) {
        const c = v.cuts[i] as PmvCut;
        if (c.start > end) break;
        const x = c.start * v.scale - v.left;
        const w = Math.max(1, (c.end - c.start) * v.scale - 1);
        const missing = v.broken.has(i);
        ctx.globalAlpha = 1;
        ctx.fillStyle = v.colors.surface;
        ctx.fillRect(x, CUTS_TOP, w, h);
        const image = missing || w < 6 ? null : v.image(c.scene_id);
        if (image) {
            // The middle of the picture, as wide as the cut allows
            const iw = Number((image as HTMLImageElement).naturalWidth) || 16;
            const ih = Number((image as HTMLImageElement).naturalHeight) || 9;
            const full = (iw / ih) * h;
            const shown = Math.min(w, full);
            const sw = (shown / full) * iw;
            ctx.globalAlpha = 0.85;
            ctx.drawImage(image, (iw - sw) / 2, 0, sw, ih, x, CUTS_TOP, shown, h);
            ctx.globalAlpha = 1;
        }
        if (missing) {
            ctx.globalAlpha = 0.35;
            ctx.fillStyle = v.colors.accent;
            ctx.fillRect(x, CUTS_TOP, w, h);
            ctx.globalAlpha = 1;
            if (w > 12) {
                ctx.fillStyle = '#ffffff';
                ctx.fillText('!', x + w / 2 - 2, CUTS_TOP + h / 2);
            }
        }
        if (c.locked) {
            ctx.fillStyle = v.colors.good;
            ctx.fillRect(x, CUTS_TOP, w, 3);
        }
        // Shown late or never at the last playback
        if (v.late.has(c.id)) {
            ctx.fillStyle = v.colors.accent;
            ctx.fillRect(x, CUTS_TOP + h - 3, w, 3);
        }
        if (i === v.selected || i === v.target) {
            ctx.strokeStyle = i === v.selected ? v.colors.accent : '#ffffff';
            ctx.lineWidth = 2;
            ctx.strokeRect(x + 1, CUTS_TOP + 1, Math.max(1, w - 2), h - 2);
        }
    }
}
