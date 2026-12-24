// Registry of the header items (both bars, docs/NAVIGATION.md). The server has the same ids,
// permissions, bars and flags (internal/core/nav_layout_catalog.go); web/tests/navLayout.test.ts
// reads the Go file to keep both in sync. The order is the default order (today's header).
import type { PermissionName } from '~/types/permissions';
import type { NavBarId, NavLayout, NavZoneId } from '~/types/navLayout';

export const NAV_LAYOUT_VERSION = 1;
/** SSE event telling the tabs of the user that their header layout changed (no data). */
export const NAV_LAYOUT_SSE_EVENT = 'settings:nav_layout';
export const NAV_FOLDER_REF_PREFIX = 'folder:';
export const DEFAULT_NAV_FOLDER_ID = 'manage';
/** The playful pages (Swipe Match, PMV, Map, Duels, Tier lists, TV), so that the row fits on a laptop. */
export const PLAY_NAV_FOLDER_ID = 'play';
export const MAX_NAV_FOLDERS = 12;
export const MAX_NAV_FOLDER_NAME_LENGTH = 32;
export const NAV_FOLDER_ID_PATTERN = /^[a-z0-9][a-z0-9_-]{0,31}$/;
export const NAV_FOLDER_ICON_PATTERN = /^heroicons:[a-z0-9]+(-[a-z0-9]+)*$/;

export const NAV_BARS: readonly NavBarId[] = ['top', 'nav'];
export const NAV_ZONES: readonly NavZoneId[] = ['left', 'center', 'right'];

export const NAV_BAR_LABELS: Record<NavBarId, string> = { top: 'Top bar', nav: 'Nav row' };
export const NAV_ZONE_LABELS: Record<NavZoneId, string> = {
    left: 'Left',
    center: 'Center',
    right: 'Right',
};

export interface NavItemDef {
    id: string;
    label: string;
    icon: string;
    /** Permission needed to see the item (none: every signed-in user) */
    permission?: PermissionName;
    /** Bars the item can go in */
    bars: readonly NavBarId[];
    /** Cannot be hidden (the logo, settings and logout) */
    required?: boolean;
    /** Can go in a folder (has a menu row rendering) */
    folderable?: boolean;
    defaultBar: NavBarId;
    defaultZone: NavZoneId;
    defaultFolder?: string;
    /** Page of a link item (rendered as a nav link); the menu rows of widgets use navItemRoute */
    to?: string;
}

const BOTH: readonly NavBarId[] = ['top', 'nav'];
const TOP_ONLY: readonly NavBarId[] = ['top'];

const topRight = { bars: BOTH, defaultBar: 'top', defaultZone: 'right' } as const;
const navLeft = { bars: BOTH, defaultBar: 'nav', defaultZone: 'left', folderable: true } as const;
const play = { ...navLeft, defaultFolder: PLAY_NAV_FOLDER_ID } as const;
const manage = { ...navLeft, defaultFolder: DEFAULT_NAV_FOLDER_ID } as const;

