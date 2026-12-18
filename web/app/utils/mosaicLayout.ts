// Layout of the mosaic tiles (docs/MOSAIC.md, "Layout"): the rectangle of every tile in the
// grid box, in pixels. Two modes:
//   - grid: uniform cells (bestGrid / mosaicGridStyle), each video letterboxed in its cell;
//   - smart: every video as big as possible from its own aspect ratio. The layout maximizes the
//     SMALLEST displayed video area, then the total displayed area, then keeps the user's order.
//     Candidates: justified rows (the ordered tiles cut into rows, each row as wide as the box,
//     the whole scaled down to fit the height), justified columns (the same turned by 90
//     degrees, good for portrait videos), every cut of the tiles into rows or columns (2^(n-1)
//     for n tiles) for a few orders (the user's, by aspect ratio both ways, portrait first,
//     landscape first), and the uniform grid itself (so smart is never worse than grid).
//     With a big (focused) tile, its video gets at least the size it has in the grid focus
//     layout, the others fill the rest as big as possible.
// Pure functions, tested in tests/mosaicLayout.test.ts.
import { bestGrid } from './mosaic';

export type MosaicLayoutMode = 'smart' | 'grid';

export const MOSAIC_LAYOUT_DEFAULT: MosaicLayoutMode = 'smart';

/** Gap between the tiles (px), the `gap-1.5` of the grid. */
export const MOSAIC_LAYOUT_GAP = 6;

/** Aspect ratio of a video whose size is unknown. */
export const MOSAIC_DEFAULT_ASPECT = 16 / 9;

/** A reordered layout must beat the best one in the user's order by this factor. */
const REORDER_MARGIN = 1.02;

export interface LayoutRect {
    x: number;
    y: number;
    w: number;
    h: number;
}

export interface MosaicLayoutInput {
    /** Width / height of the video of each tile, in tile order (invalid: 16:9) */
    aspects: readonly number[];
    width: number;
    height: number;
    gap?: number;
    /** Index of the big tile, -1 for none */
    focus?: number;
    mode?: MosaicLayoutMode;
}

export interface MosaicLayout {
    /** Box of each tile, in tile order */
    rects: LayoutRect[];
    /** Smallest displayed video area (px², the big tile left out when there is one) */
    minArea: number;
    /** Sum of the displayed video areas */
    totalArea: number;
    /** Displayed video area of the big tile (0 without one) */
    focusArea: number;
    /** Which candidate won */
    kind: 'grid' | 'rows' | 'columns' | 'focus' | 'empty';
}

/** The layout mode of a stored value (smart unless grid). */
export function normalizeMosaicLayout(value: unknown): MosaicLayoutMode {
    return value === 'grid' ? 'grid' : 'smart';
}

/** The `l` query param of an unsaved mosaic: `grid`, empty for the default (smart). */
export function serializeMosaicLayout(mode: MosaicLayoutMode): string {
    return mode === 'grid' ? 'grid' : '';
}

/** Aspect ratio of a video from its size (16:9 when unknown). */
export function videoAspect(width?: number | null, height?: number | null): number {
    if (!width || !height || !(width > 0) || !(height > 0)) return MOSAIC_DEFAULT_ASPECT;
    const a = width / height;
    return Number.isFinite(a) ? a : MOSAIC_DEFAULT_ASPECT;
}

const cleanAspect = (a: number) =>
    Number.isFinite(a) && a > 0.05 && a < 20 ? a : MOSAIC_DEFAULT_ASPECT;

/** Displayed area of a video of aspect `a` fitted (contain) in a box. */
export function fittedArea(r: LayoutRect, a: number): number {
    const w = Math.min(r.w, r.h * a);
    return w > 0 ? (w * w) / a : 0;
}

/** The fitted video rectangle of aspect `a`, centered in a box. */
export function fittedRect(r: LayoutRect, a: number): LayoutRect {
    const w = Math.max(0, Math.min(r.w, r.h * a));
    const h = a > 0 ? w / a : 0;
    return { x: r.x + (r.w - w) / 2, y: r.y + (r.h - h) / 2, w, h };
}

