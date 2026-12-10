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
    | 'health'
    | 'trash'
    | 'emotes'
    | 'torrents'
    | 'announcements'
    | 'webhooks';

export interface SettingsSubTabConfig {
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
            { id: 'general', label: 'General' },
            { id: 'display', label: 'Display' },
            { id: 'sort-defaults', label: 'Sort Defaults' },
            { id: 'card-template', label: 'Card Template' },
            { id: 'search', label: 'Search', permissions: ['settings:manage'] },
            { id: 'advanced', label: 'Advanced', permissions: ['settings:manage'] },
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
    },
    {
        id: 'jobs',
        label: 'Jobs',
        icon: 'heroicons:queue-list',
        admin: true,
        permissions: ['jobs:manage'],
        subTabs: [
            { id: 'manual', label: 'Manual' },
            { id: 'history', label: 'History' },
            { id: 'workers', label: 'Workers' },
            { id: 'scheduling', label: 'Scheduling' },
            { id: 'processing', label: 'Processing' },
            { id: 'triggers', label: 'Triggers' },
            { id: 'retry', label: 'Retry' },
            { id: 'dlq', label: 'DLQ' },
            { id: 'failing', label: 'Failing' },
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
            { id: 'integration', label: 'Integration', permissions: ['torrents:integration'] },
            { id: 'qbittorrent', label: 'qBittorrent', permissions: ['torrents:client_settings'] },
            { id: 'library', label: 'Library', permissions: ['torrents:link'] },
            { id: 'seeding', label: 'Seeding', permissions: ['torrents:policies'] },
            { id: 'operations', label: 'Operations', permissions: ['torrents:policies'] },
            { id: 'previews', label: 'Previews', permissions: ['torrents:integration'] },
            // Tracker index accounts, proxies, exclusions (docs/TRACKER_INDEX.md)
            { id: 'trackers', label: 'Trackers', permissions: ['torrents:indexer_manage'] },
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
        // Discord webhooks (docs/WEBHOOKS.md): view reads, manage edits
        id: 'webhooks',
        label: 'Webhooks',
        icon: 'heroicons:bell-alert',
        admin: true,
        permissions: ['webhooks:view', 'webhooks:manage'],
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
