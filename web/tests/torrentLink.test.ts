import { describe, expect, test } from 'bun:test';
import {
    addExtensions,
    adoptionActive,
    annotationIndexes,
    backfillLinkedTotal,
    filterLibraryFiles,
    formatSeedingTime,
    isSkippableSummary,
    linkBadgeLabel,
    linkBadgeTone,
    linkMethodLabel,
    linkSettingsBody,
    linkTaskActive,
    noneSelected,
    normalizeExtension,
    progressPercent,
    toggleIndexes,
} from '../app/utils/torrentLink';
import type { TorrentLibraryFile, TorrentLinkSettings } from '../app/types/torrentLink';
import type { TorrentAnnotation } from '../app/types/torrents';

const file = (over: Partial<TorrentLibraryFile> = {}): TorrentLibraryFile => ({
    index: 0,
    path: 'Pack/one.mp4',
    progress: 1,
    priority: 1,
    scene_id: null,
    link_method: null,
    link_level: null,
    linked_at: null,
    is_copy: false,
    checked_at: null,
    ...over,
});

describe('link labels', () => {
    test('method labels, unknown kept, empty when unlinked', () => {
        expect(linkMethodLabel('path')).toBe('Path');
        expect(linkMethodLabel('pieces_root')).toBe('Merkle root');
        expect(linkMethodLabel('oshash')).toBe('oshash');
        expect(linkMethodLabel('manual')).toBe('Manual');
        expect(linkMethodLabel('other')).toBe('other');
        expect(linkMethodLabel(null)).toBe('');
    });

    test('badge with the verification level', () => {
        expect(linkBadgeLabel('pieces', 'sampled')).toBe('Pieces (sampled)');
        expect(linkBadgeLabel('pieces', 'full')).toBe('Pieces (full)');
        expect(linkBadgeLabel('path', null)).toBe('Path');
        expect(linkBadgeLabel(undefined, 'full')).toBe('');
    });

    test('verified links are green, the others neutral', () => {
        expect(linkBadgeTone('path', null)).toBe('info');
        expect(linkBadgeTone('path', 'full')).toBe('success');
        expect(linkBadgeTone('pieces_root', null)).toBe('success');
        expect(linkBadgeTone('manual', null)).toBe('info');
    });
});

describe('formatSeedingTime', () => {
    test('largest two units', () => {
        expect(formatSeedingTime(0)).toBe('0m');
        expect(formatSeedingTime(59)).toBe('0m');
        expect(formatSeedingTime(12 * 60)).toBe('12m');
        expect(formatSeedingTime(2 * 3600 + 5 * 60)).toBe('2h 5m');
        expect(formatSeedingTime(3600)).toBe('1h');
        expect(formatSeedingTime(3 * 86400 + 4 * 3600 + 10)).toBe('3d 4h');
        expect(formatSeedingTime(400 * 86400)).toBe('1y 35d');
        expect(formatSeedingTime(Number.NaN)).toBe('0m');
    });
});

describe('index selection', () => {
    test('toggleIndexes adds or removes without touching the input', () => {
        const sel = new Set([1, 2, 3]);
        expect([...toggleIndexes(sel, [2, 3, 9], false)]).toEqual([1]);
        expect([...toggleIndexes(sel, [4], true)].sort()).toEqual([1, 2, 3, 4]);
        expect(sel.size).toBe(3);
    });

    test('noneSelected', () => {
        expect(noneSelected(new Set([1]), [2, 3])).toBe(true);
        expect(noneSelected(new Set([1, 3]), [2, 3])).toBe(false);
    });

    test('annotation indexes and the library summary', () => {
        const summary: TorrentAnnotation = {
            source: 'library',
            kind: 'library_summary',
            label: '2 files already in your library',
            tone: 'info',
            data: { indexes: [0, 4, -1, 'x', 2.5], count: 2 },
        };
        expect(annotationIndexes(summary)).toEqual([0, 4]);
        expect(isSkippableSummary(summary)).toBe(true);
        expect(isSkippableSummary({ ...summary, kind: 'other' })).toBe(false);
        expect(isSkippableSummary({ ...summary, data: { indexes: [] } })).toBe(false);
        expect(annotationIndexes({ data: undefined })).toEqual([]);
    });
});

