import { describe, expect, test } from 'bun:test';
import {
    SETTINGS_TABS,
    settingsDestinations,
    settingsEntryAllowed,
    visibleSettingsSubTabs,
    visibleSettingsTabs,
    type SettingsTabConfig,
} from '../app/utils/settingsTabs';
import type { PermissionName } from '../app/types/permissions';

const withPermissions =
    (...granted: PermissionName[]) =>
    (permission: PermissionName) =>
        granted.includes(permission);

const ids = (tabs: { id: string }[]) => tabs.map((t) => t.id);

describe('settingsEntryAllowed', () => {
    test('an entry without permissions is always allowed', () => {
        expect(settingsEntryAllowed({}, withPermissions())).toBe(true);
    });

    test('one of the permissions is enough', () => {
        const entry = { permissions: ['users:manage', 'roles:manage'] as PermissionName[] };
        expect(settingsEntryAllowed(entry, withPermissions('roles:manage'))).toBe(true);
        expect(settingsEntryAllowed(entry, withPermissions('jobs:manage'))).toBe(false);
    });
});

describe('visibleSettingsTabs', () => {
    test('a regular user only gets the personal tabs', () => {
        expect(ids(visibleSettingsTabs(SETTINGS_TABS, withPermissions('scenes:view')))).toEqual([
            'account',
            'privacy',
            'player',
            'app',
            'homepage',
            'navigation',
            'tags',
            'parsing-rules',
        ]);
    });

    test('the audit log needs audit:view or audit:view_own (not an admin tab)', () => {
        for (const perm of ['audit:view', 'audit:view_own'] as const) {
            const tabs = visibleSettingsTabs(SETTINGS_TABS, withPermissions('scenes:view', perm));
            expect(ids(tabs)).toContain('audit');
            expect(tabs.find((t) => t.id === 'audit')?.admin).toBeUndefined();
        }
        expect(
            ids(visibleSettingsTabs(SETTINGS_TABS, withPermissions('audit:export'))),
        ).not.toContain('audit');
    });

    test('the tracklists are open to the editors and to the analysis managers', () => {
        for (const perm of ['analysis:manage', 'tracklist:edit'] as const) {
            const found = settingsDestinations(withPermissions(perm)).filter(
                (d) => d.tab === 'tracklists',
            );
            expect(found.map((d) => d.label)).toEqual(['Tracklists']);
        }
        expect(
            ids(visibleSettingsTabs(SETTINGS_TABS, withPermissions('scenes:view'))),
        ).not.toContain('tracklists');
    });

    test('the webhooks tab is an admin tab for webhooks:view or webhooks:manage', () => {
        for (const perm of ['webhooks:view', 'webhooks:manage'] as const) {
            const tabs = visibleSettingsTabs(SETTINGS_TABS, withPermissions(perm));
            expect(tabs.find((t) => t.id === 'webhooks')?.admin).toBe(true);
        }
        expect(
            ids(visibleSettingsTabs(SETTINGS_TABS, withPermissions('scenes:view'))),
        ).not.toContain('webhooks');
    });

    test('appearance needs appearance:customize or appearance:manage_default', () => {
        for (const perm of ['appearance:customize', 'appearance:manage_default'] as const) {
            const tabs = visibleSettingsTabs(SETTINGS_TABS, withPermissions('scenes:view', perm));
            expect(ids(tabs)).toContain('appearance');
            expect(tabs.find((t) => t.id === 'appearance')?.admin).toBeUndefined();
        }
        expect(
            ids(visibleSettingsTabs(SETTINGS_TABS, withPermissions('appearance:custom_accent'))),
        ).not.toContain('appearance');
    });

    test('marker labels need marker_labels:manage (not an admin tab)', () => {
        const tabs = visibleSettingsTabs(
            SETTINGS_TABS,
            withPermissions('scenes:view', 'marker_labels:manage'),
        );
        expect(ids(tabs)).toContain('marker-labels');
        expect(tabs.find((t) => t.id === 'marker-labels')?.admin).toBeUndefined();
    });

    test('the users tab opens for inviters too (Invites panel)', () => {
        expect(
            ids(visibleSettingsTabs(SETTINGS_TABS, withPermissions('invites:create'))),
        ).toContain('users');
        expect(
            ids(visibleSettingsTabs(SETTINGS_TABS, withPermissions('invites:manage_all'))),
        ).toContain('users');
    });

    test('each admin tab follows its own permission', () => {
        const tabs = visibleSettingsTabs(
            SETTINGS_TABS,
            withPermissions('jobs:manage', 'trash:manage', 'roles:manage'),
        );
        expect(ids(tabs.filter((t) => t.admin))).toEqual(['users', 'jobs', 'workers', 'trash']);
    });

    test('the users tab also opens for the session administrators', () => {
        const regular = withPermissions('scenes:view', 'sessions:view_own', 'sessions:revoke_own');
        expect(ids(visibleSettingsTabs(SETTINGS_TABS, regular))).not.toContain('users');
        expect(
            ids(visibleSettingsTabs(SETTINGS_TABS, withPermissions('sessions:view_all'))),
        ).toContain('users');
        expect(
            ids(visibleSettingsTabs(SETTINGS_TABS, withPermissions('sessions:revoke_everyone'))),
        ).toContain('users');
    });

    test('the duels and tier lists tab needs settings:manage, in Instance > Community', () => {
        expect(
            ids(visibleSettingsTabs(SETTINGS_TABS, withPermissions('scenes:view'))),
        ).not.toContain('duels');
        const entry = settingsDestinations(withPermissions('settings:manage')).find(
            (d) => d.tab === 'duels',
        );
        expect(entry).toMatchObject({ space: 'instance', group: 'Community' });
        expect(entry?.to).toBe('/settings?tab=duels');
    });

    test('the emotes tab needs emotes:manage', () => {
        expect(
            ids(visibleSettingsTabs(SETTINGS_TABS, withPermissions('scenes:view'))),
        ).not.toContain('emotes');
        expect(ids(visibleSettingsTabs(SETTINGS_TABS, withPermissions('emotes:manage')))).toContain(
            'emotes',
        );
    });

    test('the Swipe Match tab needs swipe:configure', () => {
        expect(
            ids(visibleSettingsTabs(SETTINGS_TABS, withPermissions('settings:manage'))),
        ).not.toContain('swipe-match');
        const has = withPermissions('swipe:configure');
        const tabs = visibleSettingsTabs(SETTINGS_TABS, has);
        expect(tabs.find((t) => t.id === 'swipe-match')?.admin).toBe(true);
        expect(settingsDestinations(has).find((d) => d.to.includes('swipe-match'))).toMatchObject({
            space: 'instance',
            group: 'Community',
        });
    });

    test('the announcements tab needs announcements:publish or announcements:manage', () => {
        expect(
            ids(visibleSettingsTabs(SETTINGS_TABS, withPermissions('scenes:view'))),
        ).not.toContain('announcements');
        for (const p of ['announcements:publish', 'announcements:manage'] as const) {
            const tabs = visibleSettingsTabs(SETTINGS_TABS, withPermissions(p));
            expect(tabs.find((t) => t.id === 'announcements')?.admin).toBe(true);
        }
    });

    test('every permission shows every tab', () => {
        expect(visibleSettingsTabs(SETTINGS_TABS, () => true)).toHaveLength(SETTINGS_TABS.length);
    });

    test('a tab whose sub-tabs are all hidden is hidden', () => {
        const tabs: SettingsTabConfig[] = [
            {
                id: 'app',
                label: 'App',
                icon: 'x',
                subTabs: [
                    {
                        id: 'search',
                        icon: 'heroicons:magnifying-glass',
                        label: 'Search',
                        permissions: ['settings:manage'],
                    },
                ],
            },
        ];
        expect(visibleSettingsTabs(tabs, withPermissions())).toEqual([]);
        expect(ids(visibleSettingsTabs(tabs, withPermissions('settings:manage')))).toEqual(['app']);
    });
});

