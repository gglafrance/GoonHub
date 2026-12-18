// Friends activity feed (docs/ACTIVITY_FEED.md): GET /api/v1/social/feed.
import type { SocialUser } from './social';

export type FeedKind =
    | 'scene_liked'
    | 'scene_rated'
    | 'scene_jizzed'
    | 'marker_created'
    | 'playlist_published'
    | 'playlist_updated'
    | 'list_created'
    | 'friendship'
    | 'follow'
    | 'lobby_opened';

export interface FeedScene {
    id: number;
    title: string;
    duration: number;
    updated_at: string;
}

export interface FeedMarker {
    id: number;
    scene_id: number;
    scene_title: string;
    timestamp: number;
    end_timestamp: number | null;
    label: string;
    color: string;
    updated_at: string;
}

export interface FeedPlaylist {
    uuid: string;
    name: string;
    kind: 'scenes' | 'markers' | 'smart';
    visibility: string;
    item_count: number;
    cover_scene_id: number | null;
}

export interface FeedLobby {
    uuid: string;
    name: string;
}

export interface FeedList {
    id: number;
    title: string;
    owner_username: string;
}

export interface FeedItem {
    activity_id: number;
    created_at: string;
    rating?: number;
    count?: number;
    added?: number;
    scene?: FeedScene;
    marker?: FeedMarker;
    playlist?: FeedPlaylist;
    user?: SocialUser;
    lobby?: FeedLobby;
    list?: FeedList;
}

/** One feed entry: one or more activities of one person and kind, close in time. */
export interface FeedGroup {
    id: string;
    kind: FeedKind;
    actor: SocialUser;
    count: number;
    created_at: string;
    oldest_at: string;
    items: FeedItem[];
}

export interface FeedPage {
    items: FeedGroup[];
    next_cursor: string | null;
    has_people: boolean;
}

export interface FeedQuery {
    kinds?: readonly FeedKind[];
    userId?: number | null;
    includeOwn?: boolean;
    cursor?: string | null;
    limit?: number;
}
