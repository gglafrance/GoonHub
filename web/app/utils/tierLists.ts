// Tier lists (docs/TIER_LISTS.md): the items per tier, the moves shown before the server
// confirms them, the boundaries, the keys. Pure functions, tests in web/tests/tierLists.test.ts.
import type { Tier, TierAutoBy, TierListItem, TierMove, TierPlacement } from '~/types/tierLists';
import type { PermissionName } from '~/types/permissions';
import type { PlaylistVisibility } from '~/types/playlist';
import { PLAYLIST_VISIBILITIES } from './playlistVisibility';
import type { PlaylistVisibilityOption } from './playlistVisibility';

/** SSE event of a change of one of my lists (any tab or device). */
export const TIER_LIST_CHANGED_EVENT = 'tier_list:changed';

export const TIER_NAME_MAX = 40;
export const TIER_LIST_NAME_MAX = 120;
export const TIER_LIST_DESCRIPTION_MAX = 2000;

/** Colors offered for the tiers (data of the lists, not colors of the interface). */
export const TIER_COLORS = [
    '#ff7f7f',
    '#ffbf7f',
    '#ffdf7f',
    '#ffff7f',
    '#bfe07f',
    '#7fff7f',
    '#7fffff',
    '#7fbfff',
    '#7f7fff',
    '#ff7fff',
    '#bf7fbf',
    '#c0c0c0',
] as const;

/** Black or white, the one that reads best on a tier color. */
export function tierTextColor(hex: string): string {
    const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(hex);
    if (!m) return '#ffffff';
    const [r, g, b] = m.slice(1).map((v) => {
        const c = parseInt(v, 16) / 255;
        return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    }) as [number, number, number];
    return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.179 ? '#111111' : '#ffffff';
}

/** The items of each tier in order; the tray under ''. */
export function itemsByTier(
    tiers: readonly Tier[],
    items: readonly TierListItem[],
): Map<string, TierListItem[]> {
    const out = new Map<string, TierListItem[]>([['', []]]);
    for (const t of tiers) out.set(t.key, []);
    // An item of a tier that is gone is not placed anymore
    for (const item of items) (out.get(item.tier) ?? out.get('')!).push(item);
    return out;
}

/** Puts items in a tier before another one (0: at the end), as the server does. */
export function moveItems(
    items: readonly TierListItem[],
    ids: readonly number[],
    tier: string,
    beforeId: number,
): TierListItem[] {
    const moving = ids
        .map((id) => items.find((i) => i.id === id))
        .filter((i): i is TierListItem => !!i)
        .map((i) => ({ ...i, tier, manual: true }));
    const moved = new Set(moving.map((i) => i.id));
    let before = beforeId;
    if (moved.has(before)) {
        // Dropped on a moved item: the place is the next one of its tier that stays
        const at = items.findIndex((i) => i.id === before);
        before =
            items.slice(at + 1).find((i) => i.tier === items[at]!.tier && !moved.has(i.id))?.id ??
            0;
    }
    const rest = items.filter((i) => !moved.has(i.id));
    let at = before ? rest.findIndex((i) => i.id === before && i.tier === tier) : -1;
    if (at < 0) {
        at = rest.length;
        for (let i = rest.length - 1; i >= 0; i--) {
            if (rest[i]!.tier === tier) {
                at = i + 1;
                break;
            }
        }
    }
    return [...rest.slice(0, at), ...moving, ...rest.slice(at)];
}

/** Applies the placements the server answered; null when an item is not known here. */
export function applyPlacements(
    items: readonly TierListItem[],
    placements: readonly TierPlacement[],
): TierListItem[] | null {
    const byId = new Map(items.map((i) => [i.id, i]));
    const out: TierListItem[] = [];
    for (const p of placements) {
        const item = byId.get(p.id);
        // Items of the list the user cannot see at the moment are not in `items`
        if (item) out.push({ ...item, tier: p.tier, manual: p.manual });
    }
    return out.length === items.length ? out : null;
}

export type TierDirection = 'left' | 'right' | 'up' | 'down';

/**
 * Where a keyboard move sends an item: along its tier, or to the same place of the tier above
 * or below (the tray comes last). Null when it is at the edge.
 */
