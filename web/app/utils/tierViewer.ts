// The cards and the viewer of a tier list (docs/TIER_LISTS.md, "Cards" and "Viewer"): sizes,
// play order, ranks, keys. Pure functions, tests in web/tests/tierViewer.test.ts.
import type { SceneListItem } from '~/types/scene';
import type { Tier, TierListItem } from '~/types/tierLists';
import type { MosaicSource } from './mosaic';
import { itemsByTier, tierOfKey } from './tierLists';

export type TierCardSize = 'sm' | 'md' | 'lg';

export const TIER_CARD_SIZES: { value: TierCardSize; label: string }[] = [
    { value: 'sm', label: 'Small' },
    { value: 'md', label: 'Medium' },
    { value: 'lg', label: 'Large' },
];

/**
 * The picture box of a card: its aspect ratio (the one of the video, so that nothing is
 * cropped) and its width as a multiple of the row height. A portrait video is narrower and
 * taller than a landscape one, so that both take about the same room.
 */
export function tierCardBox(item: Pick<TierListItem, 'type' | 'width' | 'height'>): {
    ratio: number;
    width: number;
} {
    if (item.type === 'actor') return { ratio: 3 / 4, width: 0.95 };
    if (item.type === 'studio') return { ratio: 16 / 10, width: 1.4 };
    const known = item.width && item.height ? item.width / item.height : 16 / 9;
    const ratio = Math.min(2.4, Math.max(0.5, known));
    return { ratio, width: ratio >= 1 ? Math.min(ratio, 2) : 0.75 };
}

/** The items in tier order, the tray last when asked for. */
export function tierOrder(
    tiers: readonly Tier[],
    items: readonly TierListItem[],
    tray: boolean,
): TierListItem[] {
    const groups = itemsByTier(tiers, items);
    return [...tiers.map((t) => t.key), ...(tray ? [''] : [])].flatMap((k) => groups.get(k) ?? []);
}

/** What the viewer goes through: everything, only what is placed, or one tier (its key). */
export type ViewerScope = { kind: 'browse' } | { kind: 'all' } | { kind: 'tier'; tier: string };

/** The `play` query of a scope ('' for browse), and back. */
export const scopeQuery = (scope: ViewerScope): string =>
    scope.kind === 'browse' ? '' : scope.kind === 'all' ? 'all' : `tier-${scope.tier}`;

export function parseScope(raw: string, tiers: readonly Tier[]): ViewerScope {
    if (raw === 'all') return { kind: 'all' };
    const tier = raw.startsWith('tier-') ? raw.slice(5) : null;
    return tier && tiers.some((t) => t.key === tier) ? { kind: 'tier', tier } : { kind: 'browse' };
}

/** The ids of a scope, in order. */
export function scopeIds(
    scope: ViewerScope,
    tiers: readonly Tier[],
    items: readonly TierListItem[],
): number[] {
    if (scope.kind === 'tier') {
        return items.filter((i) => i.tier === scope.tier).map((i) => i.id);
    }
    return tierOrder(tiers, items, scope.kind === 'browse').map((i) => i.id);
}

/**
 * The id `step` places away in a sequence, going past the ids that left the list; 0 at the
 * edge. The sequence is the one of when the viewer opened: an item moved to another tier from
 * the viewer does not take the user there.
 */
export function stepInSequence(
    sequence: readonly number[],
    known: (id: number) => boolean,
    current: number,
    step: 1 | -1,
): number {
    const at = sequence.indexOf(current);
    if (at < 0) return sequence.find(known) ?? 0;
    for (let i = at + step; i >= 0 && i < sequence.length; i += step) {
        if (known(sequence[i]!)) return sequence[i]!;
    }
    return 0;
}

export interface TierPlace {
    /** Null in the tray */
    tier: Tier | null;
    /** Place in the tier, from 1 */
    place: number;
    /** Items of the tier */
    of: number;
    /** Place among all the placed items, from 1; 0 in the tray */
    overall: number;
    placed: number;
}

/** Where an item stands in its list. */
export function tierPlace(
    tiers: readonly Tier[],
    items: readonly TierListItem[],
    id: number,
): TierPlace | null {
    const item = items.find((i) => i.id === id);
    if (!item) return null;
    const ordered = tierOrder(tiers, items, false);
    const group = itemsByTier(tiers, items);
    const tier = tiers.find((t) => t.key === item.tier) ?? null;
    const row = group.get(tier?.key ?? '') ?? [];
    return {
        tier,
        place: row.findIndex((i) => i.id === id) + 1,
        of: row.length,
        overall: ordered.findIndex((i) => i.id === id) + 1,
        placed: ordered.length,
    };
}

