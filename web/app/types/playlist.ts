import type { SceneListItem } from './scene';
import type { SavedSearchFilters } from './saved_search';

export interface PlaylistOwner {
    id: number;
    username: string;
}

export interface PlaylistTag {
    id: number;
    name: string;
    color: string;
}

export interface PlaylistThumbnailScene {
    id: number;
    thumbnail_path: string;
}

/**
 * Who sees a playlist besides its owner (docs/PLAYLISTS.md): the privacy audiences. `public` is
 * every user of the instance (needs playlists:publish), the others need playlists:share.
 */
export type PlaylistVisibility = 'private' | 'friends' | 'mutuals' | 'followers' | 'public';

/** A friend a playlist is explicitly shared with. */
export interface PlaylistShareUser {
    id: number;
    username: string;
}

/**
 * What a playlist holds, chosen at creation (docs/MARKER_PLAYLISTS.md): scenes, markers, or
 * rules resolved to scenes for each viewer (smart, docs/SMART_PLAYLISTS.md).
 */
export type PlaylistKind = 'scenes' | 'markers' | 'smart';

/** Why a smart playlist lists nothing for the viewer. */
export type SmartUnavailable = 'permission' | 'size' | 'search';

/** The rules of a smart playlist as the viewer gets them. */
export interface SmartPlaylistInfo {
    /** Search criteria (the saved search model, sort included) */
    filters: SavedSearchFilters;
    /** Its own limit (null: max_items) */
    limit: number | null;
    max_items: number;
    /** Scenes matching the rules for the viewer, before the limit */
    total_matches: number;
    unavailable?: SmartUnavailable;
}

/**
 * Cap of the smart playlists on the server (GET /admin/app-settings `smart_playlist_limits`):
 * the cap applied, the admin setting, the config default and the search's most hits.
 */
export interface SmartPlaylistLimits {
    max_items: number;
    setting: number | null;
    default: number;
    /** Most hits the search returns (0: unknown); a larger cap is cut to it */
    search_max_hits: number;
    min: number;
    max: number;
}

/** Rules sent to create, edit or preview a smart playlist (limit 0 or absent: the maximum). */
export interface SmartPlaylistRules {
    filters: SavedSearchFilters;
    limit?: number;
}

/** POST /playlists/smart/preview: what the rules give for the user. */
export interface SmartPlaylistPreview {
    /** Scenes the playlist would list (matches within the limit) */
    count: number;
    total_matches: number;
    unavailable?: SmartUnavailable;
    /** Most videos a smart playlist lists on this server */
    max_items: number;
    scenes: SceneListItem[];
}

/** A marker thumbnail of a marker playlist card: /marker-thumbnails/:id?v=version. */
export interface PlaylistThumbnailMarker {
    id: number;
    version: number;
}

export interface PlaylistListItem {
    uuid: string;
    name: string;
    description: string | null;
    visibility: PlaylistVisibility;
    kind: PlaylistKind;
    /** Scenes of a scene playlist; scenes the markers come from in a marker playlist */
    scene_count: number;
    marker_count: number;
    /** Seconds: scene durations, or marker play lengths in a marker playlist */
    total_duration: number;
    owner: PlaylistOwner;
    tags: PlaylistTag[];
    thumbnail_scenes: PlaylistThumbnailScene[];
    thumbnail_markers: PlaylistThumbnailMarker[];
    is_liked: boolean;
    like_count: number;
    created_at: string;
    updated_at: string;
}

export interface PlaylistSceneEntry {
    position: number;
    scene: SceneListItem;
    added_at: string;
}

/** A marker of a marker playlist; it plays from `start` to `end` (seconds of its scene). */
export interface PlaylistMarkerEntry {
    position: number;
    added_at: string;
    marker: {
        id: number;
        user_id: number;
        scene_id: number;
        timestamp: number;
        end_timestamp: number | null;
        label: string;
        color: string;
        has_thumbnail: boolean;
        /** An animated clip of the marker exists (/marker-thumbnails/:id/animated) */
        has_animated_thumbnail?: boolean;
        thumbnail_version: number;
    };
    scene: {
        id: number;
        title: string;
        duration: number;
    };
    start: number;
    end: number;
}

