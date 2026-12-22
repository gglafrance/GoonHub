// Tabs and sub-tabs of the settings page, shared with the command palette. A tab or sub-tab
// with `permissions` is shown when the user has at least one of them; `admin` only places the
// tab in the sidebar's Admin section. Tests in web/tests/settingsTabs.test.ts.
import type { PermissionName } from '~/types/permissions';

export type SettingsTabId =
    | 'account'
    | 'privacy'
    | 'player'
    | 'app'
    | 'appearance'
    | 'homepage'
    | 'navigation'
    | 'tags'
    | 'marker-labels'
    | 'parsing-rules'
    | 'audit'
    | 'users'
    | 'jobs'
    | 'storage'
    | 'workers'
    | 'duplicates'
    | 'tracklists'
    | 'health'
    | 'trash'
    | 'emotes'
    | 'library-map'
    | 'torrents'
    | 'pmv'
    | 'tv'
    | 'announcements'
    | 'swipe-match'
    | 'webhooks'
    | 'duels';

export interface SettingsSubTabConfig {
    icon: string;
    id: string;
    label: string;
    permissions?: PermissionName[];
}

export interface SettingsTabConfig {
    id: SettingsTabId;
    label: string;
    icon: string;
    admin?: boolean;
    permissions?: PermissionName[];
    subTabs?: SettingsSubTabConfig[];
}

