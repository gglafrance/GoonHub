// Sections and pages of the settings, shared with the command palette (docs/SETTINGS.md). A
// section is an entry of the sidebar, its pages are the tabs at the top of the content. The
// sidebar is meant to fit on a screen: a new page goes into an existing section when it can.
// Pages are addressed by ?tab=&subtab= (&scope= when a tab exists for the account and for the
// server): keep these stable, other pages link to them. Tests in web/tests/settingsTabs.test.ts.
import type { PermissionName } from '~/types/permissions';

export type SettingsGroup = 'you' | 'server';

export const SETTINGS_GROUPS: Record<SettingsGroup, string> = {
    you: 'You',
    server: 'Server',
};

export interface SettingsPage {
    label: string;
    /** One sentence under the title. */
    description: string;
    tab: string;
    sub?: string;
    scope?: 'instance';
    /** Shown with at least one of them. */
    permissions?: PermissionName[];
    /** Hidden with this permission (the full version of the page is somewhere else). */
    unless?: PermissionName;
    /** Tables and boards use the whole width; forms keep a readable line length. */
    wide?: boolean;
    keywords?: string;
}

export interface SettingsSection {
    id: string;
    label: string;
    icon: string;
    group: SettingsGroup;
    pages: SettingsPage[];
}

export const SETTINGS_SECTIONS: SettingsSection[] = [
    {
        id: 'account',
        label: 'Account',
        icon: 'heroicons:user-circle',
        group: 'you',
        pages: [
            {
                label: 'Sign-in & devices',
                description: 'Your username, your password and where you are signed in.',
                tab: 'account',
                keywords: 'account security password username sessions devices',
            },
            {
                // Everyone's actions are in People > Audit log (docs/AUDIT_LOG.md)
                label: 'My activity',
                description: 'What was done with your account.',
                tab: 'audit',
                permissions: ['audit:view_own'],
                unless: 'audit:view',
                wide: true,
                keywords: 'audit log',
            },
        ],
    },
    {
        id: 'privacy',
        label: 'Privacy',
        icon: 'heroicons:lock-closed',
        group: 'you',
        pages: [
            {
                label: 'Privacy',
                description: 'Who sees your profile and activity, and who can reach you.',
                tab: 'privacy',
                keywords: 'friends followers visibility invisible messages',
            },
        ],
    },
    {
        id: 'player',
        label: 'Player',
        icon: 'heroicons:play-circle',
        group: 'you',
        pages: [
            {
                label: 'Player',
                description: 'How videos play and what the player shows.',
                tab: 'player',
                keywords: 'playback video volume',
            },
        ],
    },
    {
        id: 'appearance',
        label: 'Appearance',
        icon: 'heroicons:swatch',
        group: 'you',
        pages: [
            {
                label: 'Appearance',
                description: 'The theme and accent color of your account, on every device.',
                tab: 'appearance',
                permissions: ['appearance:customize'],
                keywords: 'theme dark color',
            },
        ],
    },
    {
        id: 'browsing',
        label: 'Browsing',
        icon: 'heroicons:squares-2x2',
        group: 'you',
        pages: [
            {
                label: 'Lists & markers',
                description: 'Pages, dates, markers and keyboard.',
                tab: 'app',
                sub: 'general',
                keywords: 'general pagination',
            },
            {
                label: 'Layout',
                description: 'How dense and how wide the lists are.',
                tab: 'app',
                sub: 'display',
                keywords: 'display grid table columns density width',
            },
            {
                label: 'Sorting',
                description: 'The order used until you pick another one on the page.',
                tab: 'app',
                sub: 'sort-defaults',
                keywords: 'sort order tags default',
            },
            {
                label: 'Video cards',
                description: 'What the cards of the grids show.',
                tab: 'app',
                sub: 'card-template',
                keywords: 'card template badges',
            },
        ],
    },
    {
        id: 'homepage',
        label: 'Homepage',
        icon: 'heroicons:home',
        group: 'you',
        pages: [
            {
                label: 'Homepage',
                description: 'The tabs and sections of your homepage.',
                tab: 'homepage',
                keywords: 'widgets sections',
            },
        ],
    },
    {
        id: 'navigation',
        label: 'Menu',
        icon: 'heroicons:bars-3',
        group: 'you',
        pages: [
            {
                label: 'Menu',
                description: 'What the header shows, in which order and in which folders.',
                tab: 'navigation',
                keywords: 'navigation header bar folders',
            },
        ],
    },
    {
        id: 'parsing-rules',
        label: 'Filename rules',
        icon: 'heroicons:funnel',
        group: 'you',
        pages: [
            {
                label: 'Filename rules',
                description: 'Clean the file names before they are searched on PornDB.',
                tab: 'parsing-rules',
                keywords: 'parsing presets regex naming',
            },
        ],
    },
    {
        id: 'general',
        label: 'General',
        icon: 'heroicons:adjustments-horizontal',
        group: 'server',
        pages: [
            {
                label: 'Playback & limits',
                description: 'Conversion of the videos, link previews and limits per account.',
                tab: 'app',
                sub: 'advanced',
                permissions: ['settings:manage'],
                keywords: 'advanced transcoding cache playlists mosaics metadata',
            },
            {
                label: 'Search',
                description: 'The search index and how many results it returns.',
                tab: 'app',
                sub: 'search',
                permissions: ['settings:manage'],
                keywords: 'meilisearch index reindex',
            },
            {
                label: 'Default look',
                description: 'For the people who have not picked their own theme.',
                tab: 'appearance',
                scope: 'instance',
                permissions: ['appearance:manage_default'],
                keywords: 'theme accent appearance',
            },
        ],
    },
    {
        id: 'library',
        label: 'Library',
        icon: 'heroicons:folder',
        group: 'server',
        pages: [
            {
                label: 'Storage',
                description: 'The folders the videos are read from.',
                tab: 'storage',
                permissions: ['storage:manage'],
                wide: true,
                keywords: 'paths folders disk',
            },
            {
                // the Corrupt files section (integrity checks) is shown with integrity:view alone
                label: 'Health',
                description: 'Missing, unreadable and incomplete videos.',
                tab: 'health',
                permissions: ['library:health', 'integrity:view'],
                wide: true,
                keywords: 'corrupt files integrity issues',
            },
            {
                label: 'Duplicates',
                description: 'How similar two videos must be to count as duplicates.',
                tab: 'duplicates',
                permissions: ['duplicates:manage'],
                keywords: 'fingerprint thresholds copies',
            },
            {
                // Features computed from the stored fingerprints (docs/TRACKLISTS.md)
                label: 'Tracklists',
                description: 'Finds which videos a compilation is made of.',
                tab: 'tracklists',
                permissions: ['analysis:manage', 'tracklist:edit'],
                keywords: 'fingerprint analysis compilation',
            },
            {
                label: 'Trash',
                description: 'Deleted videos, until they are removed for good.',
                tab: 'trash',
                permissions: ['trash:manage'],
                wide: true,
                keywords: 'deleted restore',
            },
        ],
    },
    {
        id: 'tags',
        label: 'Tags & labels',
        icon: 'heroicons:tag',
        group: 'server',
        pages: [
            {
                label: 'Tags',
                description: 'Create, rename, color and merge the tags of the library.',
                tab: 'tags',
                scope: 'instance',
                permissions: ['tags:manage'],
                wide: true,
                keywords: 'shared merge colors duplicates',
            },
            {
                label: 'Marker labels',
                description: 'The labels offered when someone adds a marker.',
                tab: 'marker-labels',
                permissions: ['marker_labels:manage'],
                wide: true,
            },
        ],
    },
    {
        id: 'jobs',
        label: 'Jobs',
        icon: 'heroicons:queue-list',
        group: 'server',
        pages: [
            {
                label: 'Run',
                description: 'Scan the library or process the videos again.',
                tab: 'jobs',
                sub: 'manual',
                permissions: ['jobs:manage'],
                keywords: 'manual scan start',
            },
            {
                label: 'History',
                description: 'What is running, what is waiting and what is done.',
                tab: 'jobs',
                sub: 'history',
                permissions: ['jobs:manage'],
                wide: true,
                keywords: 'active queue cancel purge',
            },
            {
                label: 'Failing',
                description: 'The videos whose jobs keep failing.',
                tab: 'jobs',
                sub: 'failing',
                permissions: ['jobs:manage'],
                wide: true,
                keywords: 'errors',
            },
            {
                label: 'Dead letters',
                description: 'Jobs that failed after every retry.',
                tab: 'jobs',
                sub: 'dlq',
                permissions: ['jobs:manage'],
                wide: true,
                keywords: 'dlq queue abandoned',
            },
        ],
    },
    {
        id: 'processing',
        label: 'Processing',
        icon: 'heroicons:cpu-chip',
        group: 'server',
        pages: [
            {
                label: 'Worker pools',
                description: 'How many jobs of each kind run at once on this server.',
                tab: 'jobs',
                sub: 'workers',
                permissions: ['jobs:manage'],
                keywords: 'concurrency pools',
            },
            {
                label: 'Schedule',
                description: 'When and in which order the queued jobs run.',
                tab: 'jobs',
                sub: 'scheduling',
                permissions: ['jobs:manage'],
                wide: true,
                keywords: 'scheduling quiet hours priority timezone',
            },
            {
                label: 'Quality',
                description: 'Thumbnails, sprites and previews of the next videos processed.',
                tab: 'jobs',
                sub: 'processing',
                permissions: ['jobs:manage'],
                keywords: 'processing thumbnails sprites previews',
            },
            {
                label: 'Triggers',
                description: 'What starts each step of the processing.',
                tab: 'jobs',
                sub: 'triggers',
                permissions: ['jobs:manage'],
                keywords: 'cron import',
            },
            {
                label: 'Retries',
                description: 'How often a failed job is tried again.',
                tab: 'jobs',
                sub: 'retry',
                permissions: ['jobs:manage'],
                keywords: 'retry delay backoff',
            },
            {
                label: 'Remote workers',
                description: 'Other machines that process videos for this server.',
                tab: 'workers',
                permissions: ['jobs:manage'],
                wide: true,
                keywords: 'token routing gpu',
            },
        ],
    },
    {
        id: 'people',
        label: 'People',
        icon: 'heroicons:users',
        group: 'server',
        pages: [
            {
                label: 'Users',
                description: 'The accounts, their roles and their own permissions.',
                tab: 'users',
                sub: 'members',
                permissions: ['users:manage'],
                wide: true,
                keywords: 'members accounts password',
            },
            {
                label: 'Roles',
                description: 'What each role allows.',
                tab: 'users',
                sub: 'roles',
                permissions: ['users:manage', 'roles:manage'],
                wide: true,
                keywords: 'permissions rbac',
            },
            {
                // docs/INVITES.md, also for the inviters who are not admins
                label: 'Invitations',
                description: 'Links that let someone create an account.',
                tab: 'users',
                sub: 'invites',
                permissions: ['invites:create', 'invites:manage_all'],
                wide: true,
                keywords: 'invites link',
            },
            {
                // docs/SESSIONS.md
                label: 'Sessions',
                description: 'Every device signed in, for all accounts.',
                tab: 'users',
                sub: 'sessions',
                permissions: ['sessions:view_all', 'sessions:revoke_everyone'],
                wide: true,
                keywords: 'devices sign out revoke',
            },
            {
                label: 'Audit log',
                description: 'Who did what, and when.',
                tab: 'audit',
                permissions: ['audit:view'],
                wide: true,
                keywords: 'activity actions',
            },
        ],
    },
    {
        id: 'play',
        label: 'Play',
        icon: 'heroicons:puzzle-piece',
        group: 'server',
        pages: [
            {
                label: 'TV',
                description: 'On or off, how the programmes are planned and the chat.',
                tab: 'tv',
                sub: 'general',
                permissions: ['tv:manage_settings'],
                keywords: 'television schedule guide',
            },
            {
                label: 'TV channels',
                description: 'What each channel broadcasts.',
                tab: 'tv',
                sub: 'channels',
                permissions: ['tv:manage_channels'],
                wide: true,
                keywords: 'television',
            },
            {
                // docs/SWIPE_MATCH.md
                label: 'Swipe Match',
                description: 'On or off, and the limits of the sessions.',
                tab: 'swipe-match',
                permissions: ['swipe:configure'],
                keywords: 'deck participants limits',
            },
            {
                // docs/PMV.md
                label: 'PMV',
                description: 'On or off, and the limits of the music videos people make.',
                tab: 'pmv',
                permissions: ['pmv:manage'],
                keywords: 'music video generator',
            },
            {
                // docs/DUELS.md, docs/TIER_LISTS.md
                label: 'Duels & tier lists',
                description: 'On or off, and the limits of the rankings.',
                tab: 'duels',
                permissions: ['settings:manage'],
                keywords: 'ranking limits versus',
            },
            {
                // docs/LIBRARY_MAP.md
                label: 'Library map',
                description: 'When a video counts as explored, and the size of the expeditions.',
                tab: 'library-map',
                permissions: ['library_map:manage'],
                keywords: 'fog zones expeditions',
            },
        ],
    },
    {
        id: 'community',
        label: 'Community',
        icon: 'heroicons:megaphone',
        group: 'server',
        pages: [
            {
                label: 'Announcements',
                description: "Messages shown to everyone in What's new.",
                tab: 'announcements',
                permissions: ['announcements:publish', 'announcements:manage'],
                keywords: 'news',
            },
            {
                label: 'Emotes',
                description: 'The custom emotes of the Goon2gether chat.',
                tab: 'emotes',
                permissions: ['emotes:manage'],
                keywords: 'chat goon2gether',
            },
            {
                // docs/WEBHOOKS.md: view reads, manage edits
                label: 'Webhooks',
                description: 'Posts to Discord when something happens here.',
                tab: 'webhooks',
                permissions: ['webhooks:view', 'webhooks:manage'],
                keywords: 'discord notifications',
            },
        ],
    },
    {
        // docs/TORRENTS.md; features add their settings as their own page here
        id: 'torrents',
        label: 'Torrents',
        icon: 'heroicons:arrow-down-tray',
        group: 'server',
        pages: [
            {
                label: 'Connection',
                description: 'The qBittorrent client GoonHub talks to.',
                tab: 'torrents',
                sub: 'integration',
                permissions: ['torrents:integration'],
                keywords: 'integration url password mappings',
            },
            {
                label: 'qBittorrent',
                description: 'The preferences of the client itself.',
                tab: 'torrents',
                sub: 'qbittorrent',
                permissions: ['torrents:client_settings'],
                keywords: 'client preferences speed',
            },
            {
                label: 'Library links',
                description: 'How torrents and videos are linked together.',
                tab: 'torrents',
                sub: 'library',
                permissions: ['torrents:link'],
                keywords: 'import backfill inheritance deletion',
            },
            {
                label: 'Seeding',
                description: 'Which torrents seed, and for how long.',
                tab: 'torrents',
                sub: 'seeding',
                permissions: ['torrents:policies'],
                wide: true,
                keywords: 'rotation ratio policies',
            },
            {
                label: 'Operations',
                description: 'Disk guard and speed limits.',
                tab: 'torrents',
                sub: 'operations',
                permissions: ['torrents:policies'],
                keywords: 'throttle disk',
            },
            {
                label: 'Previews',
                description: 'Watching a video before it is fully downloaded.',
                tab: 'torrents',
                sub: 'previews',
                permissions: ['torrents:integration'],
            },
            {
                // docs/TRACKER_INDEX.md
                label: 'Trackers',
                description: 'Tracker accounts, proxies and exclusions.',
                tab: 'torrents',
                sub: 'trackers',
                permissions: ['torrents:indexer_manage'],
                wide: true,
                keywords: 'index crawl cookies',
            },
        ],
    },
];

