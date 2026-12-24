// Tier lists API shapes (contract: docs/TIER_LISTS.md, "API").
import type { ItemPool, RankedItem, RankedType } from '~/types/duels';
import type { PlaylistVisibility } from '~/types/playlist';

export interface Tier {
    /** Stable key of the tier in its list; empty for a tier being added */
    key: string;
    name: string;
    color: string;
    /** Share of the ranked items (percent), when the list fills by share */
    share: number;
    /** Lowest duel rating of the tier, when the list fills by rating (null: the rest) */
    min_rating: number | null;
}

export type TierAutoBy = 'share' | 'rating';

export interface TierListInfo {
    uuid: string;
    name: string;
    description: string;
    item_type: RankedType;
    visibility: PlaylistVisibility;
    tiers: Tier[];
    auto_by: TierAutoBy;
    /** Only given to the owner */
    pool: ItemPool | null;
    owner: { id: number; username: string };
    mine: boolean;
    version: number;
    refreshed_at: string | null;
    created_at: string;
    updated_at: string;
}

export interface TierListItem extends RankedItem {
    /** Key of the tier, '' for the tray (items not placed yet, owner only) */
    tier: string;
    /** Placed by hand: a refresh leaves it there (owner only) */
    manual: boolean;
    /** Duel rating (owner only) */
    rating?: number;
    duels: number;
    reliable: boolean;
    /** The reader's own stars and like (those of its scene for a marker); absent: none */
    stars?: number;
    liked?: boolean;
    /** Of the scene, or of the scene of a marker */
    views?: number;
    studio?: string;
    actors?: string[];
    /** Of an actor or studio */
    scene_count?: number;
}

export interface TierList extends TierListInfo {
    items: TierListItem[];
    unavailable: number;
    max_items: number;
    pool_label: string;
}

export interface TierListCard extends TierListInfo {
    item_count: number;
    /** Items by tier key ('' = tray, own lists only) */
    tier_counts: Record<string, number>;
    preview: TierListItem[];
}

export interface TierListsPage {
    lists: TierListCard[];
    total: number;
    max_per_user: number;
}

export interface TierPlacement {
    id: number;
    tier: string;
    manual: boolean;
}

export interface TierPlacements {
    version: number;
    items: TierPlacement[];
    added: number;
    skipped: number;
}

export interface TierMove {
    item: RankedItem;
    from: string;
    to: string;
    added: boolean;
    removed: boolean;
}

export interface TierRefresh {
    moves: TierMove[];
    hash: string;
    /** Items that did not fit in the list */
    skipped: number;
    /** Items without enough duels, left where they are */
    unranked: number;
    applied: boolean;
}

export interface TierDifference {
    item: RankedItem;
    tier: Tier;
    other_tier: Tier;
    difference: number;
}

export interface TierComparison {
    list: TierListInfo;
    other: TierListInfo;
    items: TierDifference[];
    agreement: number;
    only_list: number;
    only_other: number;
}

export interface TierListCreateBody {
    item_type: RankedType;
    name: string;
    description?: string;
    visibility?: PlaylistVisibility;
    tiers?: Tier[];
    auto_by?: TierAutoBy;
    pool?: ItemPool | null;
    item_ids?: number[];
    fill?: boolean;
}

export interface TierListUpdateBody {
    expected_version: number;
    name?: string;
    description?: string;
    visibility?: PlaylistVisibility;
    tiers?: Tier[];
    auto_by?: TierAutoBy;
    pool?: ItemPool;
    clear_pool?: boolean;
}

/** GET /tier-lists query. */
export interface TierListsQuery {
    scope?: 'mine' | 'others';
    type?: RankedType | '';
    user_id?: number;
    /** Only the lists of the users one follows and of friends */
    related?: boolean;
    page?: number;
    limit?: number;
}