// Grid (the CSS grid of mosaicGridStyle, in pixels)

/**
 * The cells of the uniform grid, as mosaicGridStyle lays them out: bestGrid without a big
 * tile; with one, the big cell beside a strip (wide box) or above it (tall box).
 */
export function gridCellRects(
    count: number,
    focusIndex: number,
    width: number,
    height: number,
    gap = MOSAIC_LAYOUT_GAP,
): LayoutRect[] {
    const n = Math.max(0, Math.floor(count));
    if (n === 0) return [];
    const out: LayoutRect[] = new Array(n);
    if (focusIndex < 0 || focusIndex >= n || n < 2) {
        const { cols, rows } = bestGrid(n, width, height);
        const cw = Math.max(0, (width - (cols - 1) * gap) / cols);
        const ch = Math.max(0, (height - (rows - 1) * gap) / rows);
        for (let i = 0; i < n; i++) {
            const c = i % cols;
            const r = Math.floor(i / cols);
            out[i] = { x: c * (cw + gap), y: r * (ch + gap), w: cw, h: ch };
        }
        return out;
    }
    const others = n - 1;
    const landscape = !(height > width);
    let j = 0;
    if (landscape) {
        const sideCols = others > 4 ? 2 : 1;
        const sideRows = Math.ceil(others / sideCols);
        const mainFr = sideCols === 1 ? 3 : 4;
        const unit = Math.max(0, (width - sideCols * gap) / (mainFr + sideCols));
        const mainW = unit * mainFr;
        const rh = Math.max(0, (height - (sideRows - 1) * gap) / sideRows);
        for (let i = 0; i < n; i++) {
            if (i === focusIndex) {
                out[i] = { x: 0, y: 0, w: mainW, h: height };
                continue;
            }
            const c = j % sideCols;
            const r = Math.floor(j / sideCols);
            out[i] = { x: mainW + gap + c * (unit + gap), y: r * (rh + gap), w: unit, h: rh };
            j++;
        }
        return out;
    }
    const sideCols = Math.min(others, 4);
    const sideRows = Math.ceil(others / sideCols);
    const unit = Math.max(0, (height - sideRows * gap) / (3 + sideRows));
    const mainH = unit * 3;
    const cw = Math.max(0, (width - (sideCols - 1) * gap) / sideCols);
    for (let i = 0; i < n; i++) {
        if (i === focusIndex) {
            out[i] = { x: 0, y: 0, w: width, h: mainH };
            continue;
        }
        const c = j % sideCols;
        const r = Math.floor(j / sideCols);
        out[i] = { x: c * (cw + gap), y: mainH + gap + r * (unit + gap), w: cw, h: unit };
        j++;
    }
    return out;
}

// Scoring

interface Candidate {
    rects: LayoutRect[];
    minArea: number;
    totalArea: number;
    focusArea: number;
    kind: MosaicLayout['kind'];
}

const score = (
    rects: LayoutRect[],
    aspects: readonly number[],
    focus: number,
    kind: Candidate['kind'],
): Candidate => {
    let min = Infinity;
    let total = 0;
    let focusArea = 0;
    rects.forEach((r, i) => {
        const area = fittedArea(r, aspects[i]!);
        total += area;
        if (i === focus) focusArea = area;
        else min = Math.min(min, area);
    });
    return {
        rects,
        minArea: min === Infinity ? focusArea : min,
        totalArea: total,
        focusArea,
        kind,
    };
};

interface Scored {
    minArea: number;
    totalArea: number;
}

/**
 * Whether a beats b: a bigger smallest video, else (the same) a bigger total. With a factor
 * above 1 (a reordered layout against the user's order), the gain must be that clear.
 */