export const NAV_REGISTRY: readonly NavItemDef[] = [
    // Top bar
    {
        id: 'logo',
        label: 'GoonHub logo',
        icon: 'heroicons:home',
        bars: TOP_ONLY,
        required: true,
        defaultBar: 'top',
        defaultZone: 'left',
    },
    {
        id: 'command_palette',
        label: 'Search and commands',
        icon: 'heroicons:magnifying-glass',
        folderable: true,
        ...topRight,
    },
    {
        id: 'profile',
        label: 'My profile',
        icon: 'heroicons:user-circle',
        folderable: true,
        ...topRight,
    },
    {
        id: 'shortcuts',
        label: 'Keyboard shortcuts',
        icon: 'heroicons:command-line',
        folderable: true,
        ...topRight,
    },
    { id: 'safe_mode', label: 'Safe mode', icon: 'heroicons:eye', folderable: true, ...topRight },
    {
        id: 'preview_sound',
        label: 'Preview sound',
        icon: 'heroicons:speaker-wave',
        folderable: true,
        ...topRight,
    },
    {
        id: 'job_status',
        label: 'Job status',
        icon: 'heroicons:cpu-chip',
        permission: 'jobs:view_status',
        ...topRight,
    },
    { id: 'presence', label: 'Friends online', icon: 'heroicons:signal', ...topRight },
    {
        id: 'messages',
        label: 'Messages',
        icon: 'heroicons:chat-bubble-oval-left-ellipsis',
        folderable: true,
        to: '/messages',
        ...topRight,
    },
    {
        id: 'friends',
        label: 'Friends',
        icon: 'heroicons:users',
        folderable: true,
        to: '/friends',
        ...topRight,
    },
    {
        id: 'whats_new',
        label: "What's new",
        icon: 'heroicons:sparkles',
        folderable: true,
        to: '/whats-new',
        ...topRight,
    },
    {
        id: 'settings',
        label: 'Settings',
        icon: 'heroicons:cog-6-tooth',
        required: true,
        folderable: true,
        to: '/settings',
        ...topRight,
    },
    {
        id: 'logout',
        label: 'Logout',
        icon: 'heroicons:arrow-right-on-rectangle',
        required: true,
        folderable: true,
        ...topRight,
    },
    // Nav row: the user pages, then the Manage folder
    {
        id: 'search',
        label: 'Search',
        icon: 'heroicons:magnifying-glass',
        to: '/search',
        ...navLeft,
    },
    { id: 'markers', label: 'Markers', icon: 'heroicons:bookmark', to: '/markers', ...navLeft },
    {
        id: 'playlists',
        label: 'Playlists',
        icon: 'heroicons:queue-list',
        to: '/playlists',
        ...navLeft,
    },
    {
        id: 'watch_later',
        label: 'Watch later',
        icon: 'heroicons:clock',
        to: '/watch-later',
        permission: 'watch_later:use',
        ...navLeft,
    },
    {
        id: 'together',
        label: 'Together',
        icon: 'heroicons:users',
        to: '/together',
        permission: 'goon2gether:use',
        ...navLeft,
    },
    {
        id: 'swipe_match',
        label: 'Swipe Match',
        icon: 'heroicons:heart',
        to: '/match',
        permission: 'swipe:use',
        ...play,
    },
    {
        id: 'mosaic',
        label: 'Mosaic',
        icon: 'heroicons:squares-2x2',
        to: '/mosaic',
        permission: 'mosaic:use',
        ...navLeft,
    },
    {
        id: 'pmv',
        label: 'PMV',
        icon: 'heroicons:musical-note',
        to: '/pmv',
        permission: 'pmv:use',
        ...play,
    },
    {
        id: 'library_map',
        label: 'Map',
        icon: 'heroicons:map',
        to: '/map',
        permission: 'library_map:use',
        ...play,
    },
    {
        id: 'duels',
        label: 'Duels',
        icon: 'heroicons:scale',
        to: '/duels',
        permission: 'duels:use',
        ...play,
    },
    {
        id: 'tier_lists',
        label: 'Tier lists',
        icon: 'heroicons:bars-3-bottom-left',
        to: '/tier-lists',
        permission: 'tier_lists:view',
        ...play,
    },
    {
        id: 'tv',
        label: 'TV',
        icon: 'heroicons:tv',
        to: '/tv',
        permission: 'tv:watch',
        ...play,
    },
    {
        id: 'feed',
        label: 'Feed',
        icon: 'heroicons:rss',
        to: '/feed',
        permission: 'feed:view',
        ...navLeft,
    },
    { id: 'history', label: 'History', icon: 'heroicons:clock', to: '/history', ...navLeft },
    { id: 'actors', label: 'Actors', icon: 'heroicons:user-group', to: '/actors', ...navLeft },
    {
        id: 'studios',
        label: 'Studios',
        icon: 'heroicons:building-office-2',
        to: '/studios',
        ...navLeft,
    },
    { id: 'triage', label: 'Triage', icon: 'heroicons:bolt', to: '/triage', ...manage },
    {
        id: 'explorer',
        label: 'Explorer',
        icon: 'heroicons:folder',
        to: '/explorer',
        permission: 'explorer:access',
        ...manage,
    },
    {
        id: 'duplicates',
        label: 'Duplicates',
        icon: 'heroicons:document-duplicate',
        to: '/duplicates',
        permission: 'duplicates:manage',
        ...manage,
    },
    {
        id: 'torrents',
        label: 'Torrents',
        icon: 'heroicons:arrow-down-tray',
        to: '/torrents',
        permission: 'torrents:view',
        ...manage,
    },
];