export interface PlaylistResume {
    scene_id: number | null;
    /** Last marker played, in a marker playlist */
    marker_id?: number | null;
    position_s: number;
}

export interface PlaylistDetail extends PlaylistListItem {
    /** Scene playlists (empty for a marker playlist) */
    scenes: PlaylistSceneEntry[];
    /** Marker playlists (empty for a scene playlist) */
    markers: PlaylistMarkerEntry[];
    /** Play length of a marker without an end, in seconds */
    marker_default_duration: number;
    resume: PlaylistResume | null;
    /** Friends it is explicitly shared with: sent to the owner only */
    shared_with?: PlaylistShareUser[];
    /** Rules of a smart playlist (its scenes are resolved for the viewer) */
    smart?: SmartPlaylistInfo;
    /** Scenes of the playlist (of its markers) the viewer watched to the end */
    watched_scene_ids?: number[];
}

/**
 * Views of the playlist page (docs/PLAYLISTS.md, "Views"): a player with the queue alongside,
 * a gallery of big cards, a rich list, or a compact table.
 */
export type PlaylistViewMode = 'player' | 'gallery' | 'list' | 'compact';

/** Markers of a marker listing to add at once: a label page, or the filtered list of all markers. */
export interface MarkerPlaylistFilter {
    label?: string;
    labels?: string;
    tags?: string;
    actors?: string;
    studio?: string;
    marker_tags?: string;
    ranges_only?: boolean;
    sort?: string;
    seed?: number;
}

export interface AddPlaylistMarkersResult {
    added: number;
    skipped: number;
}

export interface PlaylistListResponse {
    data: PlaylistListItem[];
    pagination: {
        page: number;
        limit: number;
        total_items: number;
        total_pages: number;
    };
}

export interface CreatePlaylistInput {
    name: string;
    description?: string;
    visibility?: PlaylistVisibility;
    kind?: PlaylistKind;
    /** Rules of a smart playlist (kind 'smart') */
    smart?: SmartPlaylistRules;
    tag_ids?: number[];
    scene_ids?: number[];
    marker_ids?: number[];
}

export interface CreatePlaylistResult {
    uuid: string;
    name: string;
    kind: PlaylistKind;
}

export interface UpdatePlaylistInput {
    name?: string;
    description?: string;
    visibility?: PlaylistVisibility;
}

/** POST /playlists/:uuid/duplicate: the new private copy. */
export interface DuplicatePlaylistResult extends CreatePlaylistResult {
    /** Items of the source left out (markers the user does not see, over the size limit) */
    skipped: number;
}

export type PlaylistSortOption =
    | 'created_at_desc'
    | 'created_at_asc'
    | 'name_asc'
    | 'name_desc'
    | 'scene_count_desc'
    | 'updated_at_desc'
    | 'like_count_desc';

/**
 * List scope (GET /playlists `owner`): mine, liked, shared with me (and from the people I
 * follow), instance-public, everything I can see, or one user's (`user_id`).
 */
export type PlaylistOwnerFilter = 'me' | 'liked' | 'shared' | 'public' | 'all' | 'user';
export type PlaylistKindFilter = '' | PlaylistKind;
export type PlaylistVisibilityFilter = '' | PlaylistVisibility;

export const PLAYLIST_SORT_OPTIONS: { value: PlaylistSortOption; label: string }[] = [
    { value: 'created_at_desc', label: 'Newest First' },
    { value: 'created_at_asc', label: 'Oldest First' },
    { value: 'name_asc', label: 'Name A-Z' },
    { value: 'name_desc', label: 'Name Z-A' },
    { value: 'scene_count_desc', label: 'Most Items' },
    { value: 'updated_at_desc', label: 'Recently Updated' },
    { value: 'like_count_desc', label: 'Most Liked' },
];
