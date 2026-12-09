// Friends activity feed (docs/ACTIVITY_FEED.md): filters, texts and links of the feed items.
import type { FeedGroup, FeedItem, FeedKind, FeedQuery } from '~/types/feed';
import { markerThumbnailUrl } from './markerThumbnail';
import { profilePath } from './social';

export const FEED_PATH = '/feed';
export const FEED_ICON = 'heroicons:rss';

/** New activities may be in the feed (no data). */
export const FEED_NEW_SSE_EVENT = 'feed:new';
/** The feed was opened in another tab or device (no data). */
export const FEED_SEEN_SSE_EVENT = 'feed:seen';
export const FEED_SSE_EVENTS = [FEED_NEW_SSE_EVENT, FEED_SEEN_SSE_EVENT] as const;

/** Items of a feed page (groups) and of the homepage widget by default. */
export const FEED_PAGE_SIZE = 20;
export const FEED_WIDGET_SIZE = 6;
/** Thumbnails shown per entry (the server sends up to 12). */
export const FEED_THUMBS = 6;

export const FEED_INCLUDE_OWN_STORAGE_KEY = 'goonhub:feed:include-own';

export interface FeedFilter {
    id: string;
    label: string;
    icon: string;
    kinds: readonly FeedKind[];
}

/** Kind filters of the feed page, in display order. */
export const FEED_FILTERS: readonly FeedFilter[] = [
    { id: 'likes', label: 'Likes', icon: 'heroicons:heart', kinds: ['scene_liked'] },
    { id: 'ratings', label: 'Ratings', icon: 'heroicons:star', kinds: ['scene_rated'] },
    { id: 'jizz', label: 'Jizz', icon: 'heroicons:fire', kinds: ['scene_jizzed'] },
    { id: 'markers', label: 'Markers', icon: 'heroicons:bookmark', kinds: ['marker_created'] },
    {
        id: 'playlists',
        label: 'Playlists',
        icon: 'heroicons:queue-list',
        kinds: ['playlist_published', 'playlist_updated'],
    },
    { id: 'lists', label: 'Lists', icon: 'heroicons:rectangle-stack', kinds: ['list_created'] },
    { id: 'social', label: 'People', icon: 'heroicons:users', kinds: ['friendship', 'follow'] },
    { id: 'lobbies', label: 'Lobbies', icon: 'heroicons:tv', kinds: ['lobby_opened'] },
];

/** Kinds of the selected filters (none selected: every kind, an empty list). */
export function feedKindsOf(filterIds: readonly string[]): FeedKind[] {
    const out: FeedKind[] = [];
    for (const f of FEED_FILTERS) {
        if (filterIds.includes(f.id)) out.push(...f.kinds);
    }
    return out;
}

/** Query string of GET /social/feed. */
export function feedQueryString(q: FeedQuery): string {
    const params = new URLSearchParams();
    if (q.kinds && q.kinds.length > 0) params.set('kinds', q.kinds.join(','));
    if (q.userId) params.set('user_id', String(q.userId));
    if (q.includeOwn) params.set('include_own', 'true');
    if (q.cursor) params.set('cursor', q.cursor);
    if (q.limit) params.set('limit', String(q.limit));
    const s = params.toString();
    return s ? `?${s}` : '';
}

/** A rating out of 5 stars, as the app shows them ("4.5"). */
export function feedRatingText(rating: number | undefined): string {
    if (rating === undefined || !Number.isFinite(rating)) return '';
    return Number.isInteger(rating) ? `${rating}` : rating.toFixed(1);
}

const plural = (n: number, one: string, many: string) => (n === 1 ? one : `${n} ${many}`);

/**
 * What the actor did, after their name: "liked 3 videos", "rated a video 4.5/5", "created 2
 * markers on Some title", "and Sam are now friends"...
 */