type PermissionCheck = (permission: PermissionName) => boolean;

export function settingsPageAllowed(page: SettingsPage, has: PermissionCheck): boolean {
    if (page.unless && has(page.unless)) return false;
    return !page.permissions || page.permissions.some((p) => has(p));
}

/** Sections with the pages the user can open; a section without any is hidden. */
export function visibleSettingsSections(
    has: PermissionCheck,
    sections: readonly SettingsSection[] = SETTINGS_SECTIONS,
): SettingsSection[] {
    return sections
        .map((s) => ({ ...s, pages: s.pages.filter((p) => settingsPageAllowed(p, has)) }))
        .filter((s) => s.pages.length > 0);
}

/** Stable key of a page, also the key of its component and of its search index. */
export function settingsPageKey(page: Pick<SettingsPage, 'tab' | 'sub' | 'scope'>): string {
    return page.tab + (page.sub ? '/' + page.sub : '') + (page.scope ? '@' + page.scope : '');
}

export function settingsPageLink(page: SettingsPage): string {
    return (
        '/settings?tab=' +
        page.tab +
        (page.sub ? '&subtab=' + page.sub : '') +
        (page.scope ? '&scope=' + page.scope : '')
    );
}

export interface SettingsQuery {
    tab?: unknown;
    subtab?: unknown;
    scope?: unknown;
}
export interface SettingsLocation {
    section: SettingsSection;
    page: SettingsPage;
}

/**
 * Page of a URL among the visible sections: the exact one, else the first of the same tab
 * (links without a sub-tab), else null (no tab, unknown tab or no permission).
 */
export function findSettingsPage(
    sections: readonly SettingsSection[],
    query: SettingsQuery,
): SettingsLocation | null {
    const all = sections.flatMap((section) => section.pages.map((page) => ({ section, page })));
    // The tag sorting used to be the personal side of the Tags tab
    const alias = query.tab === 'tags' && !all.some((e) => e.page.tab === 'tags');
    const tab = alias ? 'app' : query.tab;
    const sub = alias ? 'sort-defaults' : query.subtab;
    const sameTab = all.filter((e) => e.page.tab === tab);
    const sameSub = sameTab.filter((e) => e.page.sub === (sub || undefined));
    return (
        sameSub.find((e) => e.page.scope === (query.scope || undefined)) ??
        sameSub[0] ??
        sameTab[0] ??
        null
    );
}

/** A section with one page has no tabs: its page goes by the name of the section. */
export function settingsPageTitle({ section, page }: SettingsLocation): string {
    return section.pages.length === 1 && section.label !== page.label
        ? `${section.label}: ${page.label}`
        : page.label;
}