export const SETTINGS_TABS: SettingsTabConfig[] = [
    { id: 'account', label: 'Account', icon: 'heroicons:user-circle' },
    { id: 'privacy', label: 'Privacy', icon: 'heroicons:lock-closed' },
    { id: 'player', label: 'Player', icon: 'heroicons:play-circle' },
    {
        id: 'app',
        label: 'App',
        icon: 'heroicons:cog-6-tooth',
        subTabs: [
            { id: 'general', icon: 'heroicons:adjustments-horizontal', label: 'General' },
            { id: 'display', icon: 'heroicons:computer-desktop', label: 'Display' },
            { id: 'sort-defaults', icon: 'heroicons:bars-arrow-down', label: 'Sort Defaults' },
            { id: 'card-template', icon: 'heroicons:rectangle-stack', label: 'Card Template' },
            {
                id: 'search',
                icon: 'heroicons:magnifying-glass',
                label: 'Search',
                permissions: ['settings:manage'],
            },
            {
                id: 'advanced',
                icon: 'heroicons:film',
                label: 'Advanced',
                permissions: ['settings:manage'],
            },
        ],
    },
    {
        id: 'appearance',
        label: 'Appearance',
        icon: 'heroicons:swatch',
        permissions: ['appearance:customize', 'appearance:manage_default'],
    },
    { id: 'homepage', label: 'Homepage', icon: 'heroicons:home' },
    { id: 'navigation', label: 'Navigation', icon: 'heroicons:bars-3' },
    { id: 'tags', label: 'Tags', icon: 'heroicons:tag' },
    {
        id: 'marker-labels',
        label: 'Marker Labels',
        icon: 'heroicons:bookmark',
        permissions: ['marker_labels:manage'],
    },
    { id: 'parsing-rules', label: 'Parsing Rules', icon: 'heroicons:funnel' },
    {
        // Everyone's actions with audit:view, one's own with audit:view_own (docs/AUDIT_LOG.md)
        id: 'audit',
        label: 'Audit log',
        icon: 'heroicons:clipboard-document-list',
        permissions: ['audit:view', 'audit:view_own'],
    },
    {
        id: 'users',
        label: 'Users',
        icon: 'heroicons:users',
        admin: true,
        // invites: the Invites panel (docs/INVITES.md), also for non-admin inviters; sessions:
        // the active sessions of every user (docs/SESSIONS.md)
        permissions: [
            'users:manage',
            'roles:manage',
            'invites:create',
            'invites:manage_all',
            'sessions:view_all',
            'sessions:revoke_everyone',
        ],
        subTabs: [
            {
                id: 'members',
                icon: 'heroicons:users',
                label: 'Users',
                permissions: ['users:manage'],
            },
            {
                id: 'roles',
                icon: 'heroicons:shield-check',
                label: 'Roles',
                permissions: ['users:manage', 'roles:manage'],
            },
            {
                id: 'invites',
                icon: 'heroicons:envelope',
                label: 'Invitations',
                permissions: ['invites:create', 'invites:manage_all'],
            },
            {
                id: 'sessions',
                icon: 'heroicons:device-phone-mobile',
                label: 'All sessions',
                permissions: ['sessions:view_all', 'sessions:revoke_everyone'],
            },
        ],
    },
    {
        id: 'jobs',
        label: 'Jobs',
        icon: 'heroicons:queue-list',
        admin: true,
        permissions: ['jobs:manage'],
        subTabs: [
            { id: 'manual', icon: 'heroicons:play', label: 'Manual' },
            { id: 'history', icon: 'heroicons:clock', label: 'History' },
            { id: 'workers', icon: 'heroicons:cpu-chip', label: 'Workers' },
            { id: 'scheduling', icon: 'heroicons:calendar-days', label: 'Scheduling' },
            { id: 'processing', icon: 'heroicons:cog-6-tooth', label: 'Processing' },
            { id: 'triggers', icon: 'heroicons:bolt', label: 'Triggers' },
            { id: 'retry', icon: 'heroicons:arrow-path', label: 'Retry' },
            { id: 'dlq', icon: 'heroicons:inbox-stack', label: 'DLQ' },
            { id: 'failing', icon: 'heroicons:exclamation-triangle', label: 'Failing' },
        ],
    },
    {
        id: 'storage',
        label: 'Storage',
        icon: 'heroicons:folder',
        admin: true,
        permissions: ['storage:manage'],
    },
    {
        id: 'workers',
        label: 'Workers',
        icon: 'heroicons:server-stack',
        admin: true,
        permissions: ['jobs:manage'],
    },
    {
        id: 'duplicates',
        label: 'Duplicates',
        icon: 'heroicons:document-duplicate',
        admin: true,
        permissions: ['duplicates:manage'],
    },
    {
        // Features computed from the stored fingerprints (docs/TRACKLISTS.md)
        id: 'tracklists',
        label: 'Tracklists',
        icon: 'heroicons:queue-list',
        admin: true,
        permissions: ['analysis:manage', 'tracklist:edit'],
    },
    {
        id: 'health',
        label: 'Health',
        icon: 'heroicons:heart',
        admin: true,
        // the Corrupt files section (integrity checks) is shown with integrity:view alone
        permissions: ['library:health', 'integrity:view'],
    },
    {
        id: 'trash',
        label: 'Trash',
        icon: 'heroicons:trash',
        admin: true,
        permissions: ['trash:manage'],
    },
    {
        id: 'emotes',
        label: 'Emotes',
        icon: 'heroicons:face-smile',
        admin: true,
        permissions: ['emotes:manage'],
    },
    {
        // Watched threshold, zones and expeditions of the library map (docs/LIBRARY_MAP.md)
        id: 'library-map',
        label: 'Library map',
        icon: 'heroicons:map',
        admin: true,
        permissions: ['library_map:manage'],
    },
    {
        // TV channels (docs/TV_CHANNELS.md)
        id: 'tv',
        label: 'TV',
        icon: 'heroicons:tv',
        admin: true,
        permissions: ['tv:manage_settings', 'tv:manage_channels'],
        subTabs: [
            {
                id: 'general',
                icon: 'heroicons:adjustments-horizontal',
                label: 'General',
                permissions: ['tv:manage_settings'],
            },
            {
                id: 'channels',
                icon: 'heroicons:tv',
                label: 'Channels',
                permissions: ['tv:manage_channels'],
            },
        ],
    },
    {
        // qBittorrent integration (docs/TORRENTS.md); features add their settings as their own
        // sections or sub-tabs here
        id: 'torrents',
        label: 'Torrents',
        icon: 'heroicons:arrow-down-tray',
        admin: true,
        permissions: [
            'torrents:integration',
            'torrents:client_settings',
            'torrents:link',
            'torrents:policies',
            'torrents:indexer_manage',
        ],
        subTabs: [
            {
                id: 'integration',
                icon: 'heroicons:puzzle-piece',
                label: 'Integration',
                permissions: ['torrents:integration'],
            },
            {
                id: 'qbittorrent',
                icon: 'heroicons:arrow-down-tray',
                label: 'qBittorrent',
                permissions: ['torrents:client_settings'],
            },
            {
                id: 'library',
                icon: 'heroicons:link',
                label: 'Library',
                permissions: ['torrents:link'],
            },
            {
                id: 'seeding',
                icon: 'heroicons:arrow-up-tray',
                label: 'Seeding',
                permissions: ['torrents:policies'],
            },
            {
                id: 'operations',
                icon: 'heroicons:wrench-screwdriver',
                label: 'Operations',
                permissions: ['torrents:policies'],
            },
            {
                id: 'previews',
                icon: 'heroicons:photo',
                label: 'Previews',
                permissions: ['torrents:integration'],
            },
            // Tracker index accounts, proxies, exclusions (docs/TRACKER_INDEX.md)
            {
                id: 'trackers',
                icon: 'heroicons:globe-alt',
                label: 'Trackers',
                permissions: ['torrents:indexer_manage'],
            },
        ],
    },
    {
        id: 'announcements',
        label: 'Announcements',
        icon: 'heroicons:megaphone',
        admin: true,
        permissions: ['announcements:publish', 'announcements:manage'],
    },
    {
        // Swipe Match (docs/SWIPE_MATCH.md): on or off, limits, session lifetime
        id: 'swipe-match',
        label: 'Swipe Match',
        icon: 'heroicons:heart',
        admin: true,
        permissions: ['swipe:configure'],
    },
    {
        // PMV generator (docs/PMV.md)
        id: 'pmv',
        label: 'PMV',
        icon: 'heroicons:musical-note',
        admin: true,
        permissions: ['pmv:manage'],
    },
    {
        // Discord webhooks (docs/WEBHOOKS.md): view reads, manage edits
        id: 'webhooks',
        label: 'Webhooks',
        icon: 'heroicons:bell-alert',
        admin: true,
        permissions: ['webhooks:view', 'webhooks:manage'],
    },
    {
        // On/off and limits of the duels and tier lists (docs/DUELS.md, docs/TIER_LISTS.md)
        id: 'duels',
        label: 'Duels & tier lists',
        icon: 'heroicons:scale',
        admin: true,
        permissions: ['settings:manage'],
    },
];