export function feedActionText(group: FeedGroup): string {
    const n = group.count;
    const first: FeedItem | undefined = group.items[0];
    switch (group.kind) {
        case 'scene_liked':
            return `liked ${plural(n, 'a video', 'videos')}`;
        case 'scene_rated':
            return n === 1 && first?.rating !== undefined
                ? `rated a video ${feedRatingText(first.rating)}/5`
                : `rated ${plural(n, 'a video', 'videos')}`;
        case 'scene_jizzed': {
            const total = group.items.reduce((sum, it) => sum + (it.count ?? 1), 0);
            return n === 1
                ? `came to a video${total > 1 ? ` (${total} times)` : ''}`
                : `came to ${n} videos`;
        }
        case 'marker_created': {
            const title = first?.marker?.scene_title || 'a video';
            return `created ${plural(n, 'a marker', 'markers')} on ${title}`;
        }
        case 'playlist_published':
            return n === 1 ? 'shared a playlist' : `shared ${n} playlists`;
        case 'playlist_updated': {
            const added = first?.added ?? 0;
            return n === 1
                ? `added ${plural(added, 'an item', 'items')} to a playlist`
                : `updated ${n} playlists`;
        }
        case 'list_created':
            return n === 1 ? 'created a list' : `created ${n} lists`;
        case 'friendship':
            return n === 1 ? 'is now friends with' : `made ${n} new friends`;
        case 'follow':
            return n === 1 ? 'started following' : `started following ${n} people`;
        case 'lobby_opened':
            return 'opened a public Goon2gether lobby';
        default:
            return 'did something';
    }
}

/** Icon of an entry kind. */
export function feedKindIcon(kind: FeedKind): string {
    switch (kind) {
        case 'scene_liked':
            return 'heroicons:heart';
        case 'scene_rated':
            return 'heroicons:star';
        case 'scene_jizzed':
            return 'heroicons:fire';
        case 'marker_created':
            return 'heroicons:bookmark';
        case 'playlist_published':
        case 'playlist_updated':
            return 'heroicons:queue-list';
        case 'list_created':
            return 'heroicons:rectangle-stack';
        case 'friendship':
            return 'heroicons:user-plus';
        case 'follow':
            return 'heroicons:arrow-right-circle';
        case 'lobby_opened':
            return 'heroicons:tv';
        default:
            return FEED_ICON;
    }
}

/** Page an item leads to, null when it has no page. */
export function feedItemLink(item: FeedItem): string | null {
    if (item.scene) return `/watch/${item.scene.id}`;
    if (item.marker) return `/watch/${item.marker.scene_id}?t=${item.marker.timestamp}`;
    if (item.playlist) return `/playlists/${item.playlist.uuid}`;
    if (item.user) return profilePath(item.user.username);
    if (item.lobby) return `/together/${item.lobby.uuid}`;
    if (item.list) return `${profilePath(item.list.owner_username)}/lists/${item.list.id}`;
    return null;
}

/** Thumbnail of an item: the scene, the marker, or the cover of a playlist (null: none). */
export function feedItemThumb(item: FeedItem): string | null {
    if (item.scene) return `/thumbnails/${item.scene.id}?size=sm`;
    if (item.marker) return markerThumbnailUrl(item.marker.id, item.marker.updated_at);
    if (item.playlist?.cover_scene_id) return `/thumbnails/${item.playlist.cover_scene_id}?size=sm`;
    return null;
}

/** Title of an item (alt text, labels). */
export function feedItemTitle(item: FeedItem): string {
    if (item.scene) return item.scene.title || 'Untitled video';
    if (item.marker) return item.marker.label || item.marker.scene_title || 'Marker';
    if (item.playlist) return item.playlist.name;
    if (item.user) return item.user.display_name || item.user.username;
    if (item.lobby) return item.lobby.name;
    if (item.list) return item.list.title;
    return '';
}

/** Badge of the unread count ("99+" at the cap of the server). */
export function feedUnreadBadge(count: number, cap: number): string {
    if (!count || count < 0) return '';
    return count >= cap ? `${cap - 1}+` : String(count);
}
