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
    /** Accepted collaborators (docs/COLLABORATIVE_PLAYLISTS.md) */
    collaborators?: PlaylistCollaborator[];
    /** The viewer's role: owner, manager, editor, or '' (not a member) */
    my_role?: PlaylistRole | '';
    /** Version of the items: sent back with reorders and bulk removals */
    items_version?: number;
}

export interface PlaylistSceneEntry {
    position: number;
    scene: SceneListItem;
    added_at: string;
    /** Who added it (the owner for the items added before the collaborations) */
    added_by?: PlaylistUserInfo | null;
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
    /** Who added it (the owner for the items added before the collaborations) */
    added_by?: PlaylistUserInfo | null;
}

/**
 * Collaborative playlists (docs/COLLABORATIVE_PLAYLISTS.md): editors change the items,
 * managers also the name, description, tags and editors; the owner does everything.
 */
export type PlaylistRole = 'owner' | 'manager' | 'editor';
export type PlaylistCollaboratorRole = 'editor' | 'manager';

/** A user shown on a playlist (collaborator, who added an item, inviter). */
export interface PlaylistUserInfo {
    id: number;
    username: string;
    display_name: string;
    avatar_version: number;
}

/** A collaborator of a playlist, or a pending invitation (owner and managers only). */
export interface PlaylistCollaborator extends PlaylistUserInfo {
    role: PlaylistCollaboratorRole;
    status: 'pending' | 'accepted';
    invited_by?: number;
    created_at: string;
    accepted_at?: string;
}

/** What the viewer may do on a playlist. */
export interface PlaylistAccess {
    my_role: PlaylistRole | '';
    can_edit_items: boolean;
    can_manage: boolean;
    can_invite: boolean;
}

/** A pending invitation of the signed-in user (GET /playlists/invitations, playlist:invited). */
export interface PlaylistInvitation {
    uuid: string;
    name: string;
    kind: PlaylistKind;
    role: PlaylistCollaboratorRole;
    owner: PlaylistOwner;
    inviter: PlaylistUserInfo | null;
    created_at: string;
}

/** Why a user cannot be invited ('' when they can). */
export type PlaylistInviteBlocker =
    | ''
    | 'owner'
    | 'member'
    | 'pending'
    | 'privacy'
    | 'permission'
    | 'not_friend';

/** A user of the invitation picker. */
export interface PlaylistCollabCandidate extends PlaylistUserInfo {
    friend: boolean;
    can_invite: boolean;
    reason?: PlaylistInviteBlocker;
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
    /** What the viewer may do (collaborative playlists) */
    access?: PlaylistAccess;
    /** Every collaborator with the pending invitations: owner and managers only */
    all_collaborators?: PlaylistCollaborator[];
    /** The viewer's pending invitation to collaborate on it */
    invitation?: PlaylistCollaborator;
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
 * follow), instance-public, everything I can see, one user's (`user_id`), those I collaborate
 * on, or those whose items I may change (mine and the collaborations: the "Add to playlist"
 * pickers).
 */
export type PlaylistOwnerFilter =
    | 'me'
    | 'liked'
    | 'shared'
    | 'public'
    | 'all'
    | 'user'
    | 'collab'
    | 'editable';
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