type PermissionCheck = (permission: PermissionName) => boolean;

/** True when the entry has no permission requirement or the user has one of them. */
export function settingsEntryAllowed(
    entry: { permissions?: readonly PermissionName[] },
    has: PermissionCheck,
): boolean {
    return !entry.permissions || entry.permissions.some((p) => has(p));
}

/** Sub-tabs of a tab the user can open. */
export function visibleSettingsSubTabs(
    tab: SettingsTabConfig,
    has: PermissionCheck,
): SettingsSubTabConfig[] {
    return (tab.subTabs ?? []).filter((st) => settingsEntryAllowed(st, has));
}

/** Tabs the user can open; a tab whose sub-tabs are all hidden is hidden too. */
export function visibleSettingsTabs(
    tabs: readonly SettingsTabConfig[],
    has: PermissionCheck,
): SettingsTabConfig[] {
    return tabs.filter(
        (tab) =>
            settingsEntryAllowed(tab, has) &&
            (!tab.subTabs || visibleSettingsSubTabs(tab, has).length > 0),
    );
}

export const SETTINGS_SPACES = {
    personal: 'My settings',
    instance: 'Instance',
    operations: 'Operations',
} as const;
export type SettingsSpace = keyof typeof SETTINGS_SPACES;

export function settingsDestinations(has: PermissionCheck) {
    const entries: {
        tab: SettingsTabId;
        sub: string;
        space: SettingsSpace;
        group: string;
        label: string;
        icon: string;
        keywords: string;
        to: string;
    }[] = [];
    for (const tab of visibleSettingsTabs(SETTINGS_TABS, has)) {
        function add(
            space: SettingsSpace,
            group: string,
            label = tab.label,
            sub = '',
            keywords = '',
        ) {
            const to =
                '/settings?tab=' +
                tab.id +
                (sub ? '&subtab=' + sub : '') +
                (space === 'instance' && ['appearance', 'tags'].includes(tab.id)
                    ? '&scope=instance'
                    : '');
            entries.push({
                tab: tab.id,
                sub,
                space,
                group,
                label,
                icon: subs.find((item) => item.id === sub)?.icon ?? tab.icon,
                keywords: [tab.label, sub, keywords].join(' '),
                to,
            });
        }
        const subs = visibleSettingsSubTabs(tab, has);
        switch (tab.id) {
            case 'account':
                add('personal', 'Account', 'Account & security', '', 'password sessions');
                break;
            case 'privacy':
                add('personal', 'Account');
                break;
            case 'audit':
                if (has('audit:view')) add('operations', 'Monitoring');
                else add('personal', 'Account', 'My activity');
                break;
            case 'appearance':
                if (has('appearance:customize'))
                    add('personal', 'Experience', 'Appearance', '', 'theme accent');
                if (has('appearance:manage_default'))
                    add('instance', 'Community', 'Default appearance', '', 'theme accent');
                break;
            case 'player':
            case 'homepage':
            case 'navigation':
                add('personal', 'Experience');
                break;
            case 'app':
                for (const st of subs) {
                    if (st.id === 'advanced')
                        add(
                            'instance',
                            'Media',
                            'Playback & limits',
                            st.id,
                            'transcoding playlists metadata',
                        );
                    else if (st.id === 'search') add('instance', 'Media', 'Search index', st.id);
                    else
                        add(
                            'personal',
                            'Browsing',
                            st.id === 'general' ? 'Pagination & markers' : st.label,
                            st.id,
                        );
                }
                break;
            case 'tags':
                add('personal', 'Browsing', 'Tag sorting');
                if (has('tags:manage'))
                    add('instance', 'Library', 'Shared tags', '', 'merge colors');
                break;
            case 'parsing-rules':
                add('personal', 'Browsing', 'File naming rules');
                break;
            case 'users':
                for (const st of subs) add('instance', 'Access', st.label, st.id);
                break;
            case 'jobs':
                for (const st of subs) {
                    if (['manual', 'history', 'dlq', 'failing'].includes(st.id))
                        add(
                            'operations',
                            'Jobs',
                            (
                                {
                                    manual: 'Run jobs',
                                    history: 'Job history',
                                    dlq: 'Dead letter queue',
                                    failing: 'Failing jobs',
                                } as Record<string, string>
                            )[st.id]!,
                            st.id,
                        );
                    else
                        add(
                            'instance',
                            'Automation',
                            st.id === 'workers' ? 'Worker pools' : st.label,
                            st.id,
                        );
                }
                break;
            case 'workers':
                add('instance', 'Automation', 'Remote workers');
                break;
            case 'health':
                add('operations', 'Monitoring');
                break;
            case 'duplicates':
            case 'trash':
                add('operations', 'Maintenance');
                break;
            case 'emotes':
            case 'announcements':
            case 'pmv':
                add('instance', 'Community');
                break;
            case 'swipe-match':
                add('instance', 'Community', tab.label, '', 'deck participants limits');
                break;
            case 'duels':
                add('instance', 'Community', tab.label, '', 'ranking limits versus');
                break;
            case 'webhooks':
                add('instance', 'Integrations');
                break;
            case 'tracklists':
                add('instance', 'Media', tab.label, '', 'fingerprint analysis compilation');
                break;
            case 'torrents':
                for (const st of subs) add('instance', 'Torrents', st.label, st.id);
                break;
            case 'tv':
                for (const st of subs) add('instance', 'TV', st.label, st.id);
                break;
            default:
                add('instance', 'Library');
        }
    }
    return entries;
}
