import { describe, expect, test } from 'bun:test';
import type { Tier, TierListItem } from '../app/types/tierLists';
import { coverCrop, tierImageFileName, tierImageLayout } from '../app/utils/tierListImage';

const tiers = ['s', 'a'].map((key) => ({ key, name: key, color: '#ffffff' }) as Tier);
const items = (n: number, tier: string, from = 1) =>
    Array.from({ length: n }, (_, i) => ({ id: from + i, tier }) as TierListItem);

describe('image layout', () => {
    test('wraps the items inside the width, without overlap between tiers', () => {
        const l = tierImageLayout('scene', tiers, [...items(20, 's'), ...items(1, 'a', 100)], 1280);
        expect(l.rows.map((r) => r.items.length)).toEqual([20, 1]);
        for (const row of l.rows) {
            for (const c of row.items) {
                expect(c.x + c.w).toBeLessThanOrEqual(1280);
                expect(c.y).toBeGreaterThanOrEqual(row.y);
                expect(c.y + c.h).toBeLessThanOrEqual(row.y + row.height);
            }
        }
        expect(l.rows[1]!.y).toBeGreaterThanOrEqual(l.rows[0]!.y + l.rows[0]!.height);
        expect(l.scale).toBe(1);
    });

    test('leaves out the items not placed, keeps the empty tiers', () => {
        const l = tierImageLayout('actor', tiers, items(5, ''), 1280);
        expect(l.rows.map((r) => r.items.length)).toEqual([0, 0]);
        expect(l.rows[1]!.height).toBeGreaterThan(0);
    });

    test('a very long list is scaled to a canvas browsers accept', () => {
        const l = tierImageLayout('scene', tiers, items(2000, 's'), 1280);
        expect(l.scale).toBeLessThan(1);
        expect(l.height * l.scale).toBeLessThanOrEqual(16384);
        expect(l.width * l.height * l.scale ** 2).toBeLessThanOrEqual(16_777_216);
    });
});

test('a picture fills its box from the center', () => {
    expect(coverCrop(200, 100, 50, 50)).toEqual({ sx: 50, sy: 0, sw: 100, sh: 100 });
    expect(coverCrop(100, 200, 100, 100)).toEqual({ sx: 0, sy: 50, sw: 100, sh: 100 });
});

test('file names are safe', () => {
    expect(tierImageFileName('Best of 2026 / été')).toBe('best-of-2026-ete.png');
    expect(tierImageFileName('???')).toBe('tier-list.png');
});
