// Library map API shapes (contract: docs/LIBRARY_MAP.md).
import type { SceneListItem } from '~/types/scene';
import type { SocialUser } from '~/types/social';

/** What the zones are. */
export type LibraryMapGrouping =
    | 'tags'
    | 'actors'
    | 'folders'
    | 'studios'
    | 'sites'
    | 'years'
    | 'lengths';

/** GET /library-map/status: whether the map is on, and its limits. */
export interface LibraryMapStatus {
    enabled: boolean;
    watched_min_seconds: number;
    watched_min_percent: number;
    expedition_default: number;
    expedition_max: number;
    max_zones: number;
    compare_min_scenes: number;
}

/** A number of scenes and their duration in seconds. */
export interface LibraryMapCount {
    scenes: number;
    duration: number;
}

export interface LibraryMapZone extends LibraryMapCount {
    /** Reference, for `in` (zoom into it): "tag:12", "actor:none", "folder:2:clips"... */
    ref: string;
    name: string;
    /** The scenes without a value ("No tag") */
    none?: boolean;
    /** Opens as a list of scenes only (the files directly in a folder) */
    scenes_only?: boolean;
    color?: string;
    uuid?: string;
    watched: number;
    watched_duration: number;
    /** Watched scenes of the zone, for their thumbnails */
    covers: number[];
}

export interface LibraryMapCrumb {
    ref: string;
    name: string;
    /** Something in it was watched: it can be named */
    known: boolean;
}

/** GET /library-map: a level of the map. */
export interface LibraryMapLevel {
    path: LibraryMapCrumb[];
    total: LibraryMapCount;
    watched: LibraryMapCount;
    /** A scene can be in several zones: never add them up */
    overlaps: boolean;
    zones_total: number;
    zones_started: number;
    zones_done: number;
    zones: LibraryMapZone[];
    none: LibraryMapZone | null;
    /** The smaller zones left out */
    others: (LibraryMapCount & { zones: number }) | null;
    /** Largest zones hardly explored (first page only) */
    neglected: LibraryMapZone[];
}

export interface LibraryMapScene {
    scene: SceneListItem;
    watched: boolean;
    at?: string;
}

export type LibraryMapSceneFilter = '' | 'dark' | 'explored';

/** GET /library-map/scenes */
export interface LibraryMapScenePage {
    path: LibraryMapCrumb[];
    total: LibraryMapCount;
    watched: LibraryMapCount;
    scenes: LibraryMapScene[];
    matching: number;
    page: number;
    limit: number;
}

/** GET /library-map/expedition */
export interface LibraryMapExpedition {
    scenes: SceneListItem[];
    zone: LibraryMapZone | null;
}

/** GET /library-map/expedition/summary */
export interface LibraryMapSummary {
    scenes: LibraryMapScene[];
    total: LibraryMapCount;
    watched: LibraryMapCount;
    zones: (LibraryMapZone & { by: LibraryMapGrouping; gained: number; first: boolean })[];
}

export interface LibraryMapPerson {
    user: SocialUser;
    friend: boolean;
}

/** How well someone knows a zone: rough on purpose, a friend's figures are never sent. */
export type LibraryMapKnowledge = 'little' | 'some' | 'part' | 'much' | 'most';

export interface LibraryMapLevels {
    mine: LibraryMapKnowledge;
    theirs: LibraryMapKnowledge;
}

/** GET /library-map/compare: by zone reference; one too small to tell is missing. */
export interface LibraryMapComparison {
    overall: LibraryMapLevels | null;
    zones: Record<string, LibraryMapLevels>;
}

/** Instance settings (library_map:manage). */
export interface LibraryMapSettings extends LibraryMapStatus {
    count_imported_views: boolean;
}