describe('visibleSettingsSubTabs', () => {
    const app = SETTINGS_TABS.find((t) => t.id === 'app')!;

    test('search and advanced need settings:manage', () => {
        expect(ids(visibleSettingsSubTabs(app, withPermissions()))).toEqual([
            'general',
            'display',
            'sort-defaults',
            'card-template',
        ]);
        expect(ids(visibleSettingsSubTabs(app, withPermissions('settings:manage')))).toContain(
            'advanced',
        );
    });

    test('a tab without sub-tabs gives none', () => {
        const account = SETTINGS_TABS.find((t) => t.id === 'account')!;
        expect(visibleSettingsSubTabs(account, () => true)).toEqual([]);
    });
});

describe('settings destinations', () => {
    test('each destination within a space has a distinct icon', () => {
        const entries = settingsDestinations(() => true);
        for (const space of new Set(entries.map((e) => e.space))) {
            const icons = entries.filter((e) => e.space === space).map((e) => e.icon);
            expect(new Set(icons).size).toBe(icons.length);
        }
    });
    test('personal preferences never expose shared settings', () => {
        const entries = settingsDestinations(
            withPermissions('appearance:customize', 'audit:view_own'),
        );
        expect(entries.every((e) => e.space === 'personal')).toBe(true);
        expect(entries.some((e) => e.tab === 'tags')).toBe(true);
    });
    test('a delegated inviter only sees invitations in the instance', () => {
        expect(
            settingsDestinations(withPermissions('invites:create'))
                .filter((e) => e.space === 'instance')
                .map((e) => e.sub),
        ).toEqual(['invites']);
    });
    test('default-only access does not expose a personal theme', () => {
        expect(
            settingsDestinations(withPermissions('appearance:manage_default'))
                .filter((e) => e.tab === 'appearance')
                .map((e) => e.space),
        ).toEqual(['instance']);
    });
    test('destinations have unique links and distinguish monitoring from configuration', () => {
        const entries = settingsDestinations(() => true);
        expect(new Set(entries.map((e) => e.to)).size).toBe(entries.length);
        for (const tab of ['appearance', 'tags'])
            expect(entries.filter((e) => e.tab === tab).map((e) => e.space)).toEqual([
                'personal',
                'instance',
            ]);
        expect(entries.find((e) => e.sub === 'history')?.space).toBe('operations');
        expect(entries.find((e) => e.sub === 'scheduling')?.space).toBe('instance');
        expect(entries.find((e) => e.tab === 'audit')?.space).toBe('operations');
    });
});
