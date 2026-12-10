// Registry of the torrent pages (docs/TORRENTS.md, "Extension points"): the sub-navigation shown
// at the top of every torrent page (components/torrents/PageNav.vue). A feature adds ONE entry
// to TORRENT_PAGES for its page (pages/torrents/<page>.vue), e.g.
//   { id: 'health', label: 'Health', icon: 'heroicons:heart', to: '/torrents/health',
//     permission: 'torrents:health', order: 20 },
// Entries are shown by `order`, when the user has their permission (none: torrents:view, which
// every torrent page needs anyway). Tests in web/tests/torrentRegistries.test.ts.
import type { PermissionName } from '~/types/permissions';

export interface TorrentPageDef {
    id: string;
    label: string;
    icon: string;
    to: string;
    permission?: PermissionName;
    order: number;
}

export const TORRENT_PAGES: TorrentPageDef[] = [
    { id: 'list', label: 'Torrents', icon: 'heroicons:arrow-down-tray', to: '/torrents', order: 0 },
    {
        // Tracker index (docs/TRACKER_INDEX.md)
        id: 'search',
        label: 'Search',
        icon: 'heroicons:magnifying-glass',
        to: '/torrents/search',
        permission: 'torrents:indexer',
        order: 5,
    },
    {
        // Wishlist of tracker torrents (docs/TRACKER_INDEX.md, "Wishlist")
        id: 'wishlist',
        label: 'Wishlist',
        icon: 'heroicons:star',
        to: '/torrents/wishlist',
        permission: 'torrents:indexer',
        order: 6,
    },
    {
        id: 'health',
        label: 'Health',
        icon: 'heroicons:heart',
        to: '/torrents/health',
        permission: 'torrents:health',
        order: 20,
    },
    {
        id: 'trackers',
        label: 'Trackers',
        icon: 'heroicons:signal',
        to: '/torrents/trackers',
        order: 30,
    },
    {
        id: 'rss',
        label: 'RSS',
        icon: 'heroicons:rss',
        to: '/torrents/rss',
        permission: 'torrents:rss',
        order: 40,
    },
];

/** Pages the user can open, by order. */
export function visibleTorrentPages(
    has: (permission: PermissionName) => boolean,
    pages: readonly TorrentPageDef[] = TORRENT_PAGES,
): TorrentPageDef[] {
    return pages
        .filter((p) => !p.permission || has(p.permission))
        .sort((a, b) => a.order - b.order);
}

/** The page a path belongs to (the longest matching `to`), for the active link. */
export function activeTorrentPage(
    path: string,
    pages: readonly TorrentPageDef[],
): TorrentPageDef | undefined {
    let best: TorrentPageDef | undefined;
    for (const p of pages) {
        const match = path === p.to || path.startsWith(`${p.to}/`);
        if (match && (!best || p.to.length > best.to.length)) best = p;
    }
    return best;
}
