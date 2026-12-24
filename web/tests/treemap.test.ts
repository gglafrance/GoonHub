import { describe, expect, test } from 'bun:test';
import {
    MAP_MAX_ZOOM,
    MAP_VIEW_FULL,
    clampMapView,
    neighbourRect,
    raiseSmallValues,
    revealInMapView,
    treemapLayout,
    zoomMapView,
} from '../app/utils/treemap';
import type { TreemapRect } from '../app/utils/treemap';

const area = (r: TreemapRect) => r.w * r.h;

/** Every invariant of the layout: inside the frame, no overlap, proportional areas, no gap. */
function check(values: number[], width: number, height: number) {
    const rects = treemapLayout(values, width, height);
    expect(rects).toHaveLength(values.length);
    const valid = values.map((v) => (Number.isFinite(v) && v > 0 ? v : 0));
    const largest = Math.max(...valid);
    const sum = valid.reduce((s, v) => s + v / largest, 0);
    const eps = 1e-6 * Math.max(width, height);
    rects.forEach((r, i) => {
        for (const n of [r.x, r.y, r.w, r.h]) expect(Number.isFinite(n)).toBe(true);
        expect(r.w).toBeGreaterThanOrEqual(0);
        expect(r.h).toBeGreaterThanOrEqual(0);
        expect(r.x).toBeGreaterThanOrEqual(-eps);
        expect(r.y).toBeGreaterThanOrEqual(-eps);
        expect(r.x + r.w).toBeLessThanOrEqual(width + eps);
        expect(r.y + r.h).toBeLessThanOrEqual(height + eps);
        const want = (valid[i]! / largest / sum) * width * height;
        expect(Math.abs(area(r) - want)).toBeLessThanOrEqual(1e-6 * width * height);
        for (let j = i + 1; j < rects.length; j++) {
            const o = rects[j]!;
            const dx = Math.min(r.x + r.w, o.x + o.w) - Math.max(r.x, o.x);
            const dy = Math.min(r.y + r.h, o.y + o.h) - Math.max(r.y, o.y);
            expect(dx <= eps || dy <= eps).toBe(true);
        }
    });
    if (sum > 0) {
        const covered = rects.reduce((s, r) => s + area(r), 0);
        expect(covered).toBeCloseTo(width * height, 3);
    }
    return rects;
}

describe('treemapLayout', () => {
    test('keeps the order of the values and fills the frame', () => {
        check([6, 6, 4, 3, 2, 2, 1], 600, 400);
        check([1, 100, 10], 300, 900);
        check([5], 640, 360);
        check(Array(120).fill(7), 1280, 700);
    });

    test('random values', () => {
        let seed = 42;
        const random = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
        for (let i = 0; i < 40; i++) {
            const values = Array.from({ length: 1 + Math.floor(random() * 80) }, () =>
                Math.round(random() ** 4 * 50000),
            );
            if (values.some((v) => v > 0))
                check(values, 200 + random() * 1500, 150 + random() * 900);
        }
    });

    test('tiny and huge values', () => {
        check([95000, 1, 1, 1], 1200, 700);
        check([1e12, 1, 1e-6, 500], 1200, 700);
        check([1e308, 1e308, 1e307], 1200, 700);
        check([1e-300, 2e-300], 1200, 700);
        check([3, 2, 1], 0.5, 4000);
    });

    test('values without an area', () => {
        const rects = check([0, 5, -3, NaN, Infinity, 5], 100, 100);
        for (const i of [0, 2, 3, 4]) expect(area(rects[i]!)).toBe(0);
        expect(treemapLayout([], 100, 100)).toEqual([]);
        expect(treemapLayout([1, 2], 0, 100).every((r) => area(r) === 0)).toBe(true);
        expect(treemapLayout([1, 2], NaN, 100).every((r) => area(r) === 0)).toBe(true);
        expect(treemapLayout([0, 0], 100, 100).every((r) => area(r) === 0)).toBe(true);
    });

    test('shapes stay readable', () => {
        const rects = treemapLayout(
            Array.from({ length: 80 }, (_, i) => 1000 / (i + 1)),
            1280,
            700,
        );
        const ratios = rects.map((r) => Math.max(r.w / r.h, r.h / r.w));
        expect(Math.max(...ratios)).toBeLessThan(6);
    });
});

