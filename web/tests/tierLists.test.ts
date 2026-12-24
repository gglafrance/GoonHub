import { describe, expect, test } from 'bun:test';
import type { Tier, TierListItem, TierMove } from '../app/types/tierLists';
import type { PermissionName } from '../app/types/permissions';
import {
    applyPlacements,
    itemsByTier,
    keyboardMove,
    moveItems,
    newTier,
    normalizedShares,
    refreshSummary,
    selectableTierListVisibilities,
    tierOfDigit,
    tiersProblem,
    tierTextColor,
} from '../app/utils/tierLists';

const tier = (key: string, fields: Partial<Tier> = {}): Tier => ({
    key,
    name: key.toUpperCase(),
    color: '#ff7f7f',
    share: 10,
    min_rating: null,
    ...fields,
});
const tiers = [tier('s'), tier('a'), tier('b')];
const item = (id: number, key: string, manual = false) =>
    ({ type: 'scene', id, name: `Item ${id}`, tier: key, manual }) as TierListItem;
const items = [item(1, 's'), item(2, 's'), item(3, 'a'), item(4, ''), item(5, '')];
const placed = (list: readonly TierListItem[]) =>
    Object.fromEntries(
        [...itemsByTier(tiers, list)].map(([key, group]) => [key, group.map((i) => i.id)]),
    );

describe('moves', () => {
    test('put items before another one, by hand', () => {
        const next = moveItems(items, [4], 's', 2);
        expect(placed(next)).toEqual({ s: [1, 4, 2], a: [3], b: [], '': [5] });
        expect(next.find((i) => i.id === 4)!.manual).toBe(true);
        expect(next.find((i) => i.id === 2)!.manual).toBe(false);
    });

    test('go to the end of the tier without a place', () => {
        expect(placed(moveItems(items, [4, 1], 'a', 0)).a).toEqual([3, 4, 1]);
        expect(placed(moveItems(items, [4], 'b', 0)).b).toEqual([4]);
        expect(placed(moveItems(items, [1], '', 0))['']).toEqual([4, 5, 1]);
        // The item to go before left the tier meanwhile
        expect(placed(moveItems(items, [4], 'a', 1)).a).toEqual([3, 4]);
    });

    test('dropped on a moved item, take its place', () => {
        expect(placed(moveItems(items, [1], 's', 1)).s).toEqual([1, 2]);
        expect(placed(moveItems(items, [4, 1], 's', 1)).s).toEqual([4, 1, 2]);
    });

    test('ignore unknown items', () => {
        expect(moveItems(items, [99], 's', 0)).toEqual(items);
    });
});

describe('placements of the server', () => {
    test('give the order and the tiers', () => {
        const next = applyPlacements(items, [
            { id: 5, tier: 's', manual: true },
            { id: 1, tier: 's', manual: false },
            { id: 2, tier: 'a', manual: false },
            { id: 3, tier: 'a', manual: false },
            // not shown to me at the moment
            { id: 77, tier: 'a', manual: false },
            { id: 4, tier: '', manual: false },
        ]);
        expect(placed(next!)).toEqual({ s: [5, 1], a: [2, 3], b: [], '': [4] });
        expect(next!.find((i) => i.id === 5)!.manual).toBe(true);
    });

    test('ask for a reload when an item is missing', () => {
        expect(applyPlacements(items, [{ id: 1, tier: 's', manual: false }])).toBeNull();
    });
});

describe('keyboard', () => {
    const go = (id: number, direction: 'left' | 'right' | 'up' | 'down') =>
        keyboardMove(tiers, items, id, direction);

    test('moves along the tier', () => {
        expect(go(2, 'left')).toEqual({ tier: 's', beforeId: 1 });
        expect(go(1, 'right')).toEqual({ tier: 's', beforeId: 0 });
        expect(go(1, 'left')).toBeNull();
        expect(go(2, 'right')).toBeNull();
    });

    test('moves to the tier above or below, the tray last', () => {
        expect(go(1, 'up')).toBeNull();
        expect(go(1, 'down')).toEqual({ tier: 'a', beforeId: 3 });
        expect(go(2, 'down')).toEqual({ tier: 'a', beforeId: 0 });
        expect(go(4, 'up')).toEqual({ tier: 'b', beforeId: 0 });
        expect(go(4, 'down')).toBeNull();
    });

    test('digits name the tiers', () => {
        expect(tierOfDigit(tiers, '1')).toBe('s');
        expect(tierOfDigit(tiers, '3')).toBe('b');
        expect(tierOfDigit(tiers, '4')).toBeUndefined();
        expect(tierOfDigit(tiers, '0')).toBe('');
        expect(tierOfDigit(tiers, 'x')).toBeUndefined();
    });
});

describe('tiers', () => {
    test('an item of a removed tier is not placed anymore', () => {
        expect(placed([item(1, 'gone')])['']).toEqual([1]);
    });

    test('need a name and usable boundaries', () => {
        expect(tiersProblem(tiers, 'share')).toBe('');
        expect(tiersProblem([], 'share')).not.toBe('');
        expect(tiersProblem([tier('s', { name: ' ' })], 'share')).not.toBe('');
        expect(tiersProblem([tier('s', { share: 0 })], 'share')).not.toBe('');
        expect(tiersProblem([tier('s', { share: 101 })], 'share')).not.toBe('');
        const by = (...ratings: (number | null)[]) =>
            tiersProblem(
                ratings.map((min_rating, i) => tier(String(i), { min_rating })),
                'rating',
            );
        expect(by(1700, 1500, null)).toBe('');
        expect(by(1500, 1500, null)).not.toBe('');
        expect(by(1500, 1700)).not.toBe('');
        expect(by(null, null)).not.toBe('');
    });

    test('shares are parts of their sum', () => {
        expect(normalizedShares([tier('s', { share: 1 }), tier('a', { share: 3 })])).toEqual([
            25, 75,
        ]);
        expect(normalizedShares([tier('s', { share: 0 })])).toEqual([0]);
    });

    test('a new tier takes a free letter and color', () => {
        const t = newTier(tiers);
        expect(t.key).toBe('');
        expect(t.name).toBe('C');
        expect(t.color).not.toBe('#ff7f7f');
    });

    test('the text stays readable on any color', () => {
        expect(tierTextColor('#ffdf7f')).toBe('#111111');
        expect(tierTextColor('#101050')).toBe('#ffffff');
    });
});

test('a refresh is summed up', () => {
    const move = (fields: Partial<TierMove>) =>
        ({ from: '', to: 's', added: false, removed: false, ...fields }) as TierMove;
    expect(refreshSummary([])).toBe('Nothing to change');
    expect(
        refreshSummary([move({ added: true }), move({}), move({}), move({ removed: true })]),
    ).toBe('1 added, 2 moved, 1 removed');
});

test('audiences follow the permissions, the current one stays', () => {
    const with_ =
        (...granted: PermissionName[]) =>
        (p: PermissionName) =>
            granted.includes(p);
    const values = (has: (p: PermissionName) => boolean, current?: string) =>
        selectableTierListVisibilities(has, current).map((o) => o.value);
    expect(values(with_())).toEqual(['private']);
    expect(values(with_('playlists:publish'))).toEqual(['private']);
    expect(values(with_('tier_lists:share'))).toEqual([
        'private',
        'friends',
        'mutuals',
        'followers',
    ]);
    expect(values(with_(), 'public')).toEqual(['private', 'public']);
    expect(values(with_('tier_lists:share', 'tier_lists:publish'))).toHaveLength(5);
});
