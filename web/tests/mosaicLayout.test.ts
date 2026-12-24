import { describe, expect, test } from 'bun:test';
import {
    MOSAIC_DEFAULT_ASPECT,
    computeMosaicLayout,
    displayedRects,
    fittedArea,
    gridCellRects,
    normalizeMosaicLayout,
    serializeMosaicLayout,
    videoAspect,
    type LayoutRect,
    type MosaicLayout,
} from '../app/utils/mosaicLayout';
import { mosaicGridStyle } from '../app/utils/mosaic';

const GAP = 6;
const EPS = 1e-6;
const LANDSCAPE = 16 / 9;
const PORTRAIT = 9 / 16;

// Deterministic random numbers (mulberry32)
function rng(seed: number) {
    let a = seed >>> 0;
    return () => {
        a = (a + 0x6d2b79f5) >>> 0;
        let t = a;
        t = Math.imul(t ^ (t >>> 15), t | 1);
        t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
        return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
}

const ASPECTS = [16 / 9, 9 / 16, 4 / 3, 3 / 4, 1, 21 / 9, 2 / 3, 1.85, 0.5];

function checkGeometry(layout: MosaicLayout, width: number, height: number, gap: number) {
    const rects = layout.rects;
    for (const r of rects) {
        expect(r.w).toBeGreaterThanOrEqual(0);
        expect(r.h).toBeGreaterThanOrEqual(0);
        expect(r.x).toBeGreaterThanOrEqual(-EPS);
        expect(r.y).toBeGreaterThanOrEqual(-EPS);
        expect(r.x + r.w).toBeLessThanOrEqual(width + 1e-6 * width + EPS);
        expect(r.y + r.h).toBeLessThanOrEqual(height + 1e-6 * height + EPS);
    }
    // no overlap, and at least the gap between two boxes (on one axis)
    for (let i = 0; i < rects.length; i++) {
        for (let j = i + 1; j < rects.length; j++) {
            const a = rects[i]!;
            const b = rects[j]!;
            const apartX = Math.max(b.x - (a.x + a.w), a.x - (b.x + b.w));
            const apartY = Math.max(b.y - (a.y + a.h), a.y - (b.y + b.h));
            expect(Math.max(apartX, apartY)).toBeGreaterThanOrEqual(gap - 1e-6);
        }
    }
}

const gridLayout = (aspects: number[], w: number, h: number, focus = -1) =>
    computeMosaicLayout({ aspects, width: w, height: h, gap: GAP, focus, mode: 'grid' });
const smartLayout = (aspects: number[], w: number, h: number, focus = -1) =>
    computeMosaicLayout({ aspects, width: w, height: h, gap: GAP, focus, mode: 'smart' });

describe('helpers', () => {
    test('aspects and modes', () => {
        expect(videoAspect(1920, 1080)).toBeCloseTo(16 / 9);
        expect(videoAspect(0, 1080)).toBe(MOSAIC_DEFAULT_ASPECT);
        expect(videoAspect(undefined, undefined)).toBe(MOSAIC_DEFAULT_ASPECT);
        expect(normalizeMosaicLayout('grid')).toBe('grid');
        expect(normalizeMosaicLayout('smart')).toBe('smart');
        expect(normalizeMosaicLayout(undefined)).toBe('smart');
        expect(normalizeMosaicLayout('spiral')).toBe('smart');
        // the URL of an unsaved mosaic only says grid (smart is the default)
        expect(serializeMosaicLayout('grid')).toBe('grid');
        expect(serializeMosaicLayout('smart')).toBe('');
    });

    test('fitted area', () => {
        expect(fittedArea({ x: 0, y: 0, w: 160, h: 90 }, 16 / 9)).toBeCloseTo(14400);
        // a portrait video in a landscape box: limited by the height
        expect(fittedArea({ x: 0, y: 0, w: 160, h: 90 }, 9 / 16)).toBeCloseTo(90 * 50.625);
    });

    test('empty and degenerate boxes', () => {
        expect(smartLayout([], 800, 600).rects).toEqual([]);
        const zero = smartLayout([LANDSCAPE, PORTRAIT], 0, 0);
        expect(zero.rects).toHaveLength(2);
        const invalid = smartLayout([NaN, -1, Infinity], 900, 600);
        expect(invalid.rects).toHaveLength(3);
        checkGeometry(invalid, 900, 600, GAP);
    });
});

describe('grid cells', () => {
    test('match the CSS grid of mosaicGridStyle', () => {
        for (const [n, w, h] of [
            [4, 1200, 700],
            [7, 1200, 700],
            [5, 400, 800],
        ] as const) {
            const style = mosaicGridStyle(n, -1, w, h);
            const cols = style.columns.match(/repeat\((\d+)/)![1];
            const rects = gridCellRects(n, -1, w, h, GAP);
            const distinctX = new Set(rects.map((r) => Math.round(r.x)));
            expect(distinctX.size).toBe(Math.min(n, Number(cols)));
        }
    });

    test('focus: the big cell beside a strip (wide) or above it (tall)', () => {
        const wide = gridCellRects(5, 2, 1600, 900, GAP);
        expect(wide[2]!.h).toBeCloseTo(900);
        expect(wide[2]!.x).toBe(0);
        expect(wide[0]!.x).toBeGreaterThan(wide[2]!.w);
        const tall = gridCellRects(5, 0, 400, 900, GAP);
        expect(tall[0]!.w).toBeCloseTo(400);
        expect(tall[1]!.y).toBeGreaterThan(tall[0]!.h);
    });
});

describe('smart layout', () => {
    test('one tile fills the box at its aspect ratio', () => {
        const l = smartLayout([PORTRAIT], 1200, 800);
        const r = l.rects[0]!;
        expect(r.h).toBeCloseTo(800);
        expect(r.w).toBeCloseTo(450);
        expect(r.x).toBeCloseTo(375); // centered
    });

    test('portrait videos in a wide box sit side by side', () => {
        const aspects = [PORTRAIT, PORTRAIT, PORTRAIT];
        const smart = smartLayout(aspects, 1600, 900);
        const grid = gridLayout(aspects, 1600, 900);
        checkGeometry(smart, 1600, 900, GAP);
        expect(smart.minArea).toBeGreaterThan(grid.minArea * 1.2);
        // one row: same top for all
        expect(new Set(smart.rects.map((r) => Math.round(r.y))).size).toBe(1);
    });

    test('landscape videos on a phone held upright stack in a column', () => {
        const aspects = [LANDSCAPE, LANDSCAPE, LANDSCAPE];
        const smart = smartLayout(aspects, 390, 700);
        checkGeometry(smart, 390, 700, GAP);
        expect(new Set(smart.rects.map((r) => Math.round(r.x))).size).toBe(1);
        expect(smart.minArea).toBeGreaterThanOrEqual(gridLayout(aspects, 390, 700).minArea - EPS);
    });

    test('portrait and landscape mix: no letterbox waste in the boxes', () => {
        const aspects = [LANDSCAPE, PORTRAIT, LANDSCAPE, PORTRAIT];
        const smart = smartLayout(aspects, 1600, 900);
        checkGeometry(smart, 1600, 900, GAP);
        expect(smart.kind).not.toBe('grid');
        // a justified box is exactly its video
        smart.rects.forEach((r, i) => {
            expect(r.w / r.h).toBeCloseTo(aspects[i]!, 5);
        });
        expect(smart.minArea).toBeGreaterThan(gridLayout(aspects, 1600, 900).minArea);
    });

    test('keeps the user order when reordering gains nothing', () => {
        const aspects = [LANDSCAPE, LANDSCAPE, LANDSCAPE, LANDSCAPE];
        const smart = smartLayout(aspects, 1600, 900);
        const centers = smart.rects.map((r) => [r.x + r.w / 2, r.y + r.h / 2] as const);
        // reading order (top to bottom, left to right) is the tile order
        const reading = [...centers.keys()].sort(
            (a, b) => centers[a]![1] - centers[b]![1] || centers[a]![0] - centers[b]![0],
        );
        expect(reading).toEqual([0, 1, 2, 3]);
    });

    test('never worse than the grid, always inside the box without overlap', () => {
        const rand = rng(42);
        const boxes: [number, number][] = [
            [1600, 900],
            [1280, 1000],
            [390, 760],
            [760, 390],
            [3000, 400],
            [300, 2000],
            [1920, 1080],
            [500, 500],
        ];
        for (let iter = 0; iter < 400; iter++) {
            const n = 1 + Math.floor(rand() * 9);
            const aspects = Array.from({ length: n }, () =>
                rand() < 0.7 ? ASPECTS[Math.floor(rand() * ASPECTS.length)]! : 0.4 + rand() * 2.6,
            );
            const [w, h] = boxes[iter % boxes.length]!;
            const focus = iter % 3 === 0 ? Math.floor(rand() * n) : -1;
            const smart = smartLayout(aspects, w, h, focus);
            const grid = gridLayout(aspects, w, h, focus);
            checkGeometry(smart, w, h, GAP);
            checkGeometry(grid, w, h, GAP);
            expect(smart.rects).toHaveLength(n);
            expect(smart.minArea).toBeGreaterThanOrEqual(grid.minArea * (1 - 1e-9) - EPS);
            if (focus >= 0 && n >= 2) {
                // the big video is at least as big as in the grid focus layout
                expect(smart.focusArea).toBeGreaterThanOrEqual(grid.focusArea * (1 - 1e-9) - EPS);
            }
        }
    });

    test('1 to 9 tiles, extreme box ratios', () => {
        for (let n = 1; n <= 9; n++) {
            for (const [w, h] of [
                [4000, 300],
                [300, 4000],
                [1000, 1000],
            ] as const) {
                const aspects = Array.from({ length: n }, (_, i) => (i % 2 ? PORTRAIT : LANDSCAPE));
                const smart = smartLayout(aspects, w, h);
                checkGeometry(smart, w, h, GAP);
                expect(smart.minArea).toBeGreaterThan(0);
                expect(smart.minArea).toBeGreaterThanOrEqual(
                    gridLayout(aspects, w, h).minArea - EPS,
                );
            }
        }
    });

    test('focused tile: priority and the others as big as possible', () => {
        const aspects = [LANDSCAPE, PORTRAIT, LANDSCAPE, PORTRAIT, LANDSCAPE];
        for (const [w, h] of [
            [1600, 900],
            [390, 760],
        ] as const) {
            for (let f = 0; f < aspects.length; f++) {
                const smart = smartLayout(aspects, w, h, f);
                const grid = gridLayout(aspects, w, h, f);
                checkGeometry(smart, w, h, GAP);
                expect(smart.focusArea).toBeGreaterThanOrEqual(grid.focusArea - EPS);
                expect(smart.minArea).toBeGreaterThanOrEqual(grid.minArea - EPS);
                // the big tile is the biggest
                const shown = displayedRects(smart, aspects).map((r) => r.w * r.h);
                expect(Math.max(...shown)).toBeCloseTo(shown[f]!, 3);
            }
        }
    });

    test('gap respected with a large gap', () => {
        const aspects = [LANDSCAPE, PORTRAIT, 1, 4 / 3];
        const smart = computeMosaicLayout({ aspects, width: 1000, height: 700, gap: 40 });
        checkGeometry(smart, 1000, 700, 40);
    });

    test('compute time stays well under a few ms', () => {
        const rand = rng(7);
        const runs = 200;
        const inputs = Array.from({ length: runs }, () => ({
            aspects: Array.from({ length: 9 }, () => ASPECTS[Math.floor(rand() * ASPECTS.length)]!),
            focus: rand() < 0.5 ? Math.floor(rand() * 9) : -1,
        }));
        const times = inputs.map((input) => {
            const t0 = performance.now();
            computeMosaicLayout({ ...input, width: 1600, height: 900, gap: GAP });
            return performance.now() - t0;
        });
        // The median: a few pauses of a busy machine do not count
        const median = times.sort((a, b) => a - b)[runs / 2]!;
        expect(median).toBeLessThan(5);
    });
});

// Rects are plain numbers (serializable for the style bindings)
test('rects are finite', () => {
    const l: LayoutRect[] = smartLayout([LANDSCAPE, PORTRAIT, 1], 800, 600, 1).rects;
    for (const r of l) for (const v of [r.x, r.y, r.w, r.h]) expect(Number.isFinite(v)).toBe(true);
});
