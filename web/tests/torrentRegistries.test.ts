import { describe, expect, test } from 'bun:test';
import { TORRENT_PAGES, activeTorrentPage, visibleTorrentPages } from '../app/utils/torrentPages';
import { TORRENT_TABS, visibleTorrentTabs } from '../app/utils/torrentTabs';
import { navPermissionCheck } from '../app/utils/navRegistry';
import type { PermissionName } from '../app/types/permissions';

const withPermissions =
    (...granted: PermissionName[]) =>
    (permission: PermissionName) =>
        granted.includes(permission);

describe('torrent pages registry', () => {
    test('the list page is always there, ids unique', () => {
        expect(visibleTorrentPages(withPermissions())[0]!.to).toBe('/torrents');
        expect(new Set(TORRENT_PAGES.map((p) => p.id)).size).toBe(TORRENT_PAGES.length);
    });

    test('gated pages need their permission, sorted by order', () => {
        const pages = [
            ...TORRENT_PAGES.filter((p) => p.id === 'list'),
            {
                id: 'rss',
                label: 'RSS',
                icon: 'x',
                to: '/torrents/rss',
                permission: 'torrents:rss' as const,
                order: 30,
            },
            { id: 'health', label: 'Health', icon: 'x', to: '/torrents/health', order: 20 },
        ];
        expect(visibleTorrentPages(withPermissions(), pages).map((p) => p.id)).toEqual([
            'list',
            'health',
        ]);
        expect(
            visibleTorrentPages(withPermissions('torrents:rss'), pages).map((p) => p.id),
        ).toEqual(['list', 'health', 'rss']);
    });

    test('the tracker search and wishlist pages need torrents:indexer, right after the list', () => {
        const without = visibleTorrentPages(withPermissions()).map((p) => p.id);
        expect(without).not.toContain('search');
        expect(without).not.toContain('wishlist');
        expect(
            visibleTorrentPages(withPermissions('torrents:indexer'))
                .map((p) => p.id)
                .slice(0, 3),
        ).toEqual(['list', 'search', 'wishlist']);
    });

    test('active page is the longest matching path', () => {
        const pages = [
            ...TORRENT_PAGES,
            { id: 'rss', label: 'RSS', icon: 'x', to: '/torrents/rss', order: 1 },
        ];
        expect(activeTorrentPage('/torrents/rss/feeds', pages)?.id).toBe('rss');
        expect(activeTorrentPage('/torrents/12', pages)?.id).toBe('list');
        expect(activeTorrentPage('/other', pages)).toBeUndefined();
    });
});

describe('torrent tabs registry', () => {
    test('foundation tabs: Files, Info, Trackers first, in order, unique ids', () => {
        expect(
            visibleTorrentTabs(withPermissions())
                .map((t) => t.id)
                .slice(0, 3),
        ).toEqual(['files', 'info', 'trackers']);
        expect(new Set(TORRENT_TABS.map((t) => t.id)).size).toBe(TORRENT_TABS.length);
    });

    test('a gated tab needs its permission', () => {
        const tabs = [
            ...TORRENT_TABS,
            {
                id: 'previews',
                label: 'Previews',
                icon: 'x',
                permission: 'torrents:preview' as const,
                order: 15,
                component: async () => ({}),
            },
        ];
        expect(visibleTorrentTabs(withPermissions(), tabs).map((t) => t.id)).not.toContain(
            'previews',
        );
        expect(visibleTorrentTabs(withPermissions('torrents:preview'), tabs)[1]!.id).toBe(
            'previews',
        );
    });
});

describe('navPermissionCheck', () => {
    test('torrents:view counts as missing while the integration is off', () => {
        const has = withPermissions('torrents:view', 'scenes:view');
        const off = navPermissionCheck(has, () => false);
        const on = navPermissionCheck(has, () => true);
        expect(off('torrents:view')).toBe(false);
        expect(off('scenes:view')).toBe(true);
        expect(on('torrents:view')).toBe(true);
        expect(navPermissionCheck(withPermissions(), () => true)('torrents:view')).toBe(false);
    });
});