/** Folders of the default layout: "Play" and the former "Manage" menu. */
export const DEFAULT_NAV_FOLDERS = [
    { id: DEFAULT_NAV_FOLDER_ID, name: 'Manage', icon: 'heroicons:wrench-screwdriver' },
    { id: PLAY_NAV_FOLDER_ID, name: 'Play', icon: 'heroicons:puzzle-piece' },
] as const;

/** Icons offered for the folders in the editor (the server accepts any heroicons name). */
export const NAV_FOLDER_ICONS: readonly string[] = [
    'heroicons:folder',
    'heroicons:wrench-screwdriver',
    'heroicons:squares-2x2',
    'heroicons:star',
    'heroicons:heart',
    'heroicons:fire',
    'heroicons:bolt',
    'heroicons:film',
    'heroicons:bookmark',
    'heroicons:users',
    'heroicons:sparkles',
    'heroicons:cog-6-tooth',
];

export const NAV_ITEMS_BY_ID: ReadonlyMap<string, NavItemDef> = new Map(
    NAV_REGISTRY.map((i) => [i.id, i]),
);

/** Whether a user may see the item. */
export function navItemAllowed(
    item: NavItemDef,
    has: (permission: PermissionName) => boolean,
): boolean {
    return !item.permission || has(item.permission);
}

/** Features that can be turned off server side, hiding the items of their permission. */
export type NavFeature =
    | 'torrents'
    | 'swipe'
    | 'duels'
    | 'pmv'
    | 'library_map'
    | 'tier_lists'
    | 'tv';

/** The feature of a permission, when its items are hidden while that feature is off. */
export const NAV_FEATURE_PERMISSIONS: Partial<Record<PermissionName, NavFeature>> = {
    // the Torrents entry while the qBittorrent integration is disabled (docs/TORRENTS.md)
    'torrents:view': 'torrents',
    // Swipe Match turned off in the instance settings (docs/SWIPE_MATCH.md)
    'swipe:use': 'swipe',
    // the PMV entry while PMVs are turned off (docs/PMV.md)
    'pmv:use': 'pmv',
    // the library map turned off for the instance (docs/LIBRARY_MAP.md)
    'library_map:use': 'library_map',
    // the duels and the tier lists turned off for the instance (docs/DUELS.md)
    'duels:use': 'duels',
    'tier_lists:view': 'tier_lists',
    // the TV entry while the TV is off (docs/TV_CHANNELS.md)
    'tv:watch': 'tv',
};

/**
 * Permission check of the header: like `has`, but a permission whose feature is off counts as
 * missing, so its items are not shown (the layout editor keeps the plain check: the item can
 * still be placed).
 */
export function navPermissionCheck(
    has: (permission: PermissionName) => boolean,
    featureOn: (feature: NavFeature) => boolean,
): (permission: PermissionName) => boolean {
    return (permission) => {
        const feature = NAV_FEATURE_PERMISSIONS[permission];
        return has(permission) && (!feature || featureOn(feature));
    };
}

/** The folder id of a zone entry, or null for an item entry. */
export function navFolderRefId(entry: string): string | null {
    return entry.startsWith(NAV_FOLDER_REF_PREFIX)
        ? entry.slice(NAV_FOLDER_REF_PREFIX.length)
        : null;
}

export function emptyNavLayout(): NavLayout {
    return {
        version: NAV_LAYOUT_VERSION,
        bars: {
            top: { left: [], center: [], right: [] },
            nav: { left: [], center: [], right: [] },
        },
        folders: [],
        hidden: [],
    };
}

/**
 * Layout of a user who never customized the header: today's header (the logo on the left of
 * the top bar, its icons on the right; the user pages in the nav row, then the Manage folder).
 */
export function defaultNavLayout(): NavLayout {
    const layout = emptyNavLayout();
    for (const f of DEFAULT_NAV_FOLDERS) layout.folders.push({ ...f, items: [] });
    for (const item of NAV_REGISTRY) {
        const folder = item.defaultFolder
            ? layout.folders.find((f) => f.id === item.defaultFolder)
            : undefined;
        const zone = layout.bars[item.defaultBar][item.defaultZone];
        if (folder) {
            const ref = NAV_FOLDER_REF_PREFIX + folder.id;
            if (!zone.includes(ref)) zone.push(ref);
            folder.items.push(item.id);
        } else {
            zone.push(item.id);
        }
    }
    return layout;
}
