// Squarified treemap (Bruls, Huizing, van Wijk) and the zoomed view of the library map
// (docs/LIBRARY_MAP.md). Pure functions, tested in web/tests/treemap.test.ts.

export interface TreemapRect {
    x: number;
    y: number;
    w: number;
    h: number;
}

const NO_RECT: TreemapRect = { x: 0, y: 0, w: 0, h: 0 };

/**
 * Lays values out in a rectangle: areas proportional to the values, no overlap, the whole
 * rectangle covered, shapes as square as possible. The result follows the order of the values;
 * zero, negative and invalid values get an empty rectangle.
 */
export function treemapLayout(
    values: readonly number[],
    width: number,
    height: number,
): TreemapRect[] {
    const out = values.map(() => ({ ...NO_RECT }));
    const order = values
        .map((value, index) => ({ value, index }))
        .filter((v) => Number.isFinite(v.value) && v.value > 0)
        .sort((a, b) => b.value - a.value || a.index - b.index);
    if (!(width > 0) || !(height > 0) || !order.length) return out;

    // Values relative to the largest one first: their sum cannot overflow
    const largest = order[0]!.value;
    const sum = order.reduce((s, v) => s + v.value / largest, 0);
    const areas = order.map((v) => (v.value / largest / sum) * width * height);

    let x = 0;
    let y = 0;
    let w = width;
    let h = height;
    let start = 0;
    while (start < areas.length) {
        // A row along the shorter side of what is left, extended while its shapes improve
        const side = Math.min(w, h);
        let end = start + 1;
        let rowArea = areas[start]!;
        let worst = worstRatio(rowArea, areas[start]!, areas[start]!, side);
        while (end < areas.length) {
            const nextArea = rowArea + areas[end]!;
            const next = worstRatio(nextArea, areas[start]!, areas[end]!, side);
            if (next > worst) break;
            rowArea = nextArea;
            worst = next;
            end++;
        }
        const last = end === areas.length;
        const across = w <= h;
        // The last row takes all that is left: no gap from the rounding errors
        const thickness = last ? (across ? h : w) : Math.min(rowArea / side, across ? h : w);
        let at = 0;
        for (let i = start; i < end; i++) {
            const length =
                i === end - 1 ? side - at : Math.min((areas[i]! / rowArea) * side, side - at);
            out[order[i]!.index] = across
                ? { x: x + at, y, w: length, h: thickness }
                : { x, y: y + at, w: thickness, h: length };
            at += length;
        }
        if (across) {
            y += thickness;
            h -= thickness;
        } else {
            x += thickness;
            w -= thickness;
        }
        start = end;
    }
    return out;
}

/** Worst aspect ratio of a row, given its area and its largest and smallest items. */
function worstRatio(rowArea: number, largest: number, smallest: number, side: number): number {
    const s = (side * side) / (rowArea * rowArea);
    return Math.max(s * largest, 1 / (s * smallest));
}

/**
 * Raises the values that would get less than `minShare` of the area to that share, so that the
 * zone can still be seen and opened. The other values keep their proportions.
 */
export function raiseSmallValues(values: readonly number[], minShare: number): number[] {
    const valid = (v: number) => Number.isFinite(v) && v > 0;
    const count = values.filter(valid).length;
    // Never more than half of the area for the raised ones
    const share = Math.min(minShare, count ? 0.5 / count : 0);
    const total = values.reduce((s, v) => s + (valid(v) ? v : 0), 0);
    if (!(share > 0) || !Number.isFinite(total)) return [...values];
    const raised = new Set<number>();
    for (;;) {
        const kept = values.reduce((s, v, i) => s + (valid(v) && !raised.has(i) ? v : 0), 0);
        const floor = (kept * share) / (1 - share * raised.size);
        const more = values.findIndex((v, i) => valid(v) && !raised.has(i) && v < floor);
        if (more < 0) return values.map((v, i) => (raised.has(i) ? floor : v));
        values.forEach((v, i) => {
            if (valid(v) && v < floor) raised.add(i);
        });
    }
}

/** A zoomed view: the content is drawn `k` times larger, moved by x and y (pixels). */
export interface MapView {
    k: number;
    x: number;
    y: number;
}

export const MAP_VIEW_FULL: Readonly<MapView> = { k: 1, x: 0, y: 0 };
export const MAP_MAX_ZOOM = 16;

/** Keeps the zoom in its bounds and the content covering the frame. */
export function clampMapView(view: MapView, width: number, height: number): MapView {
    const k = Math.min(MAP_MAX_ZOOM, Math.max(1, Number.isFinite(view.k) ? view.k : 1));
    const clamp = (v: number, size: number) => Math.min(0, Math.max(size - size * k, v)) || 0;
    return { k, x: clamp(view.x, width), y: clamp(view.y, height) };
}

/** Zooms by a factor, the content under the point (px, py) staying in place. */
export function zoomMapView(
    view: MapView,
    factor: number,
    px: number,
    py: number,
    width: number,
    height: number,
): MapView {
    const k = Math.min(MAP_MAX_ZOOM, Math.max(1, view.k * factor));
    const ratio = k / view.k;
    return clampMapView(
        { k, x: px - (px - view.x) * ratio, y: py - (py - view.y) * ratio },
        width,
        height,
    );
}

/** The closest view that shows a rectangle of the content whole (its start when too large). */
export function revealInMapView(
    view: MapView,
    rect: TreemapRect,
    width: number,
    height: number,
): MapView {
    const shift = (offset: number, start: number, length: number, size: number) => {
        const from = offset + start * view.k;
        const to = from + length * view.k;
        if (from < 0 || length * view.k > size) return offset - from;
        return to > size ? offset - (to - size) : offset;
    };
    return clampMapView(
        {
            k: view.k,
            x: shift(view.x, rect.x, rect.w, width),
            y: shift(view.y, rect.y, rect.h, height),
        },
        width,
        height,
    );
}

export type MapDirection = 'left' | 'right' | 'up' | 'down';

/** Index of the rectangle next to one in a direction (arrow keys), or -1. */
export function neighbourRect(
    rects: readonly TreemapRect[],
    from: number,
    direction: MapDirection,
): number {
    const a = rects[from];
    if (!a) return -1;
    const horizontal = direction === 'left' || direction === 'right';
    const sign = direction === 'left' || direction === 'up' ? -1 : 1;
    const centre = (r: TreemapRect) => ({ x: r.x + r.w / 2, y: r.y + r.h / 2 });
    const c = centre(a);
    let best = -1;
    let bestScore = Infinity;
    rects.forEach((r, i) => {
        if (i === from || r.w <= 0 || r.h <= 0) return;
        const p = centre(r);
        const along = (horizontal ? p.x - c.x : p.y - c.y) * sign;
        if (along <= 1e-6) return;
        // Distance between the edges in the direction, then how far it is off the axis
        const gap = horizontal
            ? Math.max(0, sign > 0 ? r.x - (a.x + a.w) : a.x - (r.x + r.w))
            : Math.max(0, sign > 0 ? r.y - (a.y + a.h) : a.y - (r.y + r.h));
        const off = horizontal
            ? Math.max(0, r.y - c.y, c.y - (r.y + r.h))
            : Math.max(0, r.x - c.x, c.x - (r.x + r.w));
        const score = gap + off * 2 + along * 0.01;
        if (score < bestScore) {
            bestScore = score;
            best = i;
        }
    });
    return best;
}