describe('filterLibraryFiles', () => {
    const files = [
        file({ index: 0, path: 'A/one.mp4', scene_id: 7, scene_title: 'Sunset' }),
        file({ index: 1, path: 'A/two.mp4' }),
        file({ index: 2, path: 'B/three.jpg' }),
    ];

    test('chips', () => {
        expect(filterLibraryFiles(files, 'all', '').length).toBe(3);
        expect(filterLibraryFiles(files, 'linked', '').map((f) => f.index)).toEqual([0]);
        expect(filterLibraryFiles(files, 'unlinked', '').map((f) => f.index)).toEqual([1, 2]);
    });

    test('text on the path, the scene title and the scene id', () => {
        expect(filterLibraryFiles(files, 'all', ' b/ ').map((f) => f.index)).toEqual([2]);
        expect(filterLibraryFiles(files, 'all', 'sunset').map((f) => f.index)).toEqual([0]);
        expect(filterLibraryFiles(files, 'all', '7').map((f) => f.index)).toEqual([0]);
        expect(filterLibraryFiles(files, 'unlinked', 'one').length).toBe(0);
    });
});

describe('progress and polling', () => {
    test('task and adoption states', () => {
        const task = { kind: 'link', done: 0, total: 0, linked: 0 };
        expect(linkTaskActive({ ...task, state: 'queued' })).toBe(true);
        expect(linkTaskActive({ ...task, state: 'running' })).toBe(true);
        expect(linkTaskActive({ ...task, state: 'done' })).toBe(false);
        expect(linkTaskActive(null)).toBe(false);
        const adoption = { message: '', adopted: [], failed: [], updated_at: '' };
        expect(adoptionActive({ ...adoption, state: 'checking' })).toBe(true);
        expect(adoptionActive({ ...adoption, state: 'seeding' })).toBe(false);
        expect(adoptionActive(null)).toBe(false);
    });

    test('percent and backfill totals', () => {
        expect(progressPercent(1, 3)).toBe(33);
        expect(progressPercent(5, 0)).toBe(0);
        expect(progressPercent(9, 3)).toBe(100);
        expect(
            backfillLinkedTotal({ linked: { path: 2, pieces: 1, pieces_root: 0, oshash: 4 } }),
        ).toBe(7);
    });
});

describe('settings helpers', () => {
    test('extensions are normalized with a leading dot', () => {
        expect(normalizeExtension(' MP4 ')).toBe('.mp4');
        expect(normalizeExtension('..mkv')).toBe('.mkv');
        expect(normalizeExtension('a b')).toBe('');
        expect(normalizeExtension('')).toBe('');
        expect(addExtensions(['.mp4'], 'mkv, .MP4 webm')).toEqual(['.mp4', '.mkv', '.webm']);
    });

    test('PUT body drops the response-only fields and empty tracker rules', () => {
        const s: TorrentLinkSettings = {
            auto_link: true,
            auto_import: false,
            import_extensions: ['.mp4'],
            deletion_sync: 'deselect',
            inheritance: {
                category_as_tag: true,
                tags_as_tags: false,
                tag_prefix: 'qbt:',
                tracker_rules: [
                    { host: ' tracker.example ', tags: [' a ', ''], studio: ' S ' },
                    { host: ' ', tags: ['x'], studio: '' },
                ],
                comment_as_source_url: true,
                torrent_name: 'off',
            },
            default_extensions: ['.mp4', '.mkv'],
            trackers: ['tracker.example'],
        };
        const body = linkSettingsBody(s);
        expect(body.default_extensions).toBeUndefined();
        expect(body.trackers).toBeUndefined();
        expect(body.inheritance.tracker_rules).toEqual([
            { host: 'tracker.example', tags: ['a'], studio: 'S' },
        ]);
        expect(s.inheritance.tracker_rules.length).toBe(2);
    });
});
