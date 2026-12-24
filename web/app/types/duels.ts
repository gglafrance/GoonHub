// Duels API shapes (contract: docs/DUELS.md, "API").

export type RankedType = 'scene' | 'actor' | 'studio' | 'marker';

/** An item of the duels and tier lists, whatever its type. Never any file information. */
export interface RankedItem {
    type: RankedType;
    id: number;
    uuid?: string;
    name: string;
    image_url?: string;
    /** The scene, the scene of a marker, or one standing for an actor or studio (duels) */
    scene_id?: number;
    scene_title?: string;
    duration?: number;
    width?: number;
    height?: number;
    start?: number;
    end?: number;
    color?: string;
    has_thumbnail: boolean;
    has_preview: boolean;
    version: number;
}

export type PoolSource =
    | 'watched'
    | 'liked'
    | 'rated'
    | 'ranked'
    | 'all'
    | 'mine'
    | 'playlist'
    | 'saved_search'
    | 'actor'
    | 'studio'
    | 'tag'
    | 'label'
    | 'tier_list';

export type PoolOrder = 'recent' | 'top' | 'random';

export interface ItemPool {
    source: PoolSource;
    id?: number;
    uuid?: string;
    scope?: '' | 'tray';
    order?: PoolOrder;
    limit?: number;
}

export interface PoolPreview {
    label: string;
    items: number;
    total: number;
}

export type DuelMode = 'endless' | 'bracket';

export interface DuelProgress {
    items: number;
    settled: number;
    percent: number;
    duels_left: number;
}

export interface DuelBracket {
    entrants: number[];
    /** Winner of each match, round after round (0: to play) */
    winners: number[];
    items: RankedItem[];
}

export interface DuelSession {
    uuid: string;
    item_type: RankedType;
    mode: DuelMode;
    pool: ItemPool;
    label: string;
    items: number;
    duels: number;
    progress: DuelProgress | null;
    bracket: DuelBracket | null;
    finished_at: string | null;
    created_at: string;
    updated_at: string;
}

export interface DuelSide extends RankedItem {
    duels: number;
    reliable: boolean;
}

export interface DuelPair {
    left: DuelSide;
    right: DuelSide;
    match: number | null;
}

export interface DuelNext {
    pairs: DuelPair[];
    /** Every pair was compared already: ask again with allow_repeats */
    exhausted: boolean;
    session: DuelSession;
}

export type DuelResult = 'left' | 'right' | 'tie' | 'skip' | 'hide_left' | 'hide_right';

export interface DuelChange {
    id: number;
    before: number;
    after: number;
}

export interface DuelAnswer {
    duel_id: number;
    left: DuelChange;
    right: DuelChange;
    winners?: number[];
    finished_at: string | null;
}

export interface DuelUndo {
    result: DuelResult;
    pair: DuelPair | null;
    session: DuelSession;
}

export interface ItemRank {
    rank: number | null;
    ranked_of: number;
    rating: number;
    deviation: number;
    duels: number;
    wins: number;
    losses: number;
    ties: number;
    reliable: boolean;
}

export interface RankingEntry extends ItemRank {
    item: RankedItem;
    last_duel_at: string;
}

export interface RankingPage {
    items: RankingEntry[];
    total: number;
    reliable_total: number;
}

export interface RatingChange {
    item: RankedItem;
    rank: number;
    current: number;
    rating: number;
}

export interface RatingsPreview {
    changes: RatingChange[];
    total_changes: number;
    ranked: number;
    kept_rated: number;
    unchanged: number;
}

/** GET /duels/config: what the pages need to know, for every signed-in user. */
export interface DuelsConfig {
    duels_enabled: boolean;
    tier_lists_enabled: boolean;
    max_pool_items: number;
    reliable_min_duels: number;
    max_items_per_list: number;
    bracket_sizes: number[];
    default_tiers: import('~/types/tierLists').Tier[];
    max_tiers: number;
}

export interface DuelSettings {
    duels_enabled: boolean;
    tier_lists_enabled: boolean;
    max_pool_items: number;
    reliable_min_duels: number;
    reliable_max_deviation: number;
    max_lists_per_user: number;
    max_items_per_list: number;
}

export interface DuelSettingsResponse {
    settings: DuelSettings;
    defaults: DuelSettings;
    bounds: Record<string, { min: number; max: number }>;
}