export function keyboardMove(
    tiers: readonly Tier[],
    items: readonly TierListItem[],
    id: number,
    direction: TierDirection,
): { tier: string; beforeId: number } | null {
    const groups = itemsByTier(tiers, items);
    const order = [...tiers.map((t) => t.key), ''];
    const row = order.findIndex((key) => groups.get(key)!.some((i) => i.id === id));
    if (row < 0) return null;
    const tier = order[row]!;
    const list = groups.get(tier)!;
    const at = list.findIndex((i) => i.id === id);
    if (direction === 'left') return at > 0 ? { tier, beforeId: list[at - 1]!.id } : null;
    if (direction === 'right') {
        return at < list.length - 1 ? { tier, beforeId: list[at + 2]?.id ?? 0 } : null;
    }
    const target = order[row + (direction === 'up' ? -1 : 1)];
    if (target === undefined) return null;
    return { tier: target, beforeId: groups.get(target)![at]?.id ?? 0 };
}

/** The tier of a digit key: 1 is the first tier, 0 the tray; undefined for none. */
export function tierOfDigit(tiers: readonly Tier[], key: string): string | undefined {
    if (key === '0') return '';
    return /^[1-9]$/.test(key) ? tiers[Number(key) - 1]?.key : undefined;
}

/**
 * The tier of a key press: a digit (tierOfDigit), or the letter of a tier whose name is that one
 * letter (S, A, B...). Undefined for none.
 */
export function tierOfKey(tiers: readonly Tier[], key: string): string | undefined {
    if (/^\d$/.test(key)) return tierOfDigit(tiers, key);
    if ([...key].length !== 1 || !key.trim()) return undefined;
    const letter = key.toUpperCase();
    return tiers.find((t) => t.name.trim().toUpperCase() === letter)?.key;
}

/** A new tier, after the given ones: the server gives it a key. */
export function newTier(tiers: readonly Tier[]): Tier {
    const letters = 'SABCDEFGHIJKLMNOPQRTUVWXYZ';
    const used = new Set(tiers.map((t) => t.name.toUpperCase()));
    const name = [...letters].find((l) => !used.has(l)) ?? `Tier ${tiers.length + 1}`;
    const usedColors = new Set(tiers.map((t) => t.color.toLowerCase()));
    const color = TIER_COLORS.find((c) => !usedColors.has(c)) ?? TIER_COLORS[0];
    return { key: '', name, color, share: 10, min_rating: null };
}

/** What is wrong with the tiers of a form, '' when they can be saved. */
export function tiersProblem(tiers: readonly Tier[], autoBy: TierAutoBy): string {
    if (tiers.length === 0) return 'A list needs at least one tier.';
    if (tiers.some((t) => !t.name.trim())) return 'Every tier needs a name.';
    if (autoBy === 'share') {
        if (tiers.some((t) => !(t.share >= 0 && t.share <= 100))) {
            return 'A share is between 0 and 100%.';
        }
        if (tiers.every((t) => t.share <= 0)) return 'At least one tier needs a share.';
        return '';
    }
    let last = Infinity;
    for (const t of tiers) {
        const min = t.min_rating ?? -Infinity;
        if (min >= last) return 'The lowest rating goes down from one tier to the next.';
        last = min;
    }
    return '';
}

/** The parts of a list in percent, whatever the shares add up to. */
export function normalizedShares(tiers: readonly Tier[]): number[] {
    const total = tiers.reduce((n, t) => n + Math.max(0, t.share), 0);
    return tiers.map((t) => (total > 0 ? (Math.max(0, t.share) / total) * 100 : 0));
}

/** What a refresh changes: "3 added, 5 moved, 1 removed". */
export function refreshSummary(moves: readonly TierMove[]): string {
    const added = moves.filter((m) => m.added).length;
    const removed = moves.filter((m) => m.removed).length;
    const moved = moves.length - added - removed;
    const parts = [
        added ? `${added} added` : '',
        moved ? `${moved} moved` : '',
        removed ? `${removed} removed` : '',
    ].filter(Boolean);
    return parts.join(', ') || 'Nothing to change';
}

/** Name of a tier for a move ('': the tray). */
export function tierLabel(tiers: readonly Tier[], key: string): string {
    return key === '' ? 'Not placed' : (tiers.find((t) => t.key === key)?.name ?? '?');
}

const TIER_LIST_AUDIENCE: Partial<Record<PlaylistVisibility, string>> = {
    private: 'Only you',
    public: 'Every user of the server',
};

/** The audiences a user may choose for a list, plus the current one. */
export function selectableTierListVisibilities(
    has: (permission: PermissionName) => boolean,
    current?: string,
): PlaylistVisibilityOption[] {
    return PLAYLIST_VISIBILITIES.map((o) => ({
        ...o,
        description: TIER_LIST_AUDIENCE[o.value] ?? o.description,
        permission: (o.value === 'private'
            ? ''
            : o.value === 'public'
              ? 'tier_lists:publish'
              : 'tier_lists:share') as PermissionName | '',
    })).filter((o) => o.permission === '' || has(o.permission) || o.value === current);
}
