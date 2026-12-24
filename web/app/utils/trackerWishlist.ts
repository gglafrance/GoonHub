// Wishlist of tracker torrents (docs/TRACKER_INDEX.md, "Wishlist"): the state of an item, the
// filters of the page and the torrent view the details drawer opens. Pure helpers, tests in
// tests/trackerWishlist.test.ts.
import type {
    TrackerClientMatch,
    TrackerTorrent,
    TrackerWishlistItem,
    TrackerWishlistState,
} from '~/types/trackerIndex';
import { trackerClientStatus } from './trackerIndex';

export const TRACKER_WISHLIST_STATES: { value: TrackerWishlistState; label: string }[] = [
    { value: 'all', label: 'All' },
    { value: 'none', label: 'Not in qBittorrent' },
    { value: 'downloading', label: 'Downloading' },
    { value: 'downloaded', label: 'Downloaded' },
    { value: 'gone', label: 'Deleted on the tracker' },
];

/** State of an item: deleted on the tracker first, else from its qBittorrent torrent (a
 * stopped one counts as downloading: it is not complete). */
export function wishlistItemState(
    item: Pick<TrackerWishlistItem, 'status'>,
    client: TrackerClientMatch | undefined,
): Exclude<TrackerWishlistState, 'all'> {
    if (item.status === 'gone') return 'gone';
    if (!client) return 'none';
    return trackerClientStatus(client).kind === 'done' ? 'downloaded' : 'downloading';
}

export interface TrackerWishlistFilter {
    /** '' = every tracker */
    tracker: string;
    state: TrackerWishlistState;
    /** words that must all be in the title or the note */
    text: string;
}

/** Items matching the filters, newest first. */
export function filterWishlist(
    items: readonly TrackerWishlistItem[],
    filter: TrackerWishlistFilter,
    clientOf: (item: TrackerWishlistItem) => TrackerClientMatch | undefined,
): TrackerWishlistItem[] {
    const words = filter.text.toLowerCase().split(/\s+/).filter(Boolean);
    return items
        .filter((item) => {
            if (filter.tracker && item.tracker !== filter.tracker) return false;
            if (
                filter.state !== 'all' &&
                wishlistItemState(item, clientOf(item)) !== filter.state
            ) {
                return false;
            }
            if (words.length === 0) return true;
            const hay = `${item.title} ${item.note}`.toLowerCase();
            return words.every((w) => hay.includes(w));
        })
        .sort((a, b) => b.created_at.localeCompare(a.created_at) || b.id - a.id);
}

/** Trackers of the items (filter choices), by name. */
export function wishlistTrackers(
    items: readonly TrackerWishlistItem[],
): { tracker: string; name: string }[] {
    const seen = new Map<string, string>();
    for (const i of items)
        if (!seen.has(i.tracker)) seen.set(i.tracker, i.tracker_name || i.tracker);
    return [...seen]
        .map(([tracker, name]) => ({ tracker, name }))
        .sort((a, b) => a.name.localeCompare(b.name));
}

/** The torrent view of an item: the indexed one, else one built from the copied values (the
 * drawer reads the details from the tracker). */
export function wishlistItemTorrent(item: TrackerWishlistItem): TrackerTorrent {
    if (item.torrent) {
        return {
            ...item.torrent,
            in_client: item.in_client ?? item.torrent.in_client,
            wishlisted: true,
            wishlist_id: item.id,
        };
    }
    return {
        key: item.key,
        tracker: item.tracker,
        tracker_name: item.tracker_name,
        external_id: item.external_id,
        title: item.title,
        category: '',
        category_name: item.category_name,
        subcategories: [],
        tags: [],
        tags_known: false,
        description: '',
        size: item.size,
        size_exact: false,
        file_count: 0,
        seeders: 0,
        leechers: 0,
        snatched: 0,
        added_at: null,
        freeleech: false,
        images: [],
        details_url: item.details_url,
        source: 'index',
        has_details: false,
        in_client: item.in_client,
        wishlisted: true,
        wishlist_id: item.id,
    };
}

/** Wishlist item id of a torrent: the toggles of this session (`overlay`, null = removed) over
 * what the search said; null when not wished. */
export function wishlistIdOf(
    t: Pick<TrackerTorrent, 'key' | 'wishlisted' | 'wishlist_id'>,
    overlay: Readonly<Record<string, number | null>>,
): number | null {
    if (t.key in overlay) return overlay[t.key] ?? null;
    return t.wishlisted ? (t.wishlist_id ?? 0) : null;
}
