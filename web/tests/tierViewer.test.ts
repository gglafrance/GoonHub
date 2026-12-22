import { describe, expect, test } from 'bun:test';
import type { SceneListItem } from '../app/types/scene';
import type { Tier, TierListItem } from '../app/types/tierLists';
import { tierOfKey } from '../app/utils/tierLists';
import {
    bestVideos,
    parseScope,
    scopeIds,
    scopeQuery,
    stepInSequence,
    tierCardBox,
    tierItemSources,
    tierOrder,
    tierPlace,
    tierShares,
    viewerKeyAction,
} from '../app/utils/tierViewer';

const tier = (key: string, name = key.toUpperCase()): Tier => ({
    key,
    name,
    color: '#ff7f7f',
    share: 10,
    min_rating: null,
});
const tiers = [tier('s'), tier('a'), tier('x9', 'F')];
const item = (id: number, key: string, type = 'scene') =>
    ({ type, id, name: `Item ${id}`, tier: key }) as TierListItem;
// Not in tier order on purpose
const items = [item(4, ''), item(3, 'a'), item(1, 's'), item(2, 's')];

describe('cards', () => {
    test('keep the format of the video', () => {
        expect(tierCardBox({ type: 'scene', width: 1920, height: 1080 }).ratio).toBeCloseTo(16 / 9);
        const portrait = tierCardBox({ type: 'scene', width: 1080, height: 1920 });
        expect(portrait).toEqual({ ratio: 9 / 16, width: 0.75 });
        expect(tierCardBox({ type: 'marker' }).ratio).toBeCloseTo(16 / 9);
        expect(tierCardBox({ type: 'scene', width: 4000, height: 100 })).toEqual({
            ratio: 2.4,
            width: 2,
        });
        expect(tierCardBox({ type: 'actor' }).ratio).toBe(3 / 4);
    });
});

describe('order of the viewer', () => {
    test('goes tier after tier, the tray only while browsing', () => {
        expect(tierOrder(tiers, items, true).map((i) => i.id)).toEqual([1, 2, 3, 4]);
        expect(scopeIds({ kind: 'browse' }, tiers, items)).toEqual([1, 2, 3, 4]);
        expect(scopeIds({ kind: 'all' }, tiers, items)).toEqual([1, 2, 3]);
        expect(scopeIds({ kind: 'tier', tier: 's' }, tiers, items)).toEqual([1, 2]);
    });
    test('the scope goes through the URL', () => {
        for (const scope of [
            { kind: 'browse' },
            { kind: 'all' },
            { kind: 'tier', tier: 'x9' },
        ] as const) {
            expect(parseScope(scopeQuery(scope), tiers)).toEqual(scope);
        }
        expect(parseScope('tier-gone', tiers)).toEqual({ kind: 'browse' });
    });
    test('steps over what left the list and stops at the edges', () => {
        const known = (id: number) => id !== 2;
        expect(stepInSequence([1, 2, 3], known, 1, 1)).toBe(3);
        expect(stepInSequence([1, 2, 3], known, 3, -1)).toBe(1);
        expect(stepInSequence([1, 2, 3], known, 3, 1)).toBe(0);
        expect(stepInSequence([1, 2, 3], known, 1, -1)).toBe(0);
        expect(stepInSequence([2, 3], known, 9, 1)).toBe(3);
    });
    test('says where an item stands', () => {
        expect(tierPlace(tiers, items, 3)).toEqual({
            tier: tiers[1]!,
            place: 1,
            of: 1,
            overall: 3,
            placed: 3,
        });
        expect(tierPlace(tiers, items, 4)).toMatchObject({ tier: null, overall: 0 });
        expect(tierPlace(tiers, items, 9)).toBeNull();
    });
});

describe('keys', () => {
    test('the letter or the number of a tier moves there', () => {
        expect(tierOfKey(tiers, 'S')).toBe('s');
        expect(tierOfKey(tiers, 'a')).toBe('a');
        expect(tierOfKey(tiers, '2')).toBe('a');
        expect(tierOfKey(tiers, '0')).toBe('');
        expect(tierOfKey(tiers, 'z')).toBeUndefined();
        expect(tierOfKey(tiers, ' ')).toBeUndefined();
        expect(tierOfKey(tiers, 'Enter')).toBeUndefined();
    });
    test('a tier wins over the other shortcuts, only for who can move the items', () => {
        expect(viewerKeyAction({ key: 'f' }, tiers)).toEqual({ kind: 'tier', tier: 'x9' });
        expect(viewerKeyAction({ key: 'f' }, [])).toEqual({ kind: 'fullscreen' });
        expect(viewerKeyAction({ key: 's' }, [])).toBeNull();
        expect(viewerKeyAction({ key: 's', ctrlKey: true }, tiers)).toBeNull();
        expect(viewerKeyAction({ key: 'ArrowDown' }, tiers)).toEqual({ kind: 'step', step: 1 });
        expect(viewerKeyAction({ key: 'Escape' }, tiers)).toEqual({ kind: 'close' });
    });
});

test('the best videos: the rated ones, then the most viewed', () => {
    const scene = (id: number) => ({ id }) as SceneListItem;
    const found = bestVideos(
        [scene(5), scene(2), scene(1)],
        { '5': 5, '2': 3 },
        [scene(2), scene(9), scene(8)],
        3,
    );
    expect(found.map((s) => s.id)).toEqual([5, 2, 9]);
});

test('the mosaic plays videos and markers only', () => {
    expect(tierItemSources([item(1, 's'), item(2, 's', 'marker'), item(3, 's', 'actor')])).toEqual([
        { kind: 'scene', sceneId: 1 },
        { kind: 'marker', markerId: 2 },
    ]);
});

test('the shares of the tiers leave out the tray and the empty ones', () => {
    expect(tierShares(tiers, { s: 1, a: 3, '': 10 })).toEqual([
        { tier: tiers[0]!, count: 1, percent: 25 },
        { tier: tiers[1]!, count: 3, percent: 75 },
    ]);
    expect(tierShares(tiers, {})).toEqual([]);
});
