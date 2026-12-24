import type { SceneListItem } from './scene';

// Watch later queue (docs/WATCH_LATER.md).

export type WatchLaterKind = 'scene' | 'marker';

/** Where new items go: the top or the bottom of the queue (Settings > Player). */
export type WatchLaterAddPosition = 'top' | 'bottom';

/** The marker of a marker item: it plays from its start (to its end when it has one). */
export interface WatchLaterMarker {
    id: number;
    user_id: number;
    timestamp: number;
    end_timestamp: number | null;
    label: string;
    color: string;
    has_thumbnail: boolean;
    thumbnail_version: number;
}

/** An item of the queue: its scene (the marker's scene for a marker item). */
export interface WatchLaterItem {
    id: number;
    kind: WatchLaterKind;
    position: number;
    added_at: string;
    /** Watched to the end while the user keeps watched items, else null */
    watched_at: string | null;
    scene: SceneListItem;
    marker: WatchLaterMarker | null;
}

/** GET /watch-later */
export interface WatchLaterList {
    items: WatchLaterItem[];
    count: number;
    /** Size limit of the queue (0 = no limit) */
    max_items: number;
}

/** GET /watch-later/ids: what the cards and the nav badge need. */
export interface WatchLaterRefs {
    scene_ids: number[];
    marker_ids: number[];
    count: number;
}

/** Result of an add (changed = added, skipped = already queued) or a removal. */
export interface WatchLaterChange {
    changed: number;
    skipped: number;
}