const beats = (a: Scored, b: Scored | null, factor = 1): boolean => {
    if (!b) return true;
    const tol = 1e-6 * Math.max(1, b.minArea);
    if (factor === 1) {
        if (a.minArea > b.minArea + tol) return true;
        if (a.minArea < b.minArea - tol) return false;
        return a.totalArea > b.totalArea + 1e-6 * Math.max(1, b.totalArea);
    }
    if (a.minArea > b.minArea * factor) return true;
    if (Math.abs(a.minArea - b.minArea) <= tol) return a.totalArea > b.totalArea * factor;
    return false;
};

// Justified rows (columns are rows of the turned box)

/**
 * The rectangles (in `order`) of the justified rows cutting `order` after the positions whose
 * bit is set in `cuts`; null when it does not fit.
 */
function justifiedRows(
    aspects: readonly number[],
    order: readonly number[],
    cuts: number,
    width: number,
    height: number,
    gap: number,
): LayoutRect[] | null {
    const n = order.length;
    const rows: number[][] = [];
    let row: number[] = [];
    for (let k = 0; k < n; k++) {
        row.push(order[k]!);
        if (k === n - 1 || cuts & (1 << k)) {
            rows.push(row);
            row = [];
        }
    }
    const heights: number[] = [];
    let sum = 0;
    for (const r of rows) {
        let s = 0;
        for (const i of r) s += aspects[i]!;
        const h = (width - (r.length - 1) * gap) / s;
        if (!(h > 0)) return null;
        heights.push(h);
        sum += h;
    }
    const availH = height - (rows.length - 1) * gap;
    if (!(availH > 0)) return null;
    const scale = Math.min(1, availH / sum);
    const total = sum * scale + (rows.length - 1) * gap;
    let y = (height - total) / 2;
    const out: LayoutRect[] = new Array(aspects.length);
    rows.forEach((r, ri) => {
        const h = heights[ri]! * scale;
        const rowW = (width - (r.length - 1) * gap) * scale + (r.length - 1) * gap;
        let x = (width - rowW) / 2;
        for (const i of r) {
            const w = h * aspects[i]!;
            out[i] = { x, y, w, h };
            x += w + gap;
        }
        y += h + gap;
    });
    return out;
}

const transpose = (r: LayoutRect): LayoutRect => ({ x: r.y, y: r.x, w: r.h, h: r.w });

/** The orders tried: the user's first, then by aspect and grouped portrait / landscape. */
function candidateOrders(aspects: readonly number[], indices: readonly number[]): number[][] {
    const user = [...indices];
    const asc = [...indices].sort((a, b) => aspects[a]! - aspects[b]!);
    const desc = [...asc].reverse();
    const portrait = (i: number) => aspects[i]! < 1;
    const portraitFirst = [...indices.filter(portrait), ...indices.filter((i) => !portrait(i))];
    const landscapeFirst = [...indices.filter((i) => !portrait(i)), ...indices.filter(portrait)];
    const seen = new Set<string>();
    const out: number[][] = [];
    for (const o of [user, asc, desc, portraitFirst, landscapeFirst]) {
        const key = o.join(',');
        if (seen.has(key)) continue;
        seen.add(key);
        out.push(o);
    }
    return out;
}

/**
 * The smallest and total video areas of a justified layout (rows of `order` cut after the
 * positions whose bit is set in `cuts`) without building it; null when it does not fit.
 * `heights` is scratch space.
 */
