import { describe, expect, test } from 'bun:test';
import {
    buildAddItem,
    defaultAddChoice,
    entryAddable,
    newAddEntry,
    parseMagnets,
    parseTags,
} from '../app/utils/torrentAdd';
import type { TorrentAddOptions, TorrentInspectItem } from '../app/types/torrents';

const fileItem = (over: Partial<TorrentInspectItem> = {}): TorrentInspectItem => ({
    token: 'tok',
    source: 'file',
    has_metadata: true,
    file_count: 3,
    private: true,
    files: [0, 1, 2].map((index) => ({ index, path: `p/${index}`, first_piece: 0, last_piece: 0 })),
    already_in_client: false,
    annotations: { torrent: [], files: {} },
    ...over,
});

const choice = { storagePathId: 3, category: 'goonhub', tags: 'a, b,a', mode: 'start' };

describe('newAddEntry', () => {
    test('every file selected but those an annotation suggests skipping', () => {
        const e = newAddEntry(
            fileItem({
                annotations: {
                    torrent: [],
                    files: {
                        1: [
                            {
                                source: 'dedup',
                                kind: 'duplicate',
                                label: 'In library',
                                tone: 'warning',
                                deselect: true,
                            },
                        ],
                    },
                },
            }),
        );
        expect([...e.selected].sort()).toEqual([0, 2]);
        expect(e.include).toBe(true);
    });

    test('errors and torrents already in qBittorrent are not added', () => {
        expect(entryAddable(newAddEntry(fileItem({ error: 'bad' })))).toBe(false);
        expect(entryAddable(newAddEntry(fileItem({ already_in_client: true })))).toBe(false);
        const none = newAddEntry(fileItem());
        none.selected = new Set();
        expect(entryAddable(none)).toBe(false);
    });
});

describe('buildAddItem', () => {
    test('whole torrent: no selection sent; tags parsed', () => {
        const item = buildAddItem(newAddEntry(fileItem()), choice);
        expect(item).toEqual({
            token: 'tok',
            storage_path_id: 3,
            category: 'goonhub',
            tags: ['a', 'b'],
            mode: 'start',
        });
    });

    test('partial selection is sent sorted', () => {
        const e = newAddEntry(fileItem());
        e.selected = new Set([2, 0]);
        expect(buildAddItem(e, choice).selected).toEqual([0, 2]);
    });

    test('magnets fall back to start for the modes needing a file list', () => {
        const e = newAddEntry({
            ...fileItem(),
            source: 'magnet',
            token: undefined,
            magnet: 'magnet:?xt=x',
            files: [],
        });
        const item = buildAddItem(e, { ...choice, mode: 'images_first' });
        expect(item.magnet).toBe('magnet:?xt=x');
        expect(item.mode).toBe('start');
        expect(item.selected).toBeUndefined();
        expect(buildAddItem(e, { ...choice, mode: 'stopped' }).mode).toBe('stopped');
    });
});

describe('helpers', () => {
    test('default choice skips read-only storage paths', () => {
        const opts: TorrentAddOptions = {
            storage_paths: [
                { id: 2, name: 'ro', read_only: true },
                { id: 3, name: 'rw', read_only: false },
            ],
            default_storage_path_id: 2,
            categories: [],
            default_category: 'goonhub',
            tags: [],
            modes: [],
        };
        expect(defaultAddChoice(opts).storagePathId).toBe(3);
    });

    test('magnets and tags parsing', () => {
        expect(parseMagnets('magnet:?xt=a\n  junk\r\nMAGNET:?xt=b\n')).toEqual([
            'magnet:?xt=a',
            'MAGNET:?xt=b',
        ]);
        expect(parseTags(' x, ,y,x ')).toEqual(['x', 'y']);
    });
});
