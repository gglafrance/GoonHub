import { describe, expect, test } from 'bun:test';
import {
    TORRENT_HEALTH_KINDS,
    bulkResultText,
    deleteConfirmPhrase,
    diskUsedPercent,
    healthKindDef,
    healthToneClasses,
    torrentToastOf,
} from '../app/utils/torrentHealth';
import { TORRENT_SSE_EVENTS } from '../app/utils/torrentList';
import { TORRENT_PAGES, visibleTorrentPages } from '../app/utils/torrentPages';
import type { TorrentNotifySettings } from '../app/types/torrentOps';
import type { PermissionName } from '../app/types/permissions';

const all: TorrentNotifySettings = {
    completed: true,
    imported: true,
    error: true,
    disk_guard: true,
};

describe('health kinds', () => {
    test('unique ids, orphans and automatic mode are never repaired', () => {
        expect(new Set(TORRENT_HEALTH_KINDS.map((k) => k.id)).size).toBe(
            TORRENT_HEALTH_KINDS.length,
        );
        expect(healthKindDef('orphans').repairs).toEqual([]);
        expect(healthKindDef('auto_tmm').repairs).toEqual([]);
        expect(healthKindDef('missing_files').repairs).toContain('deselect_missing');
        expect(healthKindDef('not_imported').repairs).toEqual(['import']);
    });

    test('tone of a count', () => {
        expect(healthToneClasses('danger', 0)).toBe('text-emerald');
        expect(healthToneClasses('danger', 3)).toBe('text-red-400');
        expect(healthToneClasses('info', 3)).toBe('text-muted');
    });

    test('the health page needs torrents:health', () => {
        const has =
            (...granted: PermissionName[]) =>
            (p: PermissionName) =>
                granted.includes(p);
        // other features add pages too: only the Health page is checked here
        const ids = (...granted: PermissionName[]) =>
            visibleTorrentPages(has(...granted)).map((p) => p.id);
        expect(ids()).not.toContain('health');
        expect(ids()[0]).toBe('list');
        expect(ids('torrents:health')).toContain('health');
        expect(ids('torrents:health').indexOf('health')).toBe(1);
        expect(TORRENT_PAGES.find((p) => p.id === 'health')?.to).toBe('/torrents/health');
    });

    test('the ops events reach the page listeners', () => {
        for (const e of [
            'torrent:error',
            'torrent:imported',
            'torrent:disk_guard',
            'torrent:health',
        ]) {
            expect(TORRENT_SSE_EVENTS).toContain(e);
        }
    });
});

describe('helpers', () => {
    test('delete confirmation names the count', () => {
        expect(deleteConfirmPhrase(12)).toBe('DELETE 12');
    });

    test('bulk result text', () => {
        expect(bulkResultText({ succeeded: 3, failed: 0 })).toBe('3 done');
        expect(bulkResultText({ succeeded: 0, failed: 2 })).toBe('2 failed');
        expect(bulkResultText({ succeeded: 3, failed: 1 })).toBe('3 done, 1 failed');
    });

    test('disk usage', () => {
        expect(diskUsedPercent(25, 100)).toBe(75);
        expect(diskUsedPercent(0, 0)).toBe(0);
        expect(diskUsedPercent(200, 100)).toBe(0);
    });
});

describe('toasts', () => {
    test('completed, imported, error, disk guard', () => {
        expect(torrentToastOf('torrent:completed', { id: 4, name: 'Pack' }, all)).toEqual({
            kind: 'completed',
            title: 'Download complete',
            text: 'Pack',
            to: '/torrents/4',
        });
        expect(
            torrentToastOf('torrent:imported', { id: 4, name: 'Pack', count: 1, scene_id: 9 }, all)
                ?.to,
        ).toBe('/watch/9');
        expect(
            torrentToastOf('torrent:imported', { id: 4, name: 'Pack', count: 3, scene_id: 9 }, all),
        ).toMatchObject({ title: '3 scenes imported', to: '/torrents/4' });
        expect(
            torrentToastOf('torrent:error', { name: 'Pack', state: 'missingFiles' }, all),
        ).toMatchObject({
            title: 'Torrent files missing',
            to: '/torrents',
        });
        expect(
            torrentToastOf(
                'torrent:disk_guard',
                { action: 'stopped', count: 2, storage_name: 'Data2' },
                all,
            )?.text,
        ).toBe('2 downloads stopped on Data2');
        expect(
            torrentToastOf(
                'torrent:disk_guard',
                { action: 'resumed', count: 1, storage_name: 'Data2' },
                all,
            )?.title,
        ).toBe('Downloads resumed');
    });

    test('settings turn them off, other events give none', () => {
        expect(
            torrentToastOf('torrent:completed', { name: 'x' }, { ...all, completed: false }),
        ).toBeNull();
        expect(torrentToastOf('torrent:disk_guard', {}, { ...all, disk_guard: false })).toBeNull();
        expect(torrentToastOf('torrent:updated', {}, all)).toBeNull();
    });
});