function justifiedScore(
    aspects: readonly number[],
    order: readonly number[],
    cuts: number,
    width: number,
    height: number,
    gap: number,
    heights: number[],
    rowMinAspect: number[],
    rowSumAspect: number[],
): Scored | null {
    const n = order.length;
    let rows = 0;
    let sumA = 0;
    let minA = Infinity;
    let count = 0;
    let sumH = 0;
    for (let k = 0; k < n; k++) {
        const a = aspects[order[k]!]!;
        sumA += a;
        if (a < minA) minA = a;
        count++;
        if (k === n - 1 || cuts & (1 << k)) {
            const h = (width - (count - 1) * gap) / sumA;
            if (!(h > 0)) return null;
            heights[rows] = h;
            rowMinAspect[rows] = minA;
            rowSumAspect[rows] = sumA;
            sumH += h;
            rows++;
            sumA = 0;
            minA = Infinity;
            count = 0;
        }
    }
    const availH = height - (rows - 1) * gap;
    if (!(availH > 0)) return null;
    const scale = Math.min(1, availH / sumH);
    let min = Infinity;
    let total = 0;
    for (let r = 0; r < rows; r++) {
        const h = heights[r]! * scale;
        const hh = h * h;
        if (hh * rowMinAspect[r]! < min) min = hh * rowMinAspect[r]!;
        total += hh * rowSumAspect[r]!;
    }
    return { minArea: min, totalArea: total };
}

/**
 * The best justified layout (rows or columns) of the given tiles in a box, the other tiles'
 * rectangles left undefined. The user's order wins unless another one is clearly better.
 */
function bestJustified(
    aspects: readonly number[],
    indices: readonly number[],
    box: LayoutRect,
    gap: number,
): Candidate | null {
    const n = indices.length;
    if (n === 0 || !(box.w > 0) || !(box.h > 0)) return null;
    const flipped = aspects.map((a) => 1 / a);
    const heights: number[] = new Array(n);
    const rowMin: number[] = new Array(n);
    const rowSum: number[] = new Array(n);
    type Pick = Scored & { order: number[]; cuts: number; turned: boolean };
    let bestUser: Pick | null = null;
    let bestOther: Pick | null = null;
    const orders = candidateOrders(aspects, indices);
    for (let oi = 0; oi < orders.length; oi++) {
        const order = orders[oi]!;
        for (let cuts = 0; cuts < 1 << (n - 1); cuts++) {
            for (const turned of [false, true]) {
                const sc = turned
                    ? justifiedScore(
                          flipped,
                          order,
                          cuts,
                          box.h,
                          box.w,
                          gap,
                          heights,
                          rowMin,
                          rowSum,
                      )
                    : justifiedScore(
                          aspects,
                          order,
                          cuts,
                          box.w,
                          box.h,
                          gap,
                          heights,
                          rowMin,
                          rowSum,
                      );
                if (!sc) continue;
                if (oi === 0) {
                    if (beats(sc, bestUser)) bestUser = { ...sc, order, cuts, turned };
                } else if (beats(sc, bestOther)) {
                    bestOther = { ...sc, order, cuts, turned };
                }
            }
        }
    }
    const p = bestOther && beats(bestOther, bestUser, REORDER_MARGIN) ? bestOther : bestUser;
    if (!p) return null;
    const rects = p.turned
        ? justifiedRows(flipped, p.order, p.cuts, box.h, box.w, gap)
        : justifiedRows(aspects, p.order, p.cuts, box.w, box.h, gap);
    if (!rects) return null;
    const placed: LayoutRect[] = new Array(aspects.length);
    for (const i of indices) {
        const r = p.turned ? transpose(rects[i]!) : rects[i]!;
        placed[i] = { x: r.x + box.x, y: r.y + box.y, w: r.w, h: r.h };
    }
    return scoreSubset(placed, aspects, indices, p.turned ? 'columns' : 'rows');
}

const scoreSubset = (
    rects: LayoutRect[],
    aspects: readonly number[],
    indices: readonly number[],
    kind: Candidate['kind'],
): Candidate => {
    let min = Infinity;
    let total = 0;
    for (const i of indices) {
        const area = fittedArea(rects[i]!, aspects[i]!);
        total += area;
        min = Math.min(min, area);
    }
    return { rects, minArea: min, totalArea: total, focusArea: 0, kind };
};

// Big tile

/** Fractions of the box given to the big tile, along its strip. */
const FOCUS_FRACTIONS = [0.5, 0.6, 2 / 3, 0.75, 0.8];

/**
 * Layouts with a big tile: its video gets a region along one side (at least as big as in the
 * grid focus layout), the others the rest, laid out as big as possible.
 */