describe('raiseSmallValues', () => {
    test('small values reach the minimum share, the others keep their proportions', () => {
        const out = raiseSmallValues([95000, 50000, 3, 0], 0.01);
        const total = out.reduce((s, v) => s + v, 0);
        expect(out[2]! / total).toBeCloseTo(0.01, 6);
        expect(out[0]! / out[1]!).toBeCloseTo(1.9, 6);
        expect(out[3]).toBe(0);
    });

    test('nothing to raise, many small values', () => {
        expect(raiseSmallValues([3, 2, 1], 0.01)).toEqual([3, 2, 1]);
        expect(raiseSmallValues([], 0.01)).toEqual([]);
        const out = raiseSmallValues([1e6, ...Array(200).fill(1)], 0.01);
        const total = out.reduce((s, v) => s + v, 0);
        expect(out[0]! / total).toBeGreaterThan(0.49);
        expect(out.every((v) => v > 0 && Number.isFinite(v))).toBe(true);
    });
});

describe('map view', () => {
    test('zooming keeps the point under the pointer', () => {
        const view = zoomMapView(MAP_VIEW_FULL, 2, 300, 100, 800, 600);
        expect(view).toEqual({ k: 2, x: -300, y: -100 });
        const again = zoomMapView(view, 1.5, 300, 100, 800, 600);
        // content point (300, 100) is still at (300, 100)
        expect(again.x + 300 * again.k).toBeCloseTo(300, 9);
        expect(again.y + 100 * again.k).toBeCloseTo(100, 9);
    });

    test('the content always covers the frame', () => {
        expect(clampMapView({ k: 0.2, x: 50, y: -900 }, 800, 600)).toEqual({ k: 1, x: 0, y: 0 });
        expect(clampMapView({ k: 2, x: 50, y: -9000 }, 800, 600)).toEqual({ k: 2, x: 0, y: -600 });
        expect(zoomMapView(MAP_VIEW_FULL, 1000, 0, 0, 800, 600).k).toBe(MAP_MAX_ZOOM);
        expect(clampMapView({ k: NaN, x: 0, y: 0 }, 800, 600).k).toBe(1);
    });

    test('revealing a zone moves the view just enough', () => {
        const view = { k: 2, x: 0, y: 0 };
        expect(revealInMapView(view, { x: 10, y: 10, w: 50, h: 50 }, 800, 600)).toEqual(view);
        expect(revealInMapView(view, { x: 500, y: 0, w: 50, h: 50 }, 800, 600).x).toBe(-300);
        expect(
            revealInMapView({ k: 2, x: -400, y: 0 }, { x: 100, y: 0, w: 50, h: 50 }, 800, 600).x,
        ).toBe(-200);
    });
});

describe('neighbourRect', () => {
    // 0 | 1
    //   | 2
    const rects = [
        { x: 0, y: 0, w: 50, h: 100 },
        { x: 50, y: 0, w: 50, h: 40 },
        { x: 50, y: 40, w: 50, h: 60 },
        { x: 0, y: 0, w: 0, h: 0 },
    ];
    test('arrow keys', () => {
        expect(neighbourRect(rects, 0, 'right')).toBe(2);
        expect(neighbourRect(rects, 0, 'left')).toBe(-1);
        expect(neighbourRect(rects, 1, 'left')).toBe(0);
        expect(neighbourRect(rects, 1, 'down')).toBe(2);
        expect(neighbourRect(rects, 2, 'up')).toBe(1);
        expect(neighbourRect(rects, 9, 'up')).toBe(-1);
    });

    test('every zone of a large map can be reached', () => {
        const all = treemapLayout(
            Array.from({ length: 80 }, (_, i) => 1000 / (i + 1)),
            1280,
            700,
        );
        const seen = new Set([0]);
        const queue = [0];
        while (queue.length) {
            const at = queue.pop()!;
            for (const d of ['left', 'right', 'up', 'down'] as const) {
                const next = neighbourRect(all, at, d);
                if (next >= 0 && !seen.has(next)) {
                    seen.add(next);
                    queue.push(next);
                }
            }
        }
        expect(seen.size).toBe(80);
    });
});