/** What the mosaic plays for some items (nothing for actors and studios). */
export function tierItemSources(items: readonly TierListItem[]): MosaicSource[] {
    return items.flatMap((i): MosaicSource[] => {
        if (i.type === 'scene') return [{ kind: 'scene', sceneId: i.id }];
        return i.type === 'marker' ? [{ kind: 'marker', markerId: i.id }] : [];
    });
}

/**
 * The best videos of an actor or studio: the ones the user rated, best first, then the most
 * viewed.
 */
export function bestVideos(
    byRating: readonly SceneListItem[],
    ratings: Readonly<Record<string, number>>,
    byViews: readonly SceneListItem[],
    max: number,
): SceneListItem[] {
    const out = new Map<number, SceneListItem>();
    for (const s of byRating) if ((ratings[String(s.id)] ?? 0) > 0) out.set(s.id, s);
    for (const s of byViews) if (!out.has(s.id)) out.set(s.id, s);
    return [...out.values()].slice(0, max);
}

/** "S 12, A 3": the tiers of a listed list with their share of the placed items, in percent. */
export function tierShares(
    tiers: readonly Tier[],
    counts: Readonly<Record<string, number>>,
): { tier: Tier; count: number; percent: number }[] {
    const total = tiers.reduce((n, t) => n + (counts[t.key] ?? 0), 0);
    return tiers
        .map((tier) => ({ tier, count: counts[tier.key] ?? 0 }))
        .filter((t) => t.count > 0)
        .map((t) => ({ ...t, percent: (t.count / total) * 100 }));
}

export const VIEWER_SEEK_STEP_S = 10;
export const VIEWER_VOLUME_STEP = 0.05;

/** Shortcuts of a tier list, listed in the shortcuts dialog (?) while on it. */
export const TIER_LIST_SHORTCUTS: readonly { keys: string[]; description: string }[] = [
    { keys: ['Enter'], description: 'Open the item in the viewer' },
    { keys: ['↑', '↓'], description: 'Viewer: previous / next item' },
    { keys: ['←', '→'], description: 'Viewer: 10s back / forward' },
    { keys: ['Space', 'K'], description: 'Viewer: pause / play' },
    { keys: ['M'], description: 'Viewer: mute / unmute' },
    { keys: ['+', '-'], description: 'Viewer: volume' },
    { keys: ['F'], description: 'Viewer: fullscreen' },
    { keys: ['L'], description: 'Viewer: like' },
    { keys: ['S', 'A', 'B', '…'], description: 'Move to that tier (also 1 to 9)' },
    { keys: ['0'], description: 'Take back from the tiers' },
    { keys: ['Space'], description: 'List: select the item' },
    { keys: ['Shift', 'arrows'], description: 'List: move the item' },
    { keys: ['Delete'], description: 'List: remove the item' },
    { keys: ['Esc'], description: 'Close the viewer, or clear the selection' },
];

export type ViewerKeyAction =
    | { kind: 'tier'; tier: string }
    | { kind: 'step'; step: 1 | -1 }
    | { kind: 'seek'; delta: number }
    | { kind: 'volume'; delta: number }
    | { kind: 'toggle' | 'mute' | 'fullscreen' | 'like' | 'close' };

/**
 * The action of a key in the viewer. The letter of a tier wins over the other shortcuts (a list
 * with an F tier loses F for fullscreen), only for who can move the items (`tiers` empty: not).
 */
export function viewerKeyAction(
    e: { key: string; ctrlKey?: boolean; altKey?: boolean; metaKey?: boolean },
    tiers: readonly Tier[],
): ViewerKeyAction | null {
    if (e.ctrlKey || e.altKey || e.metaKey) return null;
    const tier = tiers.length ? tierOfKey(tiers, e.key) : undefined;
    if (tier !== undefined) return { kind: 'tier', tier };
    switch (e.key.toLowerCase()) {
        case 'arrowup':
        case 'pageup':
            return { kind: 'step', step: -1 };
        case 'arrowdown':
        case 'pagedown':
            return { kind: 'step', step: 1 };
        case 'arrowleft':
            return { kind: 'seek', delta: -VIEWER_SEEK_STEP_S };
        case 'arrowright':
            return { kind: 'seek', delta: VIEWER_SEEK_STEP_S };
        case '+':
        case '=':
            return { kind: 'volume', delta: VIEWER_VOLUME_STEP };
        case '-':
            return { kind: 'volume', delta: -VIEWER_VOLUME_STEP };
        case ' ':
        case 'k':
            return { kind: 'toggle' };
        case 'm':
            return { kind: 'mute' };
        case 'f':
            return { kind: 'fullscreen' };
        case 'l':
            return { kind: 'like' };
        case 'escape':
            return { kind: 'close' };
    }
    return null;
}
