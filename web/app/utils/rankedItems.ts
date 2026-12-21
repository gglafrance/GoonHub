// Items of the duels and tier lists (docs/DUELS.md, docs/TIER_LISTS.md): the four types, where
// an item leads, its pictures, and the pools a type can be taken from (the server's list is
// internal/data/duel_pool_repository.go). Tests in web/tests/rankedItems.test.ts.
import type {
    DuelPair,
    ItemPool,
    PoolOrder,
    PoolSource,
    RankedItem,
    RankedType,
} from '~/types/duels';
import { markerThumbnailUrl } from './markerThumbnail';

export interface RankedTypeInfo {
    value: RankedType;
    label: string;
    /** Plural, lower case: "3 videos" */
    unit: string;
    icon: string;
}

export const RANKED_TYPES: readonly RankedTypeInfo[] = [
    { value: 'scene', label: 'Videos', unit: 'videos', icon: 'heroicons:film' },
    { value: 'actor', label: 'Actors', unit: 'actors', icon: 'heroicons:user-group' },
    { value: 'studio', label: 'Studios', unit: 'studios', icon: 'heroicons:building-office-2' },
    { value: 'marker', label: 'Markers', unit: 'markers', icon: 'heroicons:bookmark' },
];

export function rankedTypeInfo(type: string): RankedTypeInfo {
    return RANKED_TYPES.find((t) => t.value === type) ?? RANKED_TYPES[0]!;
}

/** "1 video", "3 markers". */
export function rankedCount(n: number, type: string): string {
    const unit = rankedTypeInfo(type).unit;
    return `${n} ${n === 1 ? unit.slice(0, -1) : unit}`;
}

/** The page of an item (the marker's range for a marker). */
export function rankedItemLink(item: RankedItem): string {
    switch (item.type) {
        case 'actor':
            return `/actors/${item.uuid}`;
        case 'studio':
            return `/studios/${item.uuid}`;
        case 'marker': {
            const start = item.start ?? 0;
            const base = `/watch/${item.scene_id}?t=${start}`;
            return item.end != null && item.end > start ? `${base}&end=${item.end}` : base;
        }
        default:
            return `/watch/${item.id}`;
    }
}

/** The still picture of an item, null when it has none. */
export function rankedItemImage(item: RankedItem, size: 'sm' | 'lg' = 'sm'): string | null {
    switch (item.type) {
        case 'actor':
        case 'studio':
            return item.image_url || null;
        case 'marker':
            return item.has_thumbnail ? markerThumbnailUrl(item.id, item.version) : null;
        default:
            return item.has_thumbnail
                ? `/thumbnails/${item.id}?size=${size}&v=${item.version}`
                : null;
    }
}

/**
 * The short silent clip shown in a duel: the preview of the scene, the animated thumbnail of
 * the marker, or the preview of a scene of the actor or studio.
 */
export function rankedItemClip(item: RankedItem): string | null {
    if (!item.has_preview) return null;
    if (item.type === 'marker') return markerThumbnailUrl(item.id, item.version, true);
    if (item.type === 'scene') return `/scene-previews/${item.id}?v=${item.version}`;
    return item.scene_id ? `/scene-previews/${item.scene_id}` : null;
}

/** The line under the name: the video of a marker, the length of a scene. */
export function rankedItemDetail(item: RankedItem): string {
    if (item.type === 'marker') return item.scene_title ?? '';
    return '';
}

export type PoolArg = 'playlist' | 'saved_search' | 'actor' | 'studio' | 'tag' | 'label' | 'list';

export interface PoolSourceInfo {
    value: PoolSource;
    label: string;
    /** What must be chosen with it */
    arg?: PoolArg;
}

const LIKED_RATED: PoolSourceInfo[] = [
    { value: 'liked', label: 'Liked' },
    { value: 'rated', label: 'Rated' },
];
const RANKED: PoolSourceInfo = { value: 'ranked', label: 'Already in duels' };
const TIER_LIST: PoolSourceInfo = { value: 'tier_list', label: 'A tier list', arg: 'list' };
const PLAYLIST: PoolSourceInfo = { value: 'playlist', label: 'A playlist', arg: 'playlist' };

/** The sources of each type, the most useful first. */
export const POOL_SOURCES: Record<RankedType, PoolSourceInfo[]> = {
    scene: [
        { value: 'watched', label: 'Watched' },
        ...LIKED_RATED,
        PLAYLIST,
        { value: 'saved_search', label: 'A saved search', arg: 'saved_search' },
        { value: 'actor', label: 'An actor', arg: 'actor' },
        { value: 'studio', label: 'A studio', arg: 'studio' },
        { value: 'tag', label: 'A tag', arg: 'tag' },
        TIER_LIST,
        RANKED,
    ],
    actor: [
        { value: 'watched', label: 'Watched' },
        ...LIKED_RATED,
        { value: 'all', label: 'All' },
        { value: 'playlist', label: 'In a playlist', arg: 'playlist' },
        { value: 'studio', label: 'Of a studio', arg: 'studio' },
        TIER_LIST,
        RANKED,
    ],
    studio: [
        { value: 'watched', label: 'Watched' },
        ...LIKED_RATED,
        { value: 'all', label: 'All' },
        TIER_LIST,
        RANKED,
    ],
    marker: [
        { value: 'mine', label: 'Mine' },
        { value: 'all', label: 'All I can see' },
        { value: 'liked', label: 'In liked videos' },
        PLAYLIST,
        { value: 'actor', label: 'Of an actor', arg: 'actor' },
        { value: 'label', label: 'With a label', arg: 'label' },
        TIER_LIST,
        RANKED,
    ],
};

export const POOL_ORDERS: { value: PoolOrder; label: string }[] = [
    { value: 'recent', label: 'Most recent' },
    { value: 'top', label: 'Best rated' },
    { value: 'random', label: 'Random' },
];

export function poolSourceInfo(type: RankedType, source: string): PoolSourceInfo | undefined {
    return POOL_SOURCES[type].find((s) => s.value === source);
}

/** Whether a pool says everything its source needs. */
export function poolComplete(type: RankedType, pool: ItemPool | null): pool is ItemPool {
    if (!pool) return false;
    const info = poolSourceInfo(type, pool.source);
    if (!info) return false;
    if (!info.arg) return true;
    return ['playlist', 'saved_search', 'list'].includes(info.arg) ? !!pool.uuid : !!pool.id;
}

/** The pictures and clips of a pair, to load before it is shown. */
export function pairMedia(pair: Pick<DuelPair, 'left' | 'right'>): {
    images: string[];
    clips: string[];
} {
    const sides = [pair.left, pair.right];
    const present = (urls: (string | null)[]) => urls.filter((u): u is string => !!u);
    return {
        images: present(sides.map((s) => rankedItemImage(s, 'lg'))),
        clips: present(sides.map(rankedItemClip)),
    };
}