function focusCandidates(
    aspects: readonly number[],
    focus: number,
    width: number,
    height: number,
    gap: number,
    minFocusArea: number,
): Candidate[] {
    const others = aspects.map((_, i) => i).filter((i) => i !== focus);
    const a = aspects[focus]!;
    const out: Candidate[] = [];
    for (const side of ['right', 'bottom'] as const) {
        for (const f of FOCUS_FRACTIONS) {
            const region: LayoutRect =
                side === 'right'
                    ? { x: 0, y: 0, w: (width - gap) * f, h: height }
                    : { x: 0, y: 0, w: width, h: (height - gap) * f };
            const big = fittedRect(region, a);
            if (fittedArea(big, a) < minFocusArea * (1 - 1e-9)) continue;
            // the big video sits against the start of the box, the rest takes what is left
            const placedBig: LayoutRect = side === 'right' ? { ...big, x: 0 } : { ...big, y: 0 };
            const rest: LayoutRect =
                side === 'right'
                    ? { x: placedBig.w + gap, y: 0, w: width - placedBig.w - gap, h: height }
                    : { x: 0, y: placedBig.h + gap, w: width, h: height - placedBig.h - gap };
            const inner = bestJustified(aspects, others, rest, gap);
            if (!inner) continue;
            const rects = [...inner.rects];
            rects[focus] = placedBig;
            out.push(score(centerAll(rects, width, height), aspects, focus, 'focus'));
        }
    }
    return out;
}

/** Centers the whole composition in the box (keeps the gaps). */
function centerAll(rects: LayoutRect[], width: number, height: number): LayoutRect[] {
    let x0 = Infinity;
    let y0 = Infinity;
    let x1 = -Infinity;
    let y1 = -Infinity;
    for (const r of rects) {
        x0 = Math.min(x0, r.x);
        y0 = Math.min(y0, r.y);
        x1 = Math.max(x1, r.x + r.w);
        y1 = Math.max(y1, r.y + r.h);
    }
    const dx = (width - (x1 - x0)) / 2 - x0;
    const dy = (height - (y1 - y0)) / 2 - y0;
    return rects.map((r) => ({ x: r.x + dx, y: r.y + dy, w: r.w, h: r.h }));
}

// Entry point

/** The rectangles of the tiles (see the top of the file). */
export function computeMosaicLayout(input: MosaicLayoutInput): MosaicLayout {
    const gap = Math.max(0, input.gap ?? MOSAIC_LAYOUT_GAP);
    const width = Math.max(0, input.width);
    const height = Math.max(0, input.height);
    const aspects = input.aspects.map(cleanAspect);
    const n = aspects.length;
    const focus =
        input.focus != null && input.focus >= 0 && input.focus < n && n >= 2 ? input.focus : -1;
    if (n === 0) return { rects: [], minArea: 0, totalArea: 0, focusArea: 0, kind: 'empty' };

    const grid = score(gridCellRects(n, focus, width, height, gap), aspects, focus, 'grid');
    if (input.mode === 'grid' || !(width > 0) || !(height > 0)) return grid;

    let smart: Candidate | null = null;
    if (focus < 0) {
        const all = aspects.map((_, i) => i);
        smart = bestJustified(aspects, all, { x: 0, y: 0, w: width, h: height }, gap);
    } else {
        for (const c of focusCandidates(aspects, focus, width, height, gap, grid.focusArea)) {
            if (beats(c, smart)) smart = c;
        }
    }
    // On a tie the tight boxes win (no letterbox around the videos)
    return smart && !beats(grid, smart) ? smart : grid;
}

/** The video rectangle displayed inside each tile box (letterboxed in a grid cell). */
export function displayedRects(layout: MosaicLayout, aspects: readonly number[]): LayoutRect[] {
    return layout.rects.map((r, i) => fittedRect(r, cleanAspect(aspects[i] ?? NaN)));
}
