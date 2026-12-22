import { describe, expect, test } from 'bun:test';
import {
    SETTINGS_SECTIONS,
    findSettingsPage,
    settingsPageKey,
    settingsPageLink,
    visibleSettingsSections,
} from '../app/utils/settingsTabs';
import type { PermissionName } from '../app/types/permissions';

const withPermissions =
    (...granted: PermissionName[]) =>
    (permission: PermissionName) =>
        granted.includes(permission);
const everything = () => true;
const keys = (has: (p: PermissionName) => boolean, group?: string) =>
    visibleSettingsSections(has)
        .filter((s) => !group || s.group === group)
        .flatMap((s) => s.pages.map(settingsPageKey));
const find = (url: string, has: (p: PermissionName) => boolean = everything) => {
    const found = findSettingsPage(
        visibleSettingsSections(has),
        Object.fromEntries(new URL(url, 'http://x').searchParams),
    );
    return found && settingsPageKey(found.page);
};

describe('sections', () => {
    test('ids, icons and links are unique', () => {
        const pages = SETTINGS_SECTIONS.flatMap((s) => s.pages);
        // The audit log is in Account or in People, never both
        const links = new Set(pages.map(settingsPageLink));
        expect(links.size).toBe(pages.length - 1);
        expect(new Set(SETTINGS_SECTIONS.map((s) => s.id)).size).toBe(SETTINGS_SECTIONS.length);
        expect(new Set(SETTINGS_SECTIONS.map((s) => s.icon)).size).toBe(SETTINGS_SECTIONS.length);
    });

    test('the sidebar fits on a screen', () => {
        expect(visibleSettingsSections(everything).length).toBeLessThanOrEqual(18);
        for (const s of SETTINGS_SECTIONS) expect(s.pages.length).toBeLessThanOrEqual(7);
    });

    test('without any permission only the settings of the account are shown', () => {
        expect(keys(withPermissions())).toEqual([
            'account',
            'privacy',
            'player',
            'app/general',
            'app/display',
            'app/sort-defaults',
            'app/card-template',
            'homepage',
            'navigation',
            'parsing-rules',
        ]);
    });

    test.each([
        ['appearance:manage_default', ['appearance@instance']],
        ['invites:create', ['users/invites']],
        ['sessions:view_all', ['users/sessions']],
        ['integrity:view', ['health']],
        ['swipe:configure', ['swipe-match']],
        ['announcements:publish', ['announcements']],
        ['torrents:integration', ['torrents/integration', 'torrents/previews']],
        ['settings:manage', ['app/advanced', 'app/search', 'duels']],
    ] as [PermissionName, string[]][])('%s opens its pages only', (permission, expected) => {
        expect(keys(withPermissions(permission), 'server')).toEqual(expected);
    });

    test('the audit log is the own activity, or the one of everyone', () => {
        const own = visibleSettingsSections(withPermissions('audit:view_own'));
        expect(own.find((s) => s.pages.some((p) => p.tab === 'audit'))?.id).toBe('account');
        const all = visibleSettingsSections(withPermissions('audit:view_own', 'audit:view'));
        expect(all.filter((s) => s.pages.some((p) => p.tab === 'audit')).map((s) => s.id)).toEqual([
            'people',
        ]);
    });
});

describe('findSettingsPage', () => {
    test('each link opens its page', () => {
        for (const s of visibleSettingsSections(everything)) {
            for (const p of s.pages) expect(find(settingsPageLink(p))).toBe(settingsPageKey(p));
        }
    });

    test('the links of the other pages and of the older versions still work', () => {
        expect(find('/settings?tab=jobs')).toBe('jobs/manual');
        expect(find('/settings?tab=jobs&subtab=history&status=failed')).toBe('jobs/history');
        expect(find('/settings?tab=torrents')).toBe('torrents/integration');
        expect(find('/settings?tab=tv')).toBe('tv/general');
        expect(find('/settings?tab=users')).toBe('users/members');
        expect(find('/settings?tab=tags')).toBe('tags@instance');
        expect(find('/settings?tab=appearance')).toBe('appearance');
        expect(find('/settings?tab=appearance&scope=instance')).toBe('appearance@instance');
    });

    test('a tab of the account is found even with an unknown scope or sub-tab', () => {
        expect(find('/settings?tab=player&scope=personal')).toBe('player');
        expect(find('/settings?tab=app&subtab=nope')).toBe('app/general');
    });

    test('the tag sorting is with the other sorts for who does not manage the tags', () => {
        expect(find('/settings?tab=tags', withPermissions())).toBe('app/sort-defaults');
    });

    test('no tab, an unknown one or a forbidden one gives nothing', () => {
        expect(find('/settings')).toBeNull();
        expect(find('/settings?tab=nope')).toBeNull();
        expect(find('/settings?tab=storage', withPermissions())).toBeNull();
    });
});
